package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	outbox "github.com/Marcuss-ops/PipelineGen/internal/kernel/outbox"
)

// JobLookup is the narrow read port used to validate that a queued script
// event still points at a durable job row before the outbox event is acked.
type JobLookup interface {
	Get(context.Context, string) (*job.Job, error)
}

// RunMaterializer ensures the durable submission run ledger row exists and
// points at the committed job. Implementations must be idempotent.
type RunMaterializer interface {
	EnsureSubmissionRun(ctx context.Context, runID, jobID, idempotencyKey string) error
}

type ScriptGenerateQueuedHandler struct {
	jobs JobLookup
	runs RunMaterializer
}

func NewScriptGenerateQueuedHandler(jobs JobLookup) (*ScriptGenerateQueuedHandler, error) {
	return NewScriptGenerateQueuedHandlerWithRuns(jobs, nil)
}

func NewScriptGenerateQueuedHandlerWithRuns(jobs JobLookup, runs RunMaterializer) (*ScriptGenerateQueuedHandler, error) {
	if jobs == nil {
		return nil, fmt.Errorf("script.generate.queued handler: jobs repository is required")
	}
	return &ScriptGenerateQueuedHandler{jobs: jobs, runs: runs}, nil
}

func (h *ScriptGenerateQueuedHandler) EventType() string {
	return outbox.EventScriptGenerateQueued
}

func (h *ScriptGenerateQueuedHandler) IdempotencyKey() string {
	return outbox.EventScriptGenerateQueued + ".job-validate.v1"
}

func (h *ScriptGenerateQueuedHandler) Handle(ctx context.Context, evt outbox.Event) error {
	var payload struct {
		OperationID    string `json:"operation_id"`
		JobID          string `json:"job_id"`
		RunID          string `json:"run_id"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.Unmarshal([]byte(evt.PayloadJSON), &payload); err != nil {
		return fmt.Errorf("script.generate.queued payload: %w", err)
	}
	if payload.OperationID == "" || payload.JobID == "" {
		return fmt.Errorf("script.generate.queued payload missing operation_id or job_id")
	}
	j, err := h.jobs.Get(ctx, payload.JobID)
	if err != nil {
		return fmt.Errorf("script.generate.queued lookup job %q: %w", payload.JobID, err)
	}
	if j == nil {
		return fmt.Errorf("script.generate.queued references missing job %q", payload.JobID)
	}
	if payload.RunID != "" && h.runs != nil {
		if err := h.runs.EnsureSubmissionRun(ctx, payload.RunID, payload.JobID, payload.IdempotencyKey); err != nil {
			return fmt.Errorf("script.generate.queued materialize run %q: %w", payload.RunID, err)
		}
	}
	return nil
}
