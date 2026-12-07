package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func openRetentionTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "retention.db.sqlite")
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestApplyRetentionPlanDeletesOldRowsAndVacuum(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE telemetry (id INTEGER PRIMARY KEY, created_at TEXT NOT NULL, payload TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 20; i++ {
		ts := now.AddDate(0, 0, -10).Format(time.RFC3339Nano)
		if i >= 10 {
			ts = now.AddDate(0, 0, -1).Format(time.RFC3339Nano)
		}
		if _, err := db.Exec(`INSERT INTO telemetry (created_at, payload) VALUES (?, ?)`, ts, "row"); err != nil {
			t.Fatalf("insert row %d: %v", i, err)
		}
	}

	plan := RetentionPlan{
		Name: "test",
		Path: filepath.Join(t.TempDir(), "retention.db.sqlite"),
		Ops: []RetentionOp{{
			Table:      "telemetry",
			TimeColumn: "created_at",
			Cutoff:     now.AddDate(0, 0, -7),
		}},
	}
	res, err := ApplyRetentionPlan(ctx, db, plan, false, true)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	if len(res.Tables) != 1 || res.Tables[0].DeletedRows != 10 {
		t.Fatalf("deleted rows = %+v, want 10", res.Tables)
	}
	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM telemetry`).Scan(&remaining); err != nil {
		t.Fatalf("count remaining: %v", err)
	}
	if remaining != 10 {
		t.Fatalf("remaining rows = %d, want 10", remaining)
	}
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		t.Fatalf("integrity_check: %v", err)
	}
	if integrity != "ok" {
		t.Fatalf("integrity_check = %q", integrity)
	}
	if !res.Vacuumed {
		t.Fatal("expected vacuum to run")
	}
	if res.PostSizeBytes > res.PreSizeBytes {
		t.Fatalf("post size %d > pre size %d", res.PostSizeBytes, res.PreSizeBytes)
	}
}

func TestApplyRetentionPlanDryRunDeletesNothing(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE telemetry (id INTEGER PRIMARY KEY, created_at TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(`INSERT INTO telemetry (created_at) VALUES ('2026-01-01T00:00:00Z')`); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	plan := RetentionPlan{
		Name: "test",
		Path: filepath.Join(t.TempDir(), "retention.db.sqlite"),
		Ops: []RetentionOp{{
			Table:      "telemetry",
			TimeColumn: "created_at",
			Cutoff:     time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC),
		}},
	}
	res, err := ApplyRetentionPlan(ctx, db, plan, true, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if res.Tables[0].DeletedRows != 5 {
		t.Fatalf("dry-run matched rows = %d, want 5", res.Tables[0].DeletedRows)
	}
	if res.Vacuumed {
		t.Fatal("dry run must not vacuum")
	}
	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM telemetry`).Scan(&remaining); err != nil {
		t.Fatalf("count: %v", err)
	}
	if remaining != 5 {
		t.Fatalf("dry run deleted rows: remaining = %d, want 5", remaining)
	}
}

