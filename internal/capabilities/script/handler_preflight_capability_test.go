package script

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
)

// The preflight must answer the execution-policy question with the same probe
// the runner uses, before the Master creates an attempt (2026-12-09: the run
// died with EXECUTION_POLICY_INCOMPATIBLE after TTS).
func TestScriptPreflightRefusesAnUnsatisfiableExecutionPolicy(t *testing.T) {
	runtimefacts.SetFinalJobHandoffWired(true)
	t.Cleanup(func() { runtimefacts.SetFinalJobHandoffWired(true) })
	SetFinalJobCapabilityProbe(func(context.Context, scriptgen.GenerateRequest) error {
		return errors.New("EXECUTION_POLICY_INCOMPATIBLE: no queue lane accepts gpu=required")
	})
	t.Cleanup(func() { SetFinalJobCapabilityProbe(nil) })

	rec := postFinalJobPreflightRaw(t, finalJobPreflightPayload(true))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"FINAL_JOB_CAPABILITY_UNAVAILABLE", "EXECUTION_POLICY_INCOMPATIBLE"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightPassesWhenTheProbeAccepts(t *testing.T) {
	runtimefacts.SetFinalJobHandoffWired(true)
	t.Cleanup(func() { runtimefacts.SetFinalJobHandoffWired(true) })
	SetFinalJobCapabilityProbe(func(context.Context, scriptgen.GenerateRequest) error { return nil })
	t.Cleanup(func() { SetFinalJobCapabilityProbe(nil) })

	rec := postFinalJobPreflightRaw(t, finalJobPreflightPayload(true))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
}

// An unwired probe is reported, never silently treated as a pass.
func TestScriptPreflightWarnsWhenTheCapabilityProbeIsUnwired(t *testing.T) {
	runtimefacts.SetFinalJobHandoffWired(true)
	t.Cleanup(func() { runtimefacts.SetFinalJobHandoffWired(true) })
	SetFinalJobCapabilityProbe(nil)

	rec := postFinalJobPreflightRaw(t, finalJobPreflightPayload(true))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200 with a warning", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "FINAL_JOB_CAPABILITY_UNVERIFIED") {
		t.Fatalf("body = %s, want FINAL_JOB_CAPABILITY_UNVERIFIED", rec.Body.String())
	}
}
