package adapters

import (
	"errors"
	"testing"
)

func TestRenderFailureBreakerStopsThirdIdenticalAttempt(t *testing.T) {
	breaker := newRenderFailureBreaker()
	plan := "yt_qHb2Oeo_g6A_43_137_v1:en"
	if err := breaker.Allow(plan); err != nil {
		t.Fatalf("first attempt blocked: %v", err)
	}
	breaker.Record(plan, "render_start")
	if err := breaker.Allow(plan); err != nil {
		t.Fatalf("second attempt blocked: %v", err)
	}
	breaker.Record(plan, "encoder_open")
	err := breaker.Allow(plan)
	if !errors.Is(err, ErrRepeatedRenderStall) {
		t.Fatalf("third attempt error = %v, want ErrRepeatedRenderStall", err)
	}
	breaker.Record(plan, "repeated_stall_skipped")

	// A successful render clears the plan; a later legitimate retry may run.
	breaker.Reset(plan)
	if err := breaker.Allow(plan); err != nil {
		t.Fatalf("plan not reset after success: %v", err)
	}
}

func TestRenderFailureBreakerIsPerPlan(t *testing.T) {
	breaker := newRenderFailureBreaker()
	breaker.Record("plan-a", "render_failed")
	breaker.Record("plan-a", "render_failed")
	if err := breaker.Allow("plan-a"); err == nil {
		t.Fatal("plan-a should be blocked")
	}
	if err := breaker.Allow("plan-b"); err != nil {
		t.Fatalf("unrelated plan blocked: %v", err)
	}
}

func TestEndpointIncidentDoesNotPoisonDeterministicBreaker(t *testing.T) {
	if !IsEndpointIncident(errors.New("ipc render prepared stall: job-1 on socket /tmp/a")) {
		t.Fatal("prepared stall must be classified as endpoint incident")
	}
	if IsEndpointIncident(errors.New("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP")) {
		t.Fatal("a deterministic plan error must not be an endpoint incident")
	}
	b := newRenderFailureBreaker()
	b.Record("plan-1", "compile_failed")
	if err := b.Allow("plan-1"); err != nil {
		t.Fatalf("first deterministic failure must still be allowed: %v", err)
	}
	b.Record("plan-1", "compile_failed")
	if err := b.Allow("plan-1"); !errors.Is(err, ErrRepeatedRenderStall) {
		t.Fatalf("second identical failure must trip breaker, got %v", err)
	}
}
