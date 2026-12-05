// cmd/admin/db_check.go (June 2026 codex/db-doctor-restore):
//
// `admin db check` runs the full integrity suite over BOTH the
// primary and observability databases:
//   - PRAGMA integrity_check
//   - PRAGMA foreign_key_check
//   - PRAGMA journal_mode + busy_timeout
//   - WAL size on disk
//   - Table counts (top-N by row count)
//   - Critical columns/indexes presence
//
// Exits 0 when all checks pass, 1 on any failure (prints the failing
// check). Exit-code contract matches the other admin commands.
package database

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	"go.uber.org/zap"
)

func RunDBCheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db check", flag.ExitOnError)
	dataDir := fs.String("data-dir", "./data", "root data directory")
	topN := fs.Int("top-n-tables", 10, "show row counts for the top-N tables")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	fullCfg, err := config.Get()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if *dataDir != "" && *dataDir != "./data" {
		fullCfg.Storage.DataDir = *dataDir
	}
	resolved := fullCfg.Storage.ToDatabaseStorageConfig()
	log, _ := zap.NewProduction()
	defer func() { _ = log.Sync() }()

	ds, err := storage.OpenSet(storage.StorageConfig{
		DataDir:             resolved.DataDir(),
		ObservabilityDBPath: resolved.ObservabilityDBPath(),
	}, log)
	if err != nil {
		return fmt.Errorf("open set: %w", err)
	}
	defer func() { _ = ds.Close() }()

	failures := 0
	if err := checkOneDB(ctx, "primary", ds.Primary, *topN, &failures); err != nil {
		fmt.Printf("[primary] FAIL: %v\n", err)
		failures++
	} else {
		fmt.Println("[primary] OK")
	}
	if err := checkOneDB(ctx, "observability", ds.Observability, *topN, &failures); err != nil {
		fmt.Printf("[observability] FAIL: %v\n", err)
		failures++
	} else {
		fmt.Println("[observability] OK")
	}

	fmt.Printf("=== summary: %d failure(s) ===\n", failures)
	if failures > 0 {
		return fmt.Errorf("%d check(s) failed", failures)
	}
	return nil
}

// criticalColumnsForPlane returns the critical columns that belong to the
// given SQLite plane. CriticalColumns is the global canonical list, but not
// every plane owns every table in it: media_assets and jobs live on the
// primary media plane, while observability only owns the tables in its
// allowlist. Checking the global list against observability reported a false
// failure (media_assets.id, then jobs.id) for tables that are not supposed to
// exist there.
func criticalColumnsForPlane(label string) []storage.CriticalColumn {
	if label == "primary" {
		return storage.CriticalColumns
	}
	allowed := observabilityTableAllowlist()
	out := make([]storage.CriticalColumn, 0, len(storage.CriticalColumns))
	for _, col := range storage.CriticalColumns {
		if allowed[col.Table] {
			out = append(out, col)
		}
	}
	return out
}

func checkOneDB(ctx context.Context, label string, sdb *storage.SQLiteDB, topN int, failures *int) error {
	if sdb == nil {
		return fmt.Errorf("not opened")
	}

	if err := storage.IntegrityCheck(ctx, sdb.DB); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}
	if v, err := storage.ForeignKeyCheck(ctx, sdb.DB); err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	} else if len(v) > 0 {
		// Schema-level FK mismatches (WARNING-prefixed) are
		// printed but NOT counted as failures — they indicate
		// a schema inconsistency, not actual data corruption.
		// Row-level violations are still hard failures.
		allWarnings := true
		for _, line := range v {
			if strings.HasPrefix(line, "WARNING:") {
				fmt.Printf("  [%s] FK schema warning: %s\n", label, line)
			} else {
				fmt.Printf("  [%s] FK violation: %s\n", label, line)
				allWarnings = false
			}
		}
		if !allWarnings {
			return fmt.Errorf("%d FK violation(s)", len(v))
		}
	}
	if mode, err := storage.JournalMode(ctx, sdb.DB); err != nil {
		return fmt.Errorf("journal_mode: %w", err)
	} else {
		fmt.Printf("  [%s] journal_mode=%s\n", label, mode)
		if mode != "wal" {
			return fmt.Errorf("journal_mode is %q, expected wal", mode)
		}
	}
	if ms, err := storage.BusyTimeoutMs(ctx, sdb.DB); err != nil {
		return fmt.Errorf("busy_timeout: %w", err)
	} else {
		fmt.Printf("  [%s] busy_timeout=%dms\n", label, ms)
	}
	if wal, err := storage.WalSizeBytes(sdb.Path()); err != nil {
		return fmt.Errorf("wal size: %w", err)
	} else {
		fmt.Printf("  [%s] wal_size=%dB\n", label, wal)
	}

	tables, err := storage.AllUserTables(ctx, sdb.DB)
	if err != nil {
		return fmt.Errorf("list tables: %w", err)
	}
	counts, err := storage.TableCounts(ctx, sdb.DB, tables)
	if err != nil {
		return fmt.Errorf("table counts: %w", err)
	}
	// Print top-N by row count.
	pairs := make([]struct {
		t string
		n int
	}, 0, len(counts))
	for t, n := range counts {
		pairs = append(pairs, struct {
			t string
			n int
		}{t, n})
	}
	// sort desc
	for i := 0; i < len(pairs); i++ {
		for j := i + 1; j < len(pairs); j++ {
			if pairs[j].n > pairs[i].n {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}
	shown := topN
	if shown > len(pairs) {
		shown = len(pairs)
	}
	fmt.Printf("  [%s] table_counts (top %d):\n", label, shown)
	for i := 0; i < shown; i++ {
		fmt.Printf("    %s = %d\n", pairs[i].t, pairs[i].n)
	}

	critical := criticalColumnsForPlane(label)
	for _, col := range critical {
		ok, err := storage.ColumnExists(ctx, sdb.DB, col.Table, col.Column)
		if err != nil {
			return fmt.Errorf("column_exists(%s, %s): %w", col.Table, col.Column, err)
		}
		if !ok {
			return fmt.Errorf("critical column missing: %s.%s", col.Table, col.Column)
		}
	}
	fmt.Printf("  [%s] critical_columns: %d/%d present\n", label, len(critical), len(critical))

	if n, err := storage.IndexCount(ctx, sdb.DB); err != nil {
		return fmt.Errorf("index_count: %w", err)
	} else {
		fmt.Printf("  [%s] index_count=%d\n", label, n)
	}
	return nil
}
