package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPollRenderProjectsOwnerCancellation pins the structured terminal outcome
// used by JF-03. The Master's free-text error is still readable, but the code,
// reason, source, actor and timestamp survive as fields so a retry bot never
// has to guess whether an implicit worker shutdown or an explicit owner stop
// ended the job.
func TestPollRenderProjectsOwnerCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/jobs/job_owner_cancel" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job_owner_cancel","status":"CANCELLED","error":"cancelled by job owner","error_code":"cancelled","cancel_reason":"owner_request","cancel_source":"jobs.cancel","cancelled_by":"operator-1","cancelled_at":"2026-12-21T13:58:20Z"}`))
	}))
	defer server.Close()

	result, err := New(server.URL, "test-token").PollRender(context.Background(), "job_owner_cancel")
	if !errors.Is(err, ErrRemoteJobCancelled) {
		t.Fatalf("PollRender error = %v, want ErrRemoteJobCancelled", err)
	}
	var cancelled *CanceledJobError
	if !errors.As(err, &cancelled) {
		t.Fatalf("error %T does not carry CanceledJobError", err)
	}
	if cancelled.JobID != "job_owner_cancel" || cancelled.Status != "CANCELLED" ||
		cancelled.Reason != "owner_request" || cancelled.Source != "jobs.cancel" ||
		cancelled.Actor != "operator-1" || cancelled.CancelledAt != "2026-12-21T13:58:20Z" {
		t.Fatalf("structured cancellation = %#v", cancelled)
	}
	if !cancelled.OwnerMachine {
		t.Fatal("owner_request must be recognised as an explicit owner cancellation")
	}
	if got := cancelled.StableFailureCode(); got != "REMOTE_JOB_CANCELLED" {
		t.Fatalf("StableFailureCode = %q", got)
	}
	if result.JobID != "job_owner_cancel" || result.CancelReason != "owner_request" || result.CancelledBy != "operator-1" {
		t.Fatalf("result = %#v, want the same structured cancellation", result)
	}
}

func TestPollRenderKeepsHistoricalCancelTextStructured(t *testing.T) {
	// Older Masters expose only `error`. The adapter must not invent a source
	// or actor, but it still has to emit the stable terminal code.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"job_id":"job_legacy_cancel","status":"CANCELLED","error":"cancelled by job owner"}`))
	}))
	defer server.Close()

	_, err := New(server.URL, "test-token").PollRender(context.Background(), "job_legacy_cancel")
	var cancelled *CanceledJobError
	if !errors.As(err, &cancelled) {
		t.Fatalf("error %T does not carry CanceledJobError", err)
	}
	if cancelled.Reason != "cancelled by job owner" || cancelled.Source != "" || cancelled.Actor != "" {
		t.Fatalf("legacy cancellation = %#v, want text-only reason and no invented fields", cancelled)
	}
	if !cancelled.OwnerMachine {
		t.Fatal("the historical owner text must still be recognised")
	}
}
