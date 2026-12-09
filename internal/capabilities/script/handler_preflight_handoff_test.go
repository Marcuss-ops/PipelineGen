package script

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
)

// TestScriptPreflightRejectsFinalJobWhenHandoffIsNotWired pins the 2026-12-09
// split-brain incident: a process that cannot dispatch the remote final job
// answered ok and killed the request after TTS/overlay. The 422 must name the
// missing handoff, not defer the failure to PUBLISHING_DOCUMENTS.
func TestScriptPreflightRejectsFinalJobWhenHandoffIsNotWired(t *testing.T) {
	runtimefacts.SetFinalJobHandoffWired(false)
	t.Cleanup(func() { runtimefacts.SetFinalJobHandoffWired(true) })

	rec := postFinalJobPreflightRaw(t, finalJobPreflightPayload(true))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "FINAL_JOB_HANDOFF_NOT_WIRED") {
		t.Fatalf("body = %s, want FINAL_JOB_HANDOFF_NOT_WIRED", body)
	}
	if !strings.Contains(body, `"final_job_handoff_wired":false`) {
		t.Fatalf("body = %s, want the wiring fact in the report", body)
	}
}

// A non-final payload is unaffected by the handoff.
func TestScriptPreflightAllowsNonFinalPayloadWithoutHandoff(t *testing.T) {
	runtimefacts.SetFinalJobHandoffWired(false)
	t.Cleanup(func() { runtimefacts.SetFinalJobHandoffWired(true) })

	rec := postFinalJobPreflightRaw(t, finalJobPreflightPayload(false))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
}
