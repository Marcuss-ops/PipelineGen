package maintenance

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	capassets "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	assets "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/imagesregistry"
	drive "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/sqltest"
	"go.uber.org/zap"
)

// newRetentionPlanes builds the two-plane fixture shared by the retention
// integration tests:
//
//   - primary: job history only (job_registry_metrics, 7-day window), with one
//     expired row and one recent row;
//   - cache: the persistent semantic cache only (semantic_cache_entries,
//     30-day window on stored_at), with a 40-day-old entry and a 20-day one.
//
// The cache plane owns no jobs/run table, so the union plan must skip every
// other op there instead of failing.
func newRetentionPlanes(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()

	primary := drive.NewTestDB(t, nil)
	cache := drive.NewTestDB(t, nil)

	drive.MustExec(t, primary, `CREATE TABLE job_registry_metrics (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TEXT NOT NULL)`)
	drive.MustExec(t, cache, `CREATE TABLE semantic_cache_entries (
		cache_key TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		payload BLOB NOT NULL,
		schema_version TEXT NOT NULL,
		stored_at TEXT NOT NULL
	)`)

	now := time.Now().UTC()
	old10 := now.AddDate(0, 0, -10).Format(time.RFC3339Nano)
	old40 := now.AddDate(0, 0, -40).Format(time.RFC3339Nano)
	old20 := now.AddDate(0, 0, -20).Format(time.RFC3339Nano)
	recent := now.AddDate(0, 0, -1).Format(time.RFC3339Nano)

	drive.MustExec(t, primary,
		`INSERT INTO job_registry_metrics (created_at) VALUES (?), (?)`, old10, recent)
	drive.MustExec(t, cache,
		`INSERT INTO semantic_cache_entries (cache_key, kind, payload, schema_version, stored_at)
		 VALUES ('expired', 'ner', x'00', 'semantic-cache/v1', ?),
		        ('fresh', 'phrases', x'00', 'semantic-cache/v1', ?)`, old40, old20)

	return primary, cache
}

func newRetentionService(t *testing.T, repos ...capassets.MaintenanceRepository) *Service {
	t.Helper()
	return NewService(&config.Config{}, zap.NewNop(), nil, nil, nil, nil, repos...)
}

func retentionPlaneResult(t *testing.T, results map[string]any, i int) *storage.RetentionResult {
	t.Helper()
	key := fmt.Sprintf("retention_db_%d", i)
	if errMsg, failed := results[key+"_error"]; failed {
		t.Fatalf("%s failed: %v", key, errMsg)
	}
	res, ok := results[key].(*storage.RetentionResult)
	if !ok {
		t.Fatalf("%s missing or wrong type: %T", key, results[key])
	}
	return res
}

