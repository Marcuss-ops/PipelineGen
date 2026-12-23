// cmd/admin/internal/database/db_quality.go
//
// `admin db quality` runs the canonical data-quality and freshness checks
// against the media PostgreSQL database (audit 2026-12-23, ticket 11). Each
// check has an explicit threshold; the command exits non-zero when a check
// breaches it, so a timer can alert without parsing logs. The checks live in
// mediaops so the PostgreSQL media operations plane owns the SQL.
package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/mediaops"
)

// RunDBQuality evaluates the canonical quality/freshness checks.
func RunDBQuality(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db quality", flag.ExitOnError)
	dsnFlag := fs.String("postgres-dsn", "", "PostgreSQL media DSN (default PIPELINEGEN_MEDIA_POSTGRES_DSN)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dsn := *dsnFlag
	if dsn == "" {
		dsn = os.Getenv("PIPELINEGEN_MEDIA_POSTGRES_DSN")
	}
	if dsn == "" {
		return fmt.Errorf("postgres DSN is required (flag or PIPELINEGEN_MEDIA_POSTGRES_DSN)")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping postgres: %w", err)
	}

	results, err := mediaops.RunQualityChecks(ctx, db)
	if err != nil {
		return err
	}
	anyFailed := false
	for _, r := range results {
		if !r.OK {
			anyFailed = true
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(results); err != nil {
		return err
	}
	if anyFailed {
		return fmt.Errorf("data quality gate failed")
	}
	return nil
}
