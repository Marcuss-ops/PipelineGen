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
// duplicate-overlap gate. Rows of the same explicit episode_id AND revision are
// excluded as technical retries of that approved text; another revision of the
// same episode and every other episode remain compared. Rows without
// episode_id stay visible and blocking until reconciled. When the candidate
// has no episode_id, the legacy fallback excludes the same known project.
func (r *ScriptRepository) RecentNarratives(ctx context.Context, project, episodeID, episodeRevision, language string, limit int) ([]scriptports.RecentNarrative, error) {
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
	episodeID = strings.TrimSpace(episodeID)
	episodeRevision = strings.TrimSpace(episodeRevision)
	if episodeRevision == "" {
		episodeRevision = "1"
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, COALESCE(topic, ''), COALESCE(language, ''), COALESCE(narrative_text, ''),
		       COALESCE(created_at, ''),
		       CASE WHEN COALESCE(episode_id, '') <> '' THEN episode_id
		            WHEN json_valid(metadata_json) THEN COALESCE(json_extract(metadata_json, '$.episode_id'), '')
		            ELSE '' END,
		       CASE WHEN COALESCE(episode_revision, '') <> '' THEN episode_revision
		            WHEN json_valid(metadata_json) THEN COALESCE(json_extract(metadata_json, '$.episode_revision'), '1')
		            ELSE '1' END,
		       CASE WHEN json_valid(metadata_json)
		            THEN COALESCE(json_extract(metadata_json, '$.project'), '')
		            ELSE '' END
		FROM scripts
		WHERE is_deleted = 0
		  AND COALESCE(narrative_text, '') <> ''
		  AND (? = '' OR language = ?)
		  AND (
		       (? <> '' AND NOT (
		            (CASE WHEN COALESCE(episode_id, '') <> '' THEN episode_id
		                  WHEN json_valid(metadata_json) THEN COALESCE(json_extract(metadata_json, '$.episode_id'), '')
		                  ELSE '' END) = ?
		            AND
		            (CASE WHEN COALESCE(episode_revision, '') <> '' THEN episode_revision
		                  WHEN json_valid(metadata_json) THEN COALESCE(json_extract(metadata_json, '$.episode_revision'), '1')
		                  ELSE '1' END) = ?
		       ))
		       OR (? = '' AND (? = ''
		            OR CASE WHEN json_valid(metadata_json)
		                 THEN COALESCE(json_extract(metadata_json, '$.project'), '')
		                 ELSE '' END = ''
		            OR LOWER(CASE WHEN json_valid(metadata_json)
		                 THEN COALESCE(json_extract(metadata_json, '$.project'), '')
		                 ELSE '' END) <> LOWER(?)))
		       )
		ORDER BY created_at DESC, id DESC
		LIMIT ?`,
		strings.TrimSpace(language), strings.TrimSpace(language),
		episodeID, episodeID, episodeRevision,
		episodeID, project, project,
		limit)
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
		if err := rows.Scan(&rec.ScriptID, &rec.Topic, &rec.Language, &rec.Text, &createdAt, &rec.EpisodeID, &rec.EpisodeRevision, &rec.Project); err != nil {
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
