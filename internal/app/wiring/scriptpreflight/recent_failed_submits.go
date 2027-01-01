package scriptpreflight

import (
	"context"
	"time"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	sqlitejobs "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
)

// recentFailedSubmitsAdapter maps the job store's terminal attempt rows onto
// the narrow retry-budget port the script capability consumes.
type recentFailedSubmitsAdapter struct {
	store *sqlitejobs.SQLiteStore
}

func NewRecentFailedSubmitsAdapter(store *sqlitejobs.SQLiteStore) scriptapi.RecentFailedSubmitReader {
	if store == nil {
		return nil
	}
	return &recentFailedSubmitsAdapter{store: store}
}

// RecentSubmits satisfies the unified SubmissionLedger port with one query.
func (a *recentFailedSubmitsAdapter) RecentSubmits(ctx context.Context, project string, since time.Time, limit int) ([]scriptapi.SubmissionRecord, error) {
	rows, err := a.store.RecentSubmits(ctx, project, since, limit)
	if err != nil {
		return nil, err
	}
	out := make([]scriptapi.SubmissionRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, scriptapi.SubmissionRecord{
			JobID: row.JobID, Status: row.Status,
			PayloadSHA256: row.PayloadSHA256, CreatedAt: row.CreatedAt,
			InfrastructureFailure: row.InfrastructureFailure,
		})
	}
	return out, nil
}

func (a *recentFailedSubmitsAdapter) RecentPayloadSubmits(ctx context.Context, project string, since time.Time, limit int) ([]scriptapi.DuplicatePayloadHit, error) {
	rows, err := a.store.RecentPayloadSubmits(ctx, project, since, limit)
	if err != nil {
		return nil, err
	}
	out := make([]scriptapi.DuplicatePayloadHit, 0, len(rows))
	for _, row := range rows {
		out = append(out, scriptapi.DuplicatePayloadHit{
			JobID: row.JobID, Status: row.Status,
			PayloadSHA256: row.PayloadSHA256, CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

func (a *recentFailedSubmitsAdapter) RecentFailedSubmits(ctx context.Context, project string, since time.Time, limit int) ([]scriptapi.RecentFailedSubmit, error) {
	rows, err := a.store.RecentFailedSubmits(ctx, project, since, limit)
	if err != nil {
		return nil, err
	}
	out := make([]scriptapi.RecentFailedSubmit, 0, len(rows))
	for _, row := range rows {
		out = append(out, scriptapi.RecentFailedSubmit{
			JobID:         row.JobID,
			CorrelationID: row.CorrelationID,
			PayloadSHA256: row.PayloadSHA256,
			CreatedAt:     row.CreatedAt,
		})
	}
	return out, nil
}
