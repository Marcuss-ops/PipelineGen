package mediaops

import (
	"context"
	"database/sql"
	"fmt"
)

// QualityCheckResult is one row of the `admin db quality` gate output.
type QualityCheckResult struct {
	Check     string `json:"check"`
	Value     int64  `json:"value"`
	Threshold int64  `json:"threshold"`
	Unit      string `json:"unit"`
	OK        bool   `json:"ok"`
}

type qualityCheckDef struct {
	Name      string
	SQL       string
	Threshold int64
	Unit      string
}

// qualityChecks are the canonical data-quality and freshness checks for the
// media PostgreSQL database (audit 2026-12-23, ticket 11). They live here so
// the SQL stays in the PostgreSQL media operations plane rather than in an
// admin command.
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

// RunQualityChecks evaluates every canonical quality check against db and
// returns the per-check results. A failed check sets OK=false in the result;
// callers decide how to gate on it.
func RunQualityChecks(ctx context.Context, db *sql.DB) ([]QualityCheckResult, error) {
	if db == nil {
		return nil, fmt.Errorf("db quality: nil database")
	}
	results := make([]QualityCheckResult, 0, len(qualityChecks))
	for _, c := range qualityChecks {
		var v int64
		if err := db.QueryRowContext(ctx, c.SQL).Scan(&v); err != nil {
			return nil, fmt.Errorf("quality check %s: %w", c.Name, err)
		}
		results = append(results, QualityCheckResult{
			Check:     c.Name,
			Value:     v,
			Threshold: c.Threshold,
			Unit:      c.Unit,
			OK:        v <= c.Threshold,
		})
	}
	return results, nil
}
