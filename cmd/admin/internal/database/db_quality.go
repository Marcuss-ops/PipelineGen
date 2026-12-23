// cmd/admin/internal/database/db_quality.go
//
// `admin db quality` runs the canonical data-quality and freshness checks
// against the media PostgreSQL database (audit 2026-12-23, ticket 11). Each
// check has an explicit threshold; the command exits non-zero when a check
// breaches it, so a timer can alert without parsing logs.
package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type qualityCheckDef struct {
	Name      string
	SQL       string
	Threshold int64
	Unit      string
}

type qualityCheckResult struct {
	Check     string `json:"check"`
	Value     int64  `json:"value"`
	Threshold int64  `json:"threshold"`
	Unit      string `json:"unit"`
	OK        bool   `json:"ok"`
}

var qualityChecks = []qualityCheckDef{
	{"media_assets:missing_created_at_ts", `SELECT count(*) FROM media_assets WHERE created_at_ts IS NULL`, 0, "rows"},
	{"media_assets:missing_content_sha256_pct", `SELECT COALESCE(round(100.0*count(*) FILTER (WHERE content_sha256 IS NULL OR content_sha256='')/NULLIF(count(*),0)),0)::bigint FROM media_assets`, 30, "pct"},
	{"media_assets:missing_duration_pct", `SELECT COALESCE(round(100.0*count(*) FILTER (WHERE duration_ms IS NULL OR duration_ms=0)/NULLIF(count(*),0)),0)::bigint FROM media_assets`, 60, "pct"},
	{"media_assets:duplicate_youtube_identity", `SELECT count(*) FROM (SELECT source_provider, source_video_id, start_ms, end_ms FROM media_assets WHERE source_provider='youtube' GROUP BY 1,2,3,4 HAVING count(*)>1) d`, 0, "groups"},
	{"outbox:pending_older_than_1h", `SELECT count(*) FROM outbox_events WHERE status IN ('pending','processing') AND created_at_ts < now()-interval '1 hour'`, 0, "rows"},
	{"outbox:dead_letter_backlog", `SELECT count(*) FROM outbox_events WHERE status='dead_letter'`, 5000, "rows"},
	{"media:stale_since_1h", `SELECT CASE WHEN max(updated_at_ts) < now()-interval '1 hour' THEN 1 ELSE 0 END FROM media_assets`, 0, "bool"},
	{"render:stale_since_6h", `SELECT CASE WHEN max(created_at) < now()-interval '6 hours' THEN 1 ELSE 0 END FROM render_jobs`, 0, "bool"},
}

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

	results := make([]qualityCheckResult, 0, len(qualityChecks))
	anyFailed := false
	for _, c := range qualityChecks {
		var v int64
		if err := db.QueryRowContext(ctx, c.SQL).Scan(&v); err != nil {
			return fmt.Errorf("quality check %s: %w", c.Name, err)
		}
		ok := v <= c.Threshold
		if !ok {
			anyFailed = true
		}
		results = append(results, qualityCheckResult{Check: c.Name, Value: v, Threshold: c.Threshold, Unit: c.Unit, OK: ok})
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
