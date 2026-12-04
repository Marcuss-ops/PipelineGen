package cliprender

import (
	"errors"
	"strings"
	"testing"
)

// sealedOverlayPlan builds a valid sealed plan carrying ONE overlay segment
// so the overlay contract can be mutated and re-sealed case by case. Re-sealing
// matters: Validate reports digest drift BEFORE the semantic checks, so a
// mutated-but-unsealed plan would fail with ErrClipPlanDrift and the overlay
// assertion below would pass for the wrong reason.
func sealedOverlayPlan(t *testing.T) ClipRenderPlanV1 {
	t.Helper()
	in := baseCompileInput()
	in.DurationMS = 4000
	in.Overlay = &PlanOverlayInput{
		Segments: []PlanOverlayInputSegment{{
			Segment: &OverlaySegment{
				RenderJobID: "render-overlay-001",
				RenderKey:   "rk-overlay-001",
				LocalPath:   "/scratch/overlay-segment.mp4",
				SHA256:      strings.Repeat("b", 64),
				SizeBytes:   2048,
			},
			StartMS: 1000,
			EndMS:   3000,
		}},
	}
	plan, err := Compile(in)
	if err != nil {
		t.Fatalf("Compile overlay plan: %v", err)
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("fixture overlay plan must be valid: %v", err)
	}
	return plan
}

// TestPlanValidate_OverlayContract pins the overlay block of the sealed-plan
// contract. It is the direct coverage the overlay validation lacked: the only
// other overlay fixtures live in platform/renderinggen and exercise the chunk
// policy, not Validate.
func TestPlanValidate_OverlayContract(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ClipRenderPlanV1)
	}{
		{
			// A declared overlay with no segment claims an overlay and
			// composites nothing — the single worst outcome.
			"declared overlay without segments",
			func(p *ClipRenderPlanV1) { p.Overlay = &PlanOverlay{} },
		},
		{
			"segment without a path",
			func(p *ClipRenderPlanV1) {
				p.Overlay.Segments[0].Path = ""
			},
		},
		{
			"segment with a non-canonical sha256",
			func(p *ClipRenderPlanV1) {
				p.Overlay.Segments[0].SHA256 = "b"
			},
		},
		{
			"segment with an empty window",
			func(p *ClipRenderPlanV1) {
				p.Overlay.Segments[0].StartMS = 2000
				p.Overlay.Segments[0].EndMS = 2000
			},
		},
		{
			"segment with a negative start",
			func(p *ClipRenderPlanV1) {
				p.Overlay.Segments[0].StartMS = -1
			},
		},
		{
			"segment window past the clip duration",
			func(p *ClipRenderPlanV1) {
				p.Overlay.Segments[0].EndMS = 9000
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := sealedOverlayPlan(t)
			tc.mutate(&plan)
			if err := plan.Seal(); err != nil {
				t.Fatalf("re-seal mutated plan: %v", err)
			}
			err := plan.Validate()
			if err == nil {
				t.Fatal("mutated overlay contract must not validate")
			}
			if !errors.Is(err, ErrInvalidClipPlan) {
				t.Fatalf("overlay violation must wrap ErrInvalidClipPlan, got %v", err)
			}
			if errors.Is(err, ErrClipPlanDrift) {
				t.Fatalf("re-sealed plan must not report digest drift, got %v", err)
			}
		})
	}
}
