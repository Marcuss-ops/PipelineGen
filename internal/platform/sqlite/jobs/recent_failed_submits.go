package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// FailedSubmitAttempt is one terminal failed/cancelled script.generate row as
// seen by the duplicate-submit guard. Only identity facts cross this port; the
// job payload stays in SQLite.
type FailedSubmitAttempt struct {
	JobID         string
	CorrelationID string
	PayloadSHA256 string
	CreatedAt     time.Time
}

// RecentFailedSubmits reads the attempts that produced no video. It is used
// before a new submit to stop a third run of the same payload after two
// deterministic failures; a changed payload hash starts a fresh budget.
func (r *SQLiteStore) RecentFailedSubmits(ctx context.Context, project string, since time.Time, limit int) ([]FailedSubmitAttempt, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("recent failed submits: SQLite store is not configured")
	}
	if project == "" || limit <= 0 {
		return nil, nil
	}
	typeName := string(job.TypeScriptGenerate)
	rows, err := r.db.QueryContext(ctx, `
		SELECT j.id, j.correlation_id,
		       COALESCE((SELECT p.payload FROM job_payloads p WHERE p.job_id = j.id), '') AS payload,
		       j.created_at
		FROM jobs j
		WHERE j.type = ? AND j.project = ?
		  AND j.status IN (?, ?)
		  AND j.created_at >= ?
		ORDER BY j.created_at DESC
		LIMIT ?`,
		typeName, project, job.StatusFailed, job.StatusCancelled, since.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, fmt.Errorf("recent failed submits: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []FailedSubmitAttempt
	for rows.Next() {
		var attempt FailedSubmitAttempt
		var payload, created string
		if err := rows.Scan(&attempt.JobID, &attempt.CorrelationID, &payload, &created); err != nil {
			return nil, fmt.Errorf("recent failed submits: scan: %w", err)
		}
		var normalized any
		if err := json.Unmarshal([]byte(payload), &normalized); err == nil {
			attempt.PayloadSHA256 = scriptpkg.CanonicalPayloadSHA256(normalized)
		}
		if parsed, err := time.Parse(time.RFC3339, created); err == nil {
			attempt.CreatedAt = parsed
		}
		out = append(out, attempt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recent failed submits: iterate: %w", err)
	}
	return out, nil
}
