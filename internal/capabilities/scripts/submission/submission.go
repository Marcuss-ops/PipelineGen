package submission

import (
	"context"
	"time"
)

// SubmissionCommit is the single result of an atomic submit: the job is in the
// queue and the GenerationRun ledger will converge to the same identity.
type SubmissionCommit struct {
	JobID          string
	RunID          string
	PayloadHash    string
	IdempotencyKey string
	CreatedAt      time.Time
}

// CreateRunInput is the minimal ledger input the atomic submitter records.
type CreateRunInput struct {
	RunID          string
	IdempotencyKey string
	PayloadHash    string
}

// SubmitRequest is the narrow submit input accepted by AtomicSubmitter.
type SubmitRequest struct {
	IdempotencyKey string
	PayloadHash    string
}

// AtomicSubmitter hides the ordering between job commit and run ledger write
// so callers cannot observe a QUEUED job with a FAILED run or an orphan run.
type AtomicSubmitter interface {
	SubmitAndRecordRun(ctx context.Context, req SubmitRequest, run CreateRunInput) (*SubmissionCommit, error)
}
