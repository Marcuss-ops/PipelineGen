package finaljob

import (
	"strings"
	"testing"
)

// TestFinalJobPlanDryRunRefusesOffGOPGridWindow pins the r4 (2026-12-09)
// failure at the earliest boundary: a plan whose segment starts off the 2s
// keyframe grid is refused before the hand-off, not by SegmentPreparer after
// the voiceover.
func TestFinalJobPlanDryRunRefusesOffGOPGridWindow(t *testing.T) {
	plan, assets := dryRunFixture(t)
	if len(plan.VideoTracks) == 0 || len(plan.VideoTracks[0].Segments) == 0 {
		t.Fatal("fixture has no video segment")
	}
	// Only a prepared scene fragment is copied window-for-window; stock and
	// overlay artifacts are placed by the Master and are exempt by design.
	assets[0].Role = "clip"
	plan.VideoTracks[0].Segments[0].SourceInUS = 1_083_333

	report := DryRunFinalJobPlan(plan, assets)
	if report.OK() {
		t.Fatalf("dry-run accepted an off-grid window: %+v", report)
	}
	joined := report.Error().Error()
	if !strings.Contains(joined, DryRunCodeOffGOPGrid) {
		t.Fatalf("error = %s, want %s", joined, DryRunCodeOffGOPGrid)
	}
}

// TestFinalJobPlanDryRunAcceptsAlignedWindow keeps the gate honest: an aligned
// fixture must stay green.
func TestFinalJobPlanDryRunAcceptsAlignedWindow(t *testing.T) {
	plan, assets := dryRunFixture(t)
	report := DryRunFinalJobPlan(plan, assets)
	if !report.OK() {
		t.Fatalf("aligned fixture refused: %v", report.Error())
	}
}
