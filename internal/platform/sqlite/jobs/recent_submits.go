package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SubmissionRecord is one row of the unified submission ledger: failed,
// active and succeeded attempts in one projection (SG-08).
type SubmissionRecord struct {
	JobID         string
	Status        string
	PayloadSHA256 string
	CreatedAt     time.Time
}

// RecentSubmits returns every relevant script.generate attempt for a project
// in one index-friendly query.
func (r *SQLiteStore) RecentSubmits(ctx context.Context, project string, since time.Time, limit int) ([]SubmissionRecord, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("recent submits: SQLite store is not configured")
	}
	if project == "" || limit <= 0 {
		return nil, nil
	}
	typeName := string(job.TypeScriptGenerate)
	rows, err := r.db.QueryContext(ctx, `
		SELECT j.id, j.status,
		       COALESCE(p.payload, ''),
		       j.created_at
		FROM jobs j
		LEFT JOIN job_payloads p ON p.job_id = j.id
		WHERE j.type = ? AND j.project = ?
		  AND j.status IN (?, ?, ?, ?, ?, ?, ?)
		  AND j.created_at >= ?
		ORDER BY j.created_at DESC
		LIMIT ?`,
		typeName, project,
		string(job.StatusFailed), string(job.StatusCancelled),
		string(job.StatusQueued), string(job.StatusRunning), string(job.StatusSucceeded),
		"SCHEDULED", "LEASED",
		since.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, fmt.Errorf("recent submits: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []SubmissionRecord
	for rows.Next() {
		var record SubmissionRecord
		var payload, created string
		if err := rows.Scan(&record.JobID, &record.Status, &payload, &created); err != nil {
			return nil, fmt.Errorf("recent submits: scan: %w", err)
		}
		if payload != "" {
			var normalized any
			if err := json.Unmarshal([]byte(payload), &normalized); err == nil {
				record.PayloadSHA256 = scriptpkg.CanonicalPayloadSHA256(normalized)
			}
		}
		if parsed, err := time.Parse(time.RFC3339, created); err == nil {
			record.CreatedAt = parsed
		}
		out = append(out, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recent submits: iterate: %w", err)
	}
	return out, nil
}
