package handlers

import (
	"context"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
)

type scriptQueuedJobLookup struct{ found bool }

func (s scriptQueuedJobLookup) Get(context.Context, string) (*job.Job, error) {
	if !s.found {
		return nil, nil
	}
	return &job.Job{ID: "job-1"}, nil
}

func TestScriptGenerateQueuedHandlerValidatesDurableJob(t *testing.T) {
	h, err := NewScriptGenerateQueuedHandler(scriptQueuedJobLookup{found: true})
	if err != nil {
		t.Fatal(err)
	}
	if h.EventType() != outboxevents.EventScriptGenerateQueued {
		t.Fatalf("event type = %q", h.EventType())
	}
	err = h.Handle(context.Background(), outboxevents.Event{PayloadJSON: `{"operation_id":"op-1","job_id":"job-1"}`})
	if err != nil {
		t.Fatal(err)
	}
}

type scriptQueuedRunMaterializer struct {
	calls [][3]string
}

func (m *scriptQueuedRunMaterializer) EnsureSubmissionRun(_ context.Context, runID, jobID, idempotencyKey string) error {
	m.calls = append(m.calls, [3]string{runID, jobID, idempotencyKey})
	return nil
}

func TestScriptGenerateQueuedHandlerMaterializesRunFromPayload(t *testing.T) {
	m := &scriptQueuedRunMaterializer{}
	h, err := NewScriptGenerateQueuedHandlerWithRuns(scriptQueuedJobLookup{found: true}, m)
	if err != nil {
		t.Fatal(err)
	}
	err = h.Handle(context.Background(), outboxevents.Event{
		PayloadJSON: `{"operation_id":"op-1","job_id":"job-1","run_id":"run-1","idempotency_key":"idem-1"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 1 || m.calls[0] != [3]string{"run-1", "job-1", "idem-1"} {
		t.Fatalf("materializer calls = %#v", m.calls)
	}
}

func TestScriptGenerateQueuedHandlerRejectsMissingJob(t *testing.T) {
	h, err := NewScriptGenerateQueuedHandler(scriptQueuedJobLookup{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Handle(context.Background(), outboxevents.Event{PayloadJSON: `{"operation_id":"op-1","job_id":"job-1"}`}); err == nil {
		t.Fatal("expected missing job error")
	}
}
