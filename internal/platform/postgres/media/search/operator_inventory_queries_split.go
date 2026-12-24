package search

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/operator"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

func (r *OperatorInventoryReader) listProcessing(ctx context.Context, assetID string) ([]asset.ProcessingRecord, error) {
	// Migration 026 converted asset_processing.created_at/updated_at in place
	// to TIMESTAMPTZ and dropped the TEXT started_at/completed_at siblings.
	q := `SELECT asset_id, step, status, started_at_ts, completed_at_ts, error_message, attempt_count, metadata_json
	FROM asset_processing
	WHERE asset_id = $1
	ORDER BY updated_at DESC`

	rows, err := r.db.QueryContext(ctx, q, assetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []asset.ProcessingRecord
	for rows.Next() {
		var rec asset.ProcessingRecord
		var status, errMsg, meta string
		// started_at_ts / completed_at_ts are NULLABLE TIMESTAMPTZ on the
		// PostgreSQL asset_processing table, so a still-running step scans as
		// NULL and must stay distinguishable from the zero timestamp.
		var startedAt, completedAt sql.NullString
		if err := rows.Scan(&rec.AssetID, &rec.Step, &status, &startedAt, &completedAt, &errMsg, &rec.AttemptCount, &meta); err != nil {
			return nil, err
		}
		rec.Status = asset.ProcessingStatus(status)
		if startedAt.Valid && startedAt.String != "" {
			t := parseOperatorTime(startedAt.String)
			rec.StartedAt = &t
		}
		if completedAt.Valid && completedAt.String != "" {
			t := parseOperatorTime(completedAt.String)
			rec.CompletedAt = &t
		}
		rec.ErrorMessage = errMsg
		rec.MetadataJSON = meta
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// listOutboxEvents is bounded at 50 rows: the Inspector shows recent activity,
// and an asset with a pathological retry history must not be able to make the
// detail page arbitrarily expensive.
func (r *OperatorInventoryReader) listOutboxEvents(ctx context.Context, assetID string) ([]operator.OutboxEventProjection, error) {
	q := `SELECT event_type, aggregate_id, event_key, status, attempt_count, last_error, created_at_ts, updated_at_ts
	FROM outbox_events
	WHERE aggregate_id = $1
	ORDER BY created_at_ts DESC
	LIMIT 50`
	rows, err := r.db.QueryContext(ctx, q, assetID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []operator.OutboxEventProjection
	for rows.Next() {
		var ev operator.OutboxEventProjection
		var createdAt, updatedAt string
		if err := rows.Scan(&ev.EventType, &ev.AggregateID, &ev.EventKey, &ev.Status, &ev.AttemptCount, &ev.LastError, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		ev.CreatedAt = parseOperatorTime(createdAt)
		ev.UpdatedAt = parseOperatorTime(updatedAt)
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// loadMetadata surfaces metadata_json as a typed map for the Inspector's
// advanced tabs. An empty/default document is an EMPTY MAP, not an error: most
// assets legitimately carry no metadata.
func (r *OperatorInventoryReader) loadMetadata(ctx context.Context, assetID string) (map[string]any, error) {
	var raw sql.NullString
	if err := r.db.QueryRowContext(ctx, `SELECT metadata_json FROM media_assets WHERE id = $1`, assetID).Scan(&raw); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(raw.String)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
		return nil, err
	}
	return m, nil
}
