package media

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	pgmediaops "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
	pgmigration "github.com/Marcuss-ops/PipelineGen/migrations/postgres"
)

// openWithAppName builds the pgx-backed *sql.DB with an explicit
// application_name so pg_stat_activity can attribute connections to the
// service that opened them (audit 2026-12-23, ticket 09). An
// application_name already present in the DSN wins.
func openWithAppName(dsn, appName string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DSN: %w", err)
	}
	if cfg.RuntimeParams["application_name"] == "" && appName != "" {
		cfg.RuntimeParams["application_name"] = appName
	}
	return stdlib.OpenDB(*cfg), nil
}

// OpenMediaPostgres opens and validates the PostgreSQL media SSOT database.
// It never falls back to SQLite or pgvector for media writes or reads.
func OpenMediaPostgres(ctx context.Context, cfg *config.Config) (*sql.DB, error) {
	if cfg == nil {
		return nil, fmt.Errorf("media PostgreSQL: configuration is nil")
	}
	if err := cfg.MediaPostgreSQL.Validate(); err != nil {
		return nil, err
	}
	db, err := openWithAppName(cfg.MediaPostgreSQL.DSN, "pipelinegen-media")
	if err != nil {
		return nil, fmt.Errorf("media PostgreSQL: open: %w", err)
	}
	db.SetMaxOpenConns(cfg.MediaPostgreSQL.MaxOpenConnections)
	db.SetMaxIdleConns(cfg.MediaPostgreSQL.MaxIdleConnections)
	if cfg.MediaPostgreSQL.ConnMaxLifetimeSeconds > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.MediaPostgreSQL.ConnMaxLifetimeSeconds) * time.Second)
	}
	if cfg.MediaPostgreSQL.ConnMaxIdleSeconds > 0 {
		db.SetConnMaxIdleTime(time.Duration(cfg.MediaPostgreSQL.ConnMaxIdleSeconds) * time.Second)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("media PostgreSQL: health check failed: %w", err)
	}
	// The media migration ledger (media_schema_migrations, migration 014) is
	// applied fail-closed at boot. RunMediaMigrations is idempotent; a modified
	// embedded migration or a failing DDL aborts startup instead of serving a
	// half-migrated media plane.
	if _, err := pgmediaops.RunMediaMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("media PostgreSQL: run media migrations: %w", err)
	}
	// The folder projection is required by BuildRepoBundle before the first
	// catalog read/write. Keep this idempotent bootstrap at the single media
	// connection boundary so a deployment that missed migration 007 cannot
	// enter a restart loop with "relation clip_folders does not exist".
	if err := ensureMediaClipFoldersSchema(ctx, db, pgmigration.MediaClipFoldersDDL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("media PostgreSQL: ensure clip_folders schema: %w", err)
	}
	return db, nil
}

// RequireMediaPostgres is the ONLY engine decision point for the media plane.
// Disabled means the media plane is intentionally not deployed. Enabled means
// PostgreSQL is mandatory: invalid configuration, an empty DSN, or an
// unreachable backend aborts composition. There is no SQLite/pgvector fallback.
func RequireMediaPostgres(ctx context.Context, cfg *config.Config) (*sql.DB, error) {
	if cfg == nil || !cfg.MediaPostgreSQL.Enabled {
		return nil, nil
	}
	return OpenMediaPostgres(ctx, cfg)
}
