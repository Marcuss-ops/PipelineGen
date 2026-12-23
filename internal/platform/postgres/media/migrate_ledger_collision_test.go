package media_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	pgmediaops "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
)

// TestMediaLedgerDoesNotCollideWithRenderLedger proves the media runner uses
// its dedicated media_schema_migrations ledger even when RenderingGen's
// schema_migrations(version TEXT, applied_at) already exists in the same
// database (audit 2026-12-23, ticket 02).
func TestMediaLedgerDoesNotCollideWithRenderLedger(t *testing.T) {
	dsn, ok := requirePostgresDSN(t)
	if !ok {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	requireDestructiveTestDatabase(t)

	database := fmt.Sprintf("ledger_collision_%d", time.Now().UnixNano())
	admin, err := sql.Open("pgx", dsnWithDatabase(t, dsn, "postgres"))
	if err != nil {
		t.Fatalf("open admin: %v", err)
	}
	defer func() { _ = admin.Close() }()
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE "`+database+`"`); err != nil {
		t.Fatalf("create throwaway database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP DATABASE IF EXISTS "`+database+`" WITH (FORCE)`)
	})

	db, err := sql.Open("pgx", dsnWithDatabase(t, dsn, database))
	if err != nil {
		t.Fatalf("open throwaway db: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(ctx, `CREATE EXTENSION IF NOT EXISTS vector`); err != nil {
		t.Fatalf("create vector extension: %v", err)
	}

	// RenderingGen's ledger shape already present.
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		INSERT INTO schema_migrations (version) VALUES ('001_render_jobs.sql');`); err != nil {
		t.Fatalf("seed render ledger: %v", err)
	}

	report, err := pgmediaops.RunMediaMigrations(ctx, db)
	if err != nil {
		t.Fatalf("RunMediaMigrations with render ledger present: %v", err)
	}
	if len(report.Applied) == 0 {
		t.Fatal("expected media migrations to be applied on the fresh throwaway database")
	}
	var mediaRows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM media_schema_migrations`).Scan(&mediaRows); err != nil {
		t.Fatalf("media_schema_migrations missing: %v", err)
	}
	if mediaRows == 0 {
		t.Fatal("media_schema_migrations is empty")
	}
	var renderRows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&renderRows); err != nil {
		t.Fatalf("read render ledger: %v", err)
	}
	if renderRows != 1 {
		t.Fatalf("render ledger rows = %d, want 1 (must not be touched by media runner)", renderRows)
	}
}