func TestApplyRetentionPlanCascadesChildren(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	ddl := []string{
		`CREATE TABLE run_observability (run_id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`,
		`CREATE TABLE run_operation_observations (
			observation_id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL,
			created_at TEXT,
			FOREIGN KEY(run_id) REFERENCES run_observability(run_id) ON DELETE CASCADE
		)`,
	}
	for _, stmt := range ddl {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	for i := 0; i < 6; i++ {
		runID := fmt.Sprintf("run-%d", i)
		created := "2026-01-01T00:00:00Z"
		if i >= 3 {
			created = "2026-10-20T00:00:00Z"
		}
		if _, err := db.Exec(`INSERT INTO run_observability (run_id, created_at) VALUES (?, ?)`, runID, created); err != nil {
			t.Fatalf("insert run: %v", err)
		}
		for j := 0; j < 4; j++ {
			if _, err := db.Exec(`INSERT INTO run_operation_observations (observation_id, run_id, created_at) VALUES (?, ?, ?)`,
				fmt.Sprintf("%s-%d", runID, j), runID, created); err != nil {
				t.Fatalf("insert child: %v", err)
			}
		}
	}

	plan := RetentionPlan{
		Name: "observability",
		Path: filepath.Join(t.TempDir(), "retention.db.sqlite"),
		Ops: []RetentionOp{{
			Table:      "run_observability",
			TimeColumn: "created_at",
			Cutoff:     time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		}},
	}
	if _, err := ApplyRetentionPlan(ctx, db, plan, false, false); err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	var runs, children int
	if err := db.QueryRow(`SELECT COUNT(*) FROM run_observability`).Scan(&runs); err != nil {
		t.Fatalf("count runs: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM run_operation_observations`).Scan(&children); err != nil {
		t.Fatalf("count children: %v", err)
	}
	if runs != 3 || children != 12 {
		t.Fatalf("after retention runs=%d children=%d, want 3/12 (cascade)", runs, children)
	}
}

func TestApplyRetentionPlanTerminalJobPayloadsOnly(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	ddl := []string{
		`CREATE TABLE jobs (id TEXT PRIMARY KEY, status TEXT NOT NULL)`,
		`CREATE TABLE job_payloads (job_id TEXT PRIMARY KEY, created_at TEXT NOT NULL, payload TEXT NOT NULL)`,
	}
	for _, stmt := range ddl {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	old := "2026-01-01T00:00:00Z"
	recent := "2026-10-20T00:00:00Z"
	rows := []struct {
		jobID  string
		status string
		at     string
	}{
		{"old-terminal", "SUCCEEDED", old},
		{"old-running", "RUNNING", old},
		{"recent-terminal", "FAILED", recent},
	}
	for _, row := range rows {
		if _, err := db.Exec(`INSERT INTO jobs (id, status) VALUES (?, ?)`, row.jobID, row.status); err != nil {
			t.Fatalf("insert job %s: %v", row.jobID, err)
		}
		if _, err := db.Exec(`INSERT INTO job_payloads (job_id, created_at, payload) VALUES (?, ?, '{}')`, row.jobID, row.at); err != nil {
			t.Fatalf("insert payload %s: %v", row.jobID, err)
		}
	}

	plan := RetentionPlan{
		Name: "jobs",
		Path: filepath.Join(t.TempDir(), "retention.db.sqlite"),
		Ops: []RetentionOp{{
			Table:           "job_payloads",
			TimeColumn:      "created_at",
			Cutoff:          time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
			TerminalJobOnly: true,
		}},
	}
	res, err := ApplyRetentionPlan(ctx, db, plan, false, false)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	if len(res.Tables) != 1 || res.Tables[0].DeletedRows != 1 {
		t.Fatalf("deleted rows = %+v, want 1", res.Tables)
	}
	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM job_payloads`).Scan(&remaining); err != nil {
		t.Fatalf("count remaining: %v", err)
	}
	if remaining != 2 {
		t.Fatalf("remaining payloads = %d, want 2 (running + recent terminal)", remaining)
	}
	var deleted int
	if err := db.QueryRow(`SELECT COUNT(*) FROM job_payloads WHERE job_id = 'old-terminal'`).Scan(&deleted); err != nil {
		t.Fatalf("count old terminal: %v", err)
	}
	if deleted != 0 {
		t.Fatal("old terminal payload must be deleted")
	}
}

func TestApplyRetentionPlanSkipsMissingTables(t *testing.T) {
	db := openRetentionTestDB(t)
	plan := RetentionPlan{
		Name: "union",
		Ops: []RetentionOp{{
			Table:      "table_owned_by_another_plane",
			TimeColumn: "created_at",
			Cutoff:     time.Now().UTC().AddDate(0, 0, -30),
		}},
	}
	res, err := ApplyRetentionPlan(context.Background(), db, plan, false, false)
	if err != nil {
		t.Fatalf("missing table must be skipped, not fatal: %v", err)
	}
	if len(res.Tables) != 1 || !res.Tables[0].Skipped || res.Tables[0].DeletedRows != 0 {
		t.Fatalf("result = %+v, want one skipped table", res.Tables)
	}
}

func TestDefaultRetentionOpsPrunesAndKeepsLatest(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	ddl := []string{
		`CREATE TABLE jobs (id TEXT PRIMARY KEY, status TEXT NOT NULL)`,
		`CREATE TABLE job_results (id INTEGER PRIMARY KEY AUTOINCREMENT, job_id TEXT NOT NULL, created_at TEXT NOT NULL, result_payload TEXT NOT NULL DEFAULT '{}')`,
		`CREATE TABLE outbox_events (id INTEGER PRIMARY KEY AUTOINCREMENT, status TEXT NOT NULL, completed_at TEXT)`,
		`CREATE TABLE dead_letter_jobs (id INTEGER PRIMARY KEY AUTOINCREMENT, failed_at TEXT NOT NULL)`,
		`CREATE TABLE job_events (id TEXT PRIMARY KEY, type TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE job_registry_metrics (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TEXT NOT NULL)`,
		`CREATE TABLE job_registry_events (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at TEXT NOT NULL)`,
		`CREATE TABLE job_payloads (id INTEGER PRIMARY KEY AUTOINCREMENT, job_id TEXT NOT NULL, created_at TEXT NOT NULL)`,
	}
	for _, stmt := range ddl {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}

	now := time.Now().UTC()
	old40 := now.AddDate(0, 0, -40).Format(time.RFC3339Nano)
	old39 := now.AddDate(0, 0, -39).Format(time.RFC3339Nano)
	old20 := now.AddDate(0, 0, -20).Format(time.RFC3339Nano)
	old10 := now.AddDate(0, 0, -10).Format(time.RFC3339Nano)
	recent := now.AddDate(0, 0, -1).Format(time.RFC3339Nano)

	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	mustExec(`INSERT INTO jobs (id, status) VALUES ('j1','SUCCEEDED'), ('j2','SUCCEEDED'), ('j3','RUNNING')`)
	// j1 has only old results: the newest old row must survive.
	mustExec(`INSERT INTO job_results (id, job_id, created_at) VALUES (1,'j1',?), (2,'j1',?)`, old40, old39)
	// j2 has a recent result: it survives regardless.
	mustExec(`INSERT INTO job_results (id, job_id, created_at) VALUES (3,'j2',?)`, recent)
	// Only completed, old outbox rows are eligible; pending never is.
	mustExec(`INSERT INTO outbox_events (id, status, completed_at) VALUES (1,'completed',?), (2,'completed',?), (3,'pending',?)`, old10, recent, old10)
	mustExec(`INSERT INTO dead_letter_jobs (id, failed_at) VALUES (1,?), (2,?)`, old20, recent)
	// Progress is disposable after 30d; lifecycle/error events are not.
	mustExec(`INSERT INTO job_events (id, type, created_at) VALUES ('p-old','progress',?), ('e-old','job_failed',?), ('p-new','progress',?)`, old40, old40, recent)
	// Registry metrics keep the 7d telemetry window; registry events 30d.
	mustExec(`INSERT INTO job_registry_metrics (id, created_at) VALUES (1,?), (2,?)`, old10, recent)
	mustExec(`INSERT INTO job_registry_events (id, created_at) VALUES (1,?), (2,?)`, old40, recent)
	// A payload is pruned only once its job is terminal: j1 is SUCCEEDED, j3 is
	// still RUNNING and must keep its request body even when old.
	mustExec(`INSERT INTO job_payloads (id, job_id, created_at) VALUES (1,'j1',?), (2,'j3',?)`, old40, old40)

	plan := RetentionPlan{Name: "system.cleanup", Ops: DefaultRetentionOps(now)}
	res, err := ApplyRetentionPlan(ctx, db, plan, false, false)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}

	deleted := func(table string) int64 {
		for _, row := range res.Tables {
			if row.Table == table {
				if row.Skipped {
					t.Fatalf("%s unexpectedly skipped: %s", table, row.SkipReason)
				}
				return row.DeletedRows
			}
		}
		t.Fatalf("%s missing from retention result", table)
		return 0
	}
	if got := deleted("job_results"); got != 1 {
		t.Fatalf("job_results deleted = %d, want 1 (old j1 row, keep newest)", got)
	}
	if got := deleted("outbox_events"); got != 1 {
		t.Fatalf("outbox_events deleted = %d, want 1 (old completed only)", got)
	}
	if got := deleted("dead_letter_jobs"); got != 1 {
		t.Fatalf("dead_letter_jobs deleted = %d, want 1", got)
	}
	if got := deleted("job_events"); got != 1 {
		t.Fatalf("job_events deleted = %d, want 1 (old progress only)", got)
	}
	if got := deleted("job_registry_metrics"); got != 1 {
		t.Fatalf("job_registry_metrics deleted = %d, want 1 (7d telemetry window)", got)
	}
	if got := deleted("job_registry_events"); got != 1 {
		t.Fatalf("job_registry_events deleted = %d, want 1 (30d history window)", got)
	}
	if got := deleted("job_payloads"); got != 1 {
		t.Fatalf("job_payloads deleted = %d, want 1 (terminal job only)", got)
	}

	count := func(table string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	if n := count("job_results"); n != 2 {
		t.Fatalf("job_results remaining = %d, want 2 (j1 newest + j2 recent)", n)
	}
	if n := count("outbox_events"); n != 2 {
		t.Fatalf("outbox_events remaining = %d, want 2 (recent completed + pending)", n)
	}
	if n := count("dead_letter_jobs"); n != 1 {
		t.Fatalf("dead_letter_jobs remaining = %d, want 1", n)
	}
	if n := count("job_events"); n != 2 {
		t.Fatalf("job_events remaining = %d, want 2 (error + recent progress)", n)
	}
	if n := count("job_payloads"); n != 1 {
		t.Fatalf("job_payloads remaining = %d, want 1 (running job keeps its body)", n)
	}
}

func TestApplyRetentionPlanRejectsInvalidIdentifier(t *testing.T) {
	db := openRetentionTestDB(t)
	plan := RetentionPlan{
		Name: "test",
		Path: filepath.Join(t.TempDir(), "retention.db.sqlite"),
		Ops: []RetentionOp{{
			Table:      `telemetry; DROP TABLE jobs`,
			TimeColumn: "created_at",
			Cutoff:     time.Now().UTC(),
		}},
	}
	if _, err := ApplyRetentionPlan(context.Background(), db, plan, false, false); err == nil {
		t.Fatal("expected invalid identifier error")
	}
}

// The telemetry planes were empty on the deployment that produced ticket 10, so
// the shared plan never pruned them. They now carry a window of their own: a
// settled monitor outbox row is disposable, a pending one is live work, and the
// resource reports/samples follow the 7-day telemetry window.
func TestDefaultRetentionOpsPrunesTelemetryAndMonitorOutbox(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	for _, stmt := range []string{
		`CREATE TABLE monitor_enqueue_outbox (id INTEGER PRIMARY KEY AUTOINCREMENT, state TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE run_resource_reports (run_id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`,
		`CREATE TABLE replay_bundles (original_job_id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}

	now := time.Now().UTC()
	old10 := now.AddDate(0, 0, -10).Format(time.RFC3339Nano)
	old40 := now.AddDate(0, 0, -40).Format(time.RFC3339Nano)
	recent := now.AddDate(0, 0, -1).Format(time.RFC3339Nano)
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	mustExec(`INSERT INTO monitor_enqueue_outbox (id, state, created_at) VALUES (1,'dispatched',?), (2,'pending',?), (3,'dispatched',?)`, old10, old10, recent)
	mustExec(`INSERT INTO run_resource_reports (run_id, created_at) VALUES ('r-old',?), ('r-new',?)`, old10, recent)
	mustExec(`INSERT INTO replay_bundles (original_job_id, created_at) VALUES ('b-old',?), ('b-new',?)`, old40, recent)

	res, err := ApplyRetentionPlan(ctx, db, RetentionPlan{Name: "system.cleanup", Ops: DefaultRetentionOps(now)}, false, false)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	deleted := func(table string) int64 {
		t.Helper()
		for _, row := range res.Tables {
			if row.Table == table {
				return row.DeletedRows
			}
		}
		t.Fatalf("%s missing from retention result", table)
		return 0
	}
	if got := deleted("monitor_enqueue_outbox"); got != 1 {
		t.Fatalf("monitor_enqueue_outbox deleted = %d, want 1 (settled row only)", got)
	}
	if got := deleted("run_resource_reports"); got != 1 {
		t.Fatalf("run_resource_reports deleted = %d, want 1 (old report only)", got)
	}
	if got := deleted("replay_bundles"); got != 1 {
		t.Fatalf("replay_bundles deleted = %d, want 1 (40-day-old bundle)", got)
	}

	count := func(table string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	if n := count("monitor_enqueue_outbox"); n != 2 {
		t.Fatalf("monitor_enqueue_outbox remaining = %d, want 2 (pending + recent)", n)
	}
}

// semantic_cache_entries lives in the cache plane, which has no jobs, run or
// media tables: the union plan must prune it there and skip everything else.
// It is keyed on stored_at (the observation time), and 30 days is the window
// that keeps the persistent cache useful without letting it grow forever.
func TestDefaultRetentionOpsPrunesSemanticCache(t *testing.T) {
	db := openRetentionTestDB(t)
	ctx := context.Background()
	if _, err := db.Exec(`CREATE TABLE semantic_cache_entries (
		cache_key TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		payload BLOB NOT NULL,
		schema_version TEXT NOT NULL,
		stored_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("ddl: %v", err)
	}

	now := time.Now().UTC()
	insert := func(key, storedAt string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO semantic_cache_entries (cache_key, kind, payload, schema_version, stored_at)
			VALUES (?, 'ner', x'00', 'semantic-cache/v1', ?)`, key, storedAt); err != nil {
			t.Fatalf("insert %s: %v", key, err)
		}
	}
	insert("old", now.AddDate(0, 0, -40).Format(time.RFC3339Nano))
	insert("inside-window", now.AddDate(0, 0, -20).Format(time.RFC3339Nano))

	res, err := ApplyRetentionPlan(ctx, db, RetentionPlan{Name: "system.cleanup", Ops: DefaultRetentionOps(now)}, false, false)
	if err != nil {
		t.Fatalf("apply retention: %v", err)
	}
	var cacheRow *TableRetentionResult
	for i := range res.Tables {
		if res.Tables[i].Table == "semantic_cache_entries" {
			cacheRow = &res.Tables[i]
			break
		}
	}
	if cacheRow == nil {
		t.Fatal("semantic_cache_entries missing from retention result")
	}
	if cacheRow.Skipped {
		t.Fatalf("semantic_cache_entries unexpectedly skipped: %s", cacheRow.SkipReason)
	}
	if cacheRow.DeletedRows != 1 {
		t.Fatalf("semantic_cache_entries deleted = %d, want 1 (40-day-old row only)", cacheRow.DeletedRows)
	}

	var remaining string
	if err := db.QueryRow(`SELECT cache_key FROM semantic_cache_entries`).Scan(&remaining); err != nil {
		t.Fatalf("read remaining row: %v", err)
	}
	if remaining != "inside-window" {
		t.Fatalf("remaining row = %q, want the 20-day-old entry", remaining)
	}
}
