package vscomposition

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialvariety"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phasescheduler"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderdedupe"
)

type fakePublisher struct{ calls int }

func (p *fakePublisher) PublishDelivered(_ context.Context, _ finalization.FinalPlanEvent, _ string) (finalization.DeliveryReceipt, error) {
	p.calls++
	return finalization.DeliveryReceipt{
		DriveFileID: "drive-1", VerifiedRemote: true,
		VerificationMethod: "drive-get", DeliveryStatus: "DELIVERED",
	}, nil
}

func TestCompilePlanUsesOneRenderForEquivalentPlacements(t *testing.T) {
	c := New(nil)
	key := renderdedupe.VariantKey{SourceSHA256: "src", Language: "it", ProfileSHA256: "p1",
		RendererVersion: "r1", SourceInMS: 0, SourceOutMS: 5000}
	reqs := []renderdedupe.Request{
		{Key: key, PlacementID: "a", SceneID: "s1", Index: 0},
		{Key: key, PlacementID: "b", SceneID: "s2", Index: 1},
	}
	event, compiled := c.CompilePlan("run-1", reqs, 0, 0)
	if compiled.Stats.Placements != 2 || compiled.Stats.UniqueVariants != 1 {
		t.Fatalf("unexpected stats: %+v", compiled.Stats)
	}
	if event.Event != "RENDER_PLAN_COMPILED" || event.GPURequired != 1 {
		t.Fatalf("unexpected event: %+v", event)
	}
	if detail := event.OperatorDetail(); !strings.Contains(detail, "placements=2") || !strings.Contains(detail, "gpu_required=1") {
		t.Fatalf("operator detail lost the placement/render distinction: %s", detail)
	}
	if compiled.Groups[0].Placements[0].PlacementID != "a" || compiled.Groups[0].Placements[1].PlacementID != "b" {
		t.Fatal("compile changed editorial order")
	}
}

func TestPreflightGateFreezesPlanSHA(t *testing.T) {
	c := New(nil)
	gate := c.PreflightGate("sha-a", mediapreflight.PreflightResult{})
	if !gate.ValidFor("sha-a") || gate.ValidFor("sha-b") || gate.ValidFor("") {
		t.Fatal("gate must accept only its own non-empty plan SHA")
	}
	blocked := c.PreflightGate("sha-a", mediapreflight.PreflightResult{Failures: []mediapreflight.PreflightFailure{{Category: "SUBTITLE_TRANSLATOR_UNAVAILABLE"}}})
	if !blocked.Blocks() || blocked.ValidFor("sha-a") {
		t.Fatal("a failed preflight must never authorize GPU fan-out")
	}
}

func TestSchedulerRequiresPreflightAndBoundsRenderLane(t *testing.T) {
	c := New(nil)
	c.Scheduler.Register("bad", phasescheduler.TTS, false)
	if err := c.Advance("bad", phasescheduler.Render); !errors.Is(err, phasescheduler.ErrPreflightRequired) {
		t.Fatalf("want PREFLIGHT_REQUIRED, got %v", err)
	}
	c.Scheduler.Register("one", phasescheduler.TTS, true)
	c.Scheduler.Register("two", phasescheduler.TTS, true)
	if err := c.Advance("one", phasescheduler.Render); err != nil {
		t.Fatalf("first render must be admitted: %v", err)
	}
	if err := c.Advance("two", phasescheduler.Render); !errors.Is(err, phasescheduler.ErrCapacity) {
		t.Fatalf("want PHASE_CAPACITY on the single GPU lane, got %v", err)
	}
}

func TestFinalizerPublishesOnceAndReusesVerifiedReceipt(t *testing.T) {
	publisher := &fakePublisher{}
	c := New(publisher)
	event := finalization.FinalPlanEvent{Event: "FINAL_PLAN_READY", RunID: "run-1", PlanSHA256: "plan-1"}
	receipt := finalization.DeliveryReceipt{RunID: "run-1", PlanSHA256: "plan-1",
		OutputSHA256: "out-1", DriveFolderID: "folder-1"}
	first, err := c.Finalize(context.Background(), event, receipt)
	if err != nil {
		t.Fatalf("first finalize: %v", err)
	}
	if first.DeliveryStatus != "DELIVERED" || !first.VerifiedRemote {
		t.Fatalf("receipt is not certified: %+v", first)
	}
	second, err := c.Finalize(context.Background(), event, receipt)
	if err != nil {
		t.Fatalf("reuse must succeed: %v", err)
	}
	if second.DriveFileID != "drive-1" || publisher.calls != 1 {
		t.Fatalf("second publish uploaded again: calls=%d receipt=%+v", publisher.calls, second)
	}
}

func TestVarietyWarningsAreAdvisory(t *testing.T) {
	c := New(nil)
	report := c.Variety([]editorialvariety.Appearance{
		{ClipID: "c1", StartUS: 0}, {ClipID: "c1", StartUS: 5_000_000},
	}, nil)
	if len(report.Warnings) == 0 || report.Warnings[0].Code != "REUSE_TOO_CLOSE" {
		t.Fatalf("expected an advisory REUSE_TOO_CLOSE, got %+v", report.Warnings)
	}
	if report.UniqueClips != 1 || report.Placements != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
}
