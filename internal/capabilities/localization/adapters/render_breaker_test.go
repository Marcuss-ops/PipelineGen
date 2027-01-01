package adapters

import (
	"errors"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"go.uber.org/zap"
)

func TestRenderFailureBreakerStopsThirdIdenticalAttempt(t *testing.T) {
	breaker := newRenderFailureBreaker()
	plan := "yt_qHb2Oeo_g6A_43_137_v1:en"
	if err := breaker.Allow(plan); err != nil {
		t.Fatalf("first attempt blocked: %v", err)
	}
	breaker.Record(plan, "encoder_open")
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

func TestSkippedAttemptsPreserveRootFailure(t *testing.T) {
	b := newRenderFailureBreaker()
	a := &RenderPlanExecutor{breaker: b, log: zap.NewNop()}
	b.Record("plan", "render_failed")
	b.Record("plan", "render_failed")
	for i := 0; i < 5; i++ {
		err := b.Allow("plan")
		if err == nil {
			t.Fatal("expected blocked attempt")
		}
		a.logPhaseFailure("repeated_stall_skipped", "plan", zap.Error(err))
	}
	if b.fails["plan"] != 2 || b.last["plan"] != "render_failed" {
		t.Fatalf("unexpected breaker state: %v", b.Allow("plan"))
	}
}

func TestBreakerOnlyCountsMatchingPlanFaults(t *testing.T) {
	b := newRenderFailureBreaker()
	for _, e := range []error{errors.New("ipc render stalled"), errors.New("gpu_admission_failed"), cliprender.ErrBackendUnavailable, cliprender.ErrRenderStalled} {
		b.recordPlanError("p", e)
	}
	if b.entries != 0 {
		t.Fatal("infrastructure poisoned breaker")
	}
	b.recordPlanError("p", cliprender.ErrInvalidClipPlan)
	b.recordPlanError("p", cliprender.ErrClipPlanDrift)
	if b.Allow("p") != nil {
		t.Fatal("different failures counted together")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); b.recordPlanError("p", cliprender.ErrClipPlanDrift) }()
	}
	wg.Wait()
	if b.fails["p"] != 2 || b.Allow("p") == nil || b.Allow("p:ass:other") != nil {
		t.Fatal("incorrect failure budget")
	}
}
