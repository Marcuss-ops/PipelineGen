package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// PayloadSubmitHit is one active or successful job with the same canonical
// payload hash in the same project.
type PayloadSubmitHit struct {
	JobID         string
	Status        string
	PayloadSHA256 string
	CreatedAt     time.Time
}

// RecentPayloadSubmits returns active or successful script.generate jobs for
// project created since the given time. The caller compares the payload hash
// (canonical SHA-256) to detect duplicate submissions.
func (r *SQLiteStore) RecentPayloadSubmits(ctx context.Context, project string, since time.Time, limit int) ([]PayloadSubmitHit, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("recent payload submits: SQLite store is not configured")
	}
	if project == "" || limit <= 0 {
		return nil, nil
	}
	typeName := string(job.TypeScriptGenerate)
	rows, err := r.db.QueryContext(ctx, `
		SELECT j.id, j.status, p.payload, j.created_at
		FROM jobs j
		JOIN job_payloads p ON p.job_id = j.id
		WHERE j.type = ? AND j.project = ?
		  AND j.status IN (?, ?, ?, ?)
		  AND j.created_at >= ?
		  AND p.payload_hash != ''
		ORDER BY j.created_at DESC
		LIMIT ?`,
		typeName, project,
		string(job.StatusQueued), string(job.StatusRunning), string(job.StatusSucceeded), "SCHEDULED",
		since.UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, fmt.Errorf("recent payload submits: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []PayloadSubmitHit
	for rows.Next() {
		var hit PayloadSubmitHit
		var payload, created string
		if err := rows.Scan(&hit.JobID, &hit.Status, &payload, &created); err != nil {
			return nil, fmt.Errorf("recent payload submits: scan: %w", err)
		}
		var normalized any
		if err := json.Unmarshal([]byte(payload), &normalized); err == nil {
			hit.PayloadSHA256 = scriptpkg.CanonicalPayloadSHA256(normalized)
		}
		if parsed, err := time.Parse(time.RFC3339, created); err == nil {
			hit.CreatedAt = parsed
		}
		out = append(out, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recent payload submits: iterate: %w", err)
	}
	return out, nil
}
