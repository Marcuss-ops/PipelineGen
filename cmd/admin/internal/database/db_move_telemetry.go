// cmd/admin/internal/database/db_move_telemetry.go
//
// `admin db move-telemetry` moves historical telemetry rows out of the
// primary/media SQLite DB into the planes that own them:
//   - api_requests, resource_observations -> observability DB
//   - render_attempt_analytics            -> cache DB
//   - run_observability (empty)            -> dropped
//
// Rows are copied with INSERT OR IGNORE, verified by destination count, and
// the source table is dropped only after the copy is confirmed. Stop the
// service before running it, then VACUUM the media DB.
package database

import (
	"context"
	"database/sql"
	"flag"
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	storage "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite"
	"go.uber.org/zap"
)

// RunDBMoveTelemetry moves historical telemetry tables to their canonical plane.
func RunDBMoveTelemetry(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db move-telemetry", flag.ExitOnError)
	dataDir := fs.String("data-dir", "./data", "root data directory")
	dryRun := fs.Bool("dry-run", false, "report row counts without moving anything")
	if err := fs.Parse(args); err != nil {
		return err
	}

	fullCfg, err := config.Get()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if *dataDir != "" && *dataDir != "./data" {
		fullCfg.Storage.DataDir = *dataDir
	}
	log, _ := zap.NewProduction()
	defer func() { _ = log.Sync() }()

	ds, err := storage.OpenSet(storage.StorageConfig{
		DataDir:             fullCfg.Storage.AbsDataDir(),
		ObservabilityDBPath: fullCfg.Storage.ObservabilityDBFullPath(),
		CacheDBPath:         fullCfg.Storage.CacheDBFullPath(),
		JobsDBPath:          fullCfg.Storage.JobsDBFullPath(),
	}, log)
	if err != nil {
		return fmt.Errorf("open set: %w", err)
	}
	defer func() { _ = ds.Close() }()

	// One *sql.Conn on the primary for ATTACH + queries: the attached
	// databases must be visible to the same connection.
	conn, err := ds.Primary.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	if *dryRun {
		for _, spec := range []struct{ table, dest string }{
			{"api_requests", "observability"},
			{"resource_observations", "observability"},
			{"render_attempt_analytics", "cache"},
			{"run_observability", "drop"},
		} {
			var n int64
			if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM main.`+spec.table).Scan(&n); err != nil {
				fmt.Printf("%s: absent (%v)\n", spec.table, err)
				continue
			}
			fmt.Printf("%s: %d rows -> %s\n", spec.table, n, spec.dest)
		}
		return nil
	}

	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS obs`, ds.Observability.Path()); err != nil {
		return fmt.Errorf("attach observability: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS cache`, ds.Cache.Path()); err != nil {
		return fmt.Errorf("attach cache: %w", err)
	}

	for _, table := range []string{"api_requests", "resource_observations"} {
		if err := moveTelemetryTable(ctx, conn, table, "obs"); err != nil {
			return err
		}
	}
	if err := moveTelemetryTable(ctx, conn, "render_attempt_analytics", "cache"); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `DROP TABLE IF EXISTS main.run_observability`); err != nil {
		return fmt.Errorf("drop main.run_observability: %w", err)
	}
	return nil
}

// moveTelemetryTable copies main.<table> into <dest>.<table> and drops the
// source only after verifying that the destination covers the source count.
func moveTelemetryTable(ctx context.Context, conn *sql.Conn, table, dest string) error {
	var sourceExists int
	if err := conn.QueryRowContext(ctx,
		`SELECT count(*) FROM main.sqlite_master WHERE type='table' AND name=?`, table).Scan(&sourceExists); err != nil {
		return fmt.Errorf("inspect main.%s: %w", table, err)
	}
	if sourceExists == 0 {
		return nil
	}
	var n int64
	if err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM main.%s`, table)).Scan(&n); err != nil {
		return fmt.Errorf("count main.%s: %w", table, err)
	}
	if n == 0 {
		if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS main.%s`, table)); err != nil {
			return fmt.Errorf("drop empty main.%s: %w", table, err)
		}
		return nil
	}
	var destExists int
	if err := conn.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM %s.sqlite_master WHERE type='table' AND name=?`, dest), table).Scan(&destExists); err != nil {
		return fmt.Errorf("inspect %s.%s: %w", dest, table, err)
	}
	if destExists == 0 {
		return fmt.Errorf("destination %s.%s does not exist", dest, table)
	}
	var before int64
	if err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.%s`, dest, table)).Scan(&before); err != nil {
		return fmt.Errorf("count before %s.%s: %w", dest, table, err)
	}
	// Same baseline schema on both planes; a column mismatch is an error, not
	// a silent partial copy.
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(
		`INSERT OR IGNORE INTO %s.%s SELECT * FROM main.%s`, dest, table, table)); err != nil {
		return fmt.Errorf("copy %s -> %s: %w", table, dest, err)
	}
	var after int64
	if err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM %s.%s`, dest, table)).Scan(&after); err != nil {
		return fmt.Errorf("count after %s.%s: %w", dest, table, err)
	}
	if after-before < n {
		return fmt.Errorf("copy %s: destination gained %d rows (before=%d after=%d), source has %d — copy incompleta", table, after-before, before, after, n)
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DROP TABLE main.%s`, table)); err != nil {
		return fmt.Errorf("drop main.%s: %w", table, err)
	}
	return nil
}
