package scripts

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
)

// RecentNarratives returns the most recently persisted narratives for the
// duplicate-overlap gate. Rows from the same known project are excluded as
// retries of the same logical episode. Other projects and rows predating
// project metadata remain visible to the conservative cross-episode gate.
func (r *ScriptRepository) RecentNarratives(ctx context.Context, project, language string, limit int) ([]scriptports.RecentNarrative, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("recent narratives: script repository is not wired")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	project = strings.TrimSpace(project)
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, COALESCE(topic, ''), COALESCE(language, ''), COALESCE(narrative_text, ''),
		       COALESCE(created_at, ''),
		       CASE WHEN json_valid(metadata_json)
		            THEN COALESCE(json_extract(metadata_json, '$.project'), '')
		            ELSE '' END
		FROM scripts
		WHERE is_deleted = 0
		  AND COALESCE(narrative_text, '') <> ''
		  AND ($1 = '' OR language = $1)
		  AND ($2 = '' OR CASE WHEN json_valid(metadata_json)
		       THEN COALESCE(json_extract(metadata_json, '$.project'), '') ELSE '' END = ''
		       OR LOWER(CASE WHEN json_valid(metadata_json)
		       THEN COALESCE(json_extract(metadata_json, '$.project'), '') ELSE '' END) <> LOWER($2))
		ORDER BY created_at DESC, id DESC
		LIMIT $3`, strings.TrimSpace(language), project, limit)
	if err != nil {
		return nil, fmt.Errorf("recent narratives: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]scriptports.RecentNarrative, 0, limit)
	legacy := 0
	for rows.Next() {
		var (
			rec       scriptports.RecentNarrative
			createdAt string
		)
		if err := rows.Scan(&rec.ScriptID, &rec.Topic, &rec.Language, &rec.Text, &createdAt, &rec.Project); err != nil {
			return nil, fmt.Errorf("recent narratives: scan: %w", err)
		}
		if rec.Project == "" {
			legacy++
		}
		rec.CreatedAt = parseScriptTimestamp(createdAt)
		out = append(out, rec)
		if len(out) >= limit {
			break
		}
	}
	if err := rows.Err(); err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("recent narratives: iterate: %w", err)
	}
	return out, nil
}

// parseScriptTimestamp accepts the canonical SQLite datetime form and the
// RFC3339 form written by newer code. An unknown shape stays the zero time:
// the report must not invent a date.
func parseScriptTimestamp(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04:05Z07:00"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}
