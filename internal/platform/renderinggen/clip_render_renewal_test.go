package renderinggen

import (
	"context"
	"testing"

	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

type renewingQueue struct {
	states    map[string]string
	submitted []string
}

func (q *renewingQueue) Submit(_ context.Context, job renderqueue.RenderQueueJob) error {
	if _, exists := q.states[job.ID]; exists {
		return renderqueue.ErrJobExists
	}
	q.states[job.ID] = renderqueue.RenderQueueStatePending
	q.submitted = append(q.submitted, job.ID)
	return nil
}

func (q *renewingQueue) Get(_ context.Context, id string) (renderqueue.RenderQueueJob, error) {
	state, ok := q.states[id]
	if !ok {
		return renderqueue.RenderQueueJob{}, queueclient.ErrNotFound
	}
	return renderqueue.RenderQueueJob{ID: id, State: state}, nil
}

// Ticket 08 acceptance: a parent retry after a cancelled row must not reuse the
// dead id, and the caller must be told which remote id this attempt addresses.
func TestClipRenderExecutorSubmitRenewsCancelledIdentity(t *testing.T) {
	plan := validClipPlan(t)
	q := &renewingQueue{states: map[string]string{
		plan.RunID: renderqueue.RenderQueueStateCancelled,
	}}
	executor, err := NewClipRenderExecutor(q)
	if err != nil {
		t.Fatal(err)
	}
	executor.SetChunking(0, 0, 0) // force the single-job path regardless of duration

	resolved, err := executor.SubmitResolved(context.Background(), plan)
	if err != nil {
		t.Fatalf("SubmitResolved: %v", err)
	}
	want := plan.RunID + ":retry-2"
	if resolved != want {
		t.Fatalf("resolved id = %q, want %q", resolved, want)
	}
	if len(q.submitted) != 1 || q.submitted[0] != want {
		t.Fatalf("submitted ids = %v, want only the renewed id", q.submitted)
	}
	if q.states[plan.RunID] != renderqueue.RenderQueueStateCancelled {
		t.Fatal("the tombstone must never be mutated into a runnable state")
	}

	// A retry of the same plan (the parent job retried again) is idempotent on
	// the renewed id, not a third row.
	resolvedAgain, err := executor.SubmitResolved(context.Background(), plan)
	if err != nil {
		t.Fatalf("second SubmitResolved: %v", err)
	}
	if resolvedAgain != want || len(q.submitted) != 1 {
		t.Fatalf("retry = %q, submissions = %v; want idempotent %q", resolvedAgain, q.submitted, want)
	}
}
