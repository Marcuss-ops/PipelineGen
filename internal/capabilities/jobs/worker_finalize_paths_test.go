package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.uber.org/zap/zaptest"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/outbox"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

// flakyTransientBroker models the typed contract emitted by the platform
// completion boundary. The jobs capability never constructs a driver error.
type flakyTransientBroker struct {
	failuresRemaining int
	calls             int
}

func (f *flakyTransientBroker) CompleteWithArtifacts(context.Context, CompleteWithArtifactsCommand) ([]string, error) {
	f.calls++
	if f.failuresRemaining > 0 {
		f.failuresRemaining--
		return nil, &retry.TransientInfrastructureError{Err: errors.New("storage contention")}
	}
	return []string{"asset-1"}, nil
}

var _ CompletionPort = (*flakyTransientBroker)(nil)

// recordingJobStore records the terminal decision the worker emits and leaves
// every other job.Store method nil on the embedded interface. A second writer
// (the retired Fail()+DeadLetter() pair) would therefore panic instead of
// passing unnoticed, which is the point: the worker must reach terminal state
// through exactly one fenced call.
type recordingJobStore struct {
	job.Store
	calls  int
	cmd    job.FinalizeAttemptCommand
	result job.FinalizeAttemptResult
	err    error
}

func (s *recordingJobStore) FinalizeAttempt(_ context.Context, cmd job.FinalizeAttemptCommand) (job.FinalizeAttemptResult, error) {
	s.calls++
	s.cmd = cmd
	return s.result, s.err
}

func newFinalizeTestWorker(t *testing.T, store job.Store) *Worker {
	t.Helper()
	w := NewWorker(WorkerDeps{
		ID:        "test-worker-" + t.Name(),
		Log:       zaptest.NewLogger(t),
		LeaseTTL:  time.Minute,
		PollEvery: time.Second,
	})
	w.repo = store
	return w
}

// TestFinalizeJobFailure_IsOneFencedTransaction pins the shape of the terminal
// failure decision: status, DLQ archive and the canonical job.completed outbox
// event travel in ONE command carrying the lease fence, instead of the former
// Fail() followed by an unfenced DeadLetter().
func TestFinalizeJobFailure_IsOneFencedTransaction(t *testing.T) {
	const jobID = "job-fail"
	store := &recordingJobStore{result: job.FinalizeAttemptResult{
		JobID: jobID, FinalStatus: job.StatusFailed, NewRevision: 8, DLQRecorded: true,
	}}
	w := newFinalizeTestWorker(t, store)

	j := &job.Job{ID: jobID, Type: "script.generate", RetryCount: 2, Payload: json.RawMessage(`{"k":"v"}`)}
	w.finalizeJobFailure(context.Background(), j, w.id, "lease-1", 7, "boom", true)

	if store.calls != 1 {
		t.Fatalf("FinalizeAttempt calls = %d, want exactly 1", store.calls)
	}
	if store.cmd.Outcome != job.OutcomeFailedPermanent {
		t.Errorf("outcome = %q, want FAILED_PERMANENT", store.cmd.Outcome)
	}
	if store.cmd.WorkerID != w.id || store.cmd.LeaseID != "lease-1" || store.cmd.ExpectedRevision != 7 {
		t.Errorf("fence = (worker=%q lease=%q rev=%d), want (%q, lease-1, 7)",
			store.cmd.WorkerID, store.cmd.LeaseID, store.cmd.ExpectedRevision, w.id)
	}
	if got := string(store.cmd.DLQPayload); got != `{"k":"v"}` {
		t.Errorf("DLQPayload = %q, want the job payload snapshot", got)
	}
	if store.cmd.EventType != "job_failed" {
		t.Errorf("EventType = %q, want job_failed", store.cmd.EventType)
	}
	if len(store.cmd.OutboxEvents) != 1 {
		t.Fatalf("OutboxEvents = %d, want the canonical job.completed trigger", len(store.cmd.OutboxEvents))
	}
	if got, want := store.cmd.OutboxEvents[0].EventKey, outbox.JobCompletedEventKey(jobID); got != want {
		t.Errorf("outbox event_key = %q, want %q", got, want)
	}
}

// TestFinalizeJobFailure_LeaseLostWritesNothing pins the P0 regression: when the
// lease was stolen, the worker performs no second write. Any call other than
// FinalizeAttempt panics on the embedded nil Store, so this test failing means
// the split Fail/DeadLetter path came back.
func TestFinalizeJobFailure_LeaseLostWritesNothing(t *testing.T) {
	store := &recordingJobStore{err: fmt.Errorf("%w: lease mismatch", job.ErrLeaseLost)}
	w := newFinalizeTestWorker(t, store)

	j := &job.Job{ID: "job-stolen", Type: "script.generate"}
	w.finalizeJobFailure(context.Background(), j, w.id, "stale-lease", 7, "boom", true)

	if store.calls != 1 {
		t.Fatalf("FinalizeAttempt calls = %d, want exactly 1", store.calls)
	}
	if store.result.DLQRecorded {
		t.Error("DLQRecorded = true after a rejected lease fence, want false")
	}
}

func TestFinalizeJobArtifactPath_RetriesTypedTransientCompletionError(t *testing.T) {
	broker := &flakyTransientBroker{failuresRemaining: 2}
	w := NewWorker(WorkerDeps{
		ID:        "test-worker-" + t.Name(),
		Log:       zaptest.NewLogger(t),
		LeaseTTL:  time.Minute,
		PollEvery: time.Second,
		Backoff:   BackoffConfig{},
	}).WithBroker(broker)

	manifest := &job.ArtifactManifest{
		SchemaVersion: job.SchemaVersionArtifactManifestV1,
		WorkflowID:    "wf-retry",
		JobID:         "job_retry:script_json",
		Artifacts: []job.Artifact{
			{
				ID:       "job_retry:script_json",
				Kind:     job.ArtifactKindScriptJSON,
				Path:     "/tmp/job_retry/script.json",
				Filename: "script.json",
				MIMEType: "application/json",
				Required: true,
			},
		},
	}
	result := map[string]any{job.ManifestKey: manifestToRawJSON(t, manifest)}

	ids := w.finalizeJobArtifactPath(context.Background(), &job.Job{ID: "job_retry", Type: "script.generate"}, w.id, "lease-1", 1, result)
	if broker.calls != 3 {
		t.Fatalf("expected 3 CompleteWithArtifacts calls (2 transient + 1 success), got %d", broker.calls)
	}
	if len(ids) != 1 || ids[0] != "asset-1" {
		t.Fatalf("expected canonical asset id [asset-1], got %v", ids)
	}
}