func retentionTableResult(t *testing.T, res *storage.RetentionResult, table string) storage.TableRetentionResult {
	t.Helper()
	for _, row := range res.Tables {
		if row.Table == table {
			return row
		}
	}
	t.Fatalf("table %s missing from plane %q result", table, res.Name)
	return storage.TableRetentionResult{}
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// TestRunRetentionAppliesUnionPlanToCachePlane pins the wiring contract of the
// shared plan: one union of ops runs against every registered plane, and each
// plane prunes only the tables it owns. The cache plane owns exactly one
// retained table (semantic_cache_entries); everything else must come back as
// "table not present", not as an error and not as a delete on another plane.
//
// It deliberately goes through Service.runRetention (not ApplyRetentionPlan
// directly) so a regression in the repo registration or in the per-plane loop
// fails here.
func TestRunRetentionAppliesUnionPlanToCachePlane(t *testing.T) {
	ctx := context.Background()
	primary, cache := newRetentionPlanes(t)
	svc := newRetentionService(t,
		assets.NewMaintenanceRepository(primary, zap.NewNop()),
		assets.NewMaintenanceRepository(cache, zap.NewNop()),
	)

	results := map[string]any{}
	svc.runRetention(ctx, false, results)

	primaryRes := retentionPlaneResult(t, results, 0)
	if row := retentionTableResult(t, primaryRes, "job_registry_metrics"); row.Skipped || row.DeletedRows != 1 {
		t.Fatalf("primary job_registry_metrics = %+v, want 1 deleted row (7d window)", row)
	}
	if row := retentionTableResult(t, primaryRes, "semantic_cache_entries"); !row.Skipped {
		t.Fatalf("primary semantic_cache_entries = %+v, want skipped (owned by the cache plane)", row)
	}

	cacheRes := retentionPlaneResult(t, results, 1)
	cacheRow := retentionTableResult(t, cacheRes, "semantic_cache_entries")
	if cacheRow.Skipped {
		t.Fatalf("cache semantic_cache_entries skipped: %s", cacheRow.SkipReason)
	}
	if cacheRow.DeletedRows != 1 {
		t.Fatalf("cache semantic_cache_entries deleted = %d, want 1 (40d row, 30d window)", cacheRow.DeletedRows)
	}
	if cacheRow.Cutoff == "" || cacheRow.TimeColumn != "stored_at" {
		t.Fatalf("cache op = %+v, want stored_at cutoff", cacheRow)
	}
	if row := retentionTableResult(t, cacheRes, "run_observability"); !row.Skipped || row.SkipReason != "table not present" {
		t.Fatalf("cache run_observability = %+v, want skipped as absent", row)
	}
	if row := retentionTableResult(t, cacheRes, "job_registry_metrics"); !row.Skipped {
		t.Fatalf("cache job_registry_metrics = %+v, want skipped (owned by the jobs plane)", row)
	}

	// The prune really happened on the cache plane, and only there.
	var cacheKeys []string
	rows, err := cache.Query(`SELECT cache_key FROM semantic_cache_entries ORDER BY cache_key`)
	if err != nil {
		t.Fatalf("read cache rows: %v", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatalf("scan cache row: %v", err)
		}
		cacheKeys = append(cacheKeys, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate cache rows: %v", err)
	}
	if len(cacheKeys) != 1 || cacheKeys[0] != "fresh" {
		t.Fatalf("cache rows = %v, want the 20-day-old entry only", cacheKeys)
	}

	if n := countRows(t, primary, "job_registry_metrics"); n != 1 {
		t.Fatalf("primary job_registry_metrics remaining = %d, want 1 (recent row)", n)
	}
}

// TestRunRetentionDryRunCountsWithoutDeleting is the dry-run variant of the
// multi-plane test: the report must carry the same eligible-row counts as the
// real run, while the databases stay untouched and nothing is vacuumed. This
// is the contract system.cleanup relies on when an operator asks for a
// dry-run.
func TestRunRetentionDryRunCountsWithoutDeleting(t *testing.T) {
	ctx := context.Background()
	primary, cache := newRetentionPlanes(t)
	svc := newRetentionService(t,
		assets.NewMaintenanceRepository(primary, zap.NewNop()),
		assets.NewMaintenanceRepository(cache, zap.NewNop()),
	)

	results := map[string]any{}
	svc.runRetention(ctx, true, results)

	primaryRes := retentionPlaneResult(t, results, 0)
	if !primaryRes.DryRun {
		t.Fatalf("primary result DryRun = false, want true")
	}
	if primaryRes.Vacuumed {
		t.Fatalf("primary result Vacuumed = true, want false in dry-run")
	}
	if row := retentionTableResult(t, primaryRes, "job_registry_metrics"); row.Skipped || row.DeletedRows != 1 {
		t.Fatalf("primary dry-run job_registry_metrics = %+v, want 1 eligible row", row)
	}

	cacheRes := retentionPlaneResult(t, results, 1)
	if !cacheRes.DryRun {
		t.Fatalf("cache result DryRun = false, want true")
	}
	if cacheRes.Vacuumed {
		t.Fatalf("cache result Vacuumed = true, want false in dry-run")
	}
	cacheRow := retentionTableResult(t, cacheRes, "semantic_cache_entries")
	if cacheRow.Skipped {
		t.Fatalf("cache dry-run semantic_cache_entries skipped: %s", cacheRow.SkipReason)
	}
	if cacheRow.DeletedRows != 1 {
		t.Fatalf("cache dry-run semantic_cache_entries = %d eligible, want 1 (the 40d row)", cacheRow.DeletedRows)
	}
	if row := retentionTableResult(t, cacheRes, "run_observability"); !row.Skipped {
		t.Fatalf("cache dry-run run_observability = %+v, want skipped as absent", row)
	}

	// A dry-run must not delete: both planes keep every seeded row.
	if n := countRows(t, cache, "semantic_cache_entries"); n != 2 {
		t.Fatalf("cache rows after dry-run = %d, want 2 (nothing deleted)", n)
	}
	if n := countRows(t, primary, "job_registry_metrics"); n != 2 {
		t.Fatalf("primary rows after dry-run = %d, want 2 (nothing deleted)", n)
	}
}
