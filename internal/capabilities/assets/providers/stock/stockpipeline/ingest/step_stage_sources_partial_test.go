// Package stockpipeline — step_stage_sources_partial_test.go
//
// Ticket 01 regression: a multi-source request must be able to survive ONE
// slow/failed source when the operator opts into allow_partial_sources. The
// surviving sources keep their clips, the failed source stays visible in
// SourceErrors, and the run does not return ErrStockStageSourcesIncomplete.
package ingest

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
)

func TestStockStageSources_AllowPartialSourcesKeepsNMinusOne(t *testing.T) {
	urls := []string{
		"https://example.com/slow.mp4",
		"https://example.com/ok-a.mp4",
		"https://example.com/ok-b.mp4",
	}

	stager := &boundedStagingStager{
		failURLs: map[string]bool{urls[0]: true},
	}
	runner := newStagingFakeRunner(stageSourcePlans(urls...), stager, 2)
	runner.runInput.AllowPartialSources = true

	if err := (StockStageSourcesStep{}).Run(context.Background(), runner); err != nil {
		t.Fatalf("Run with allow_partial_sources: %v (want partial success, not %v)", err, core.ErrStockStageSourcesIncomplete)
	}

	staged := runner.State().StagedAssets
	if len(staged) != 2 {
		t.Fatalf("StagedAssets = %d, want 2 (N-1 usable sources)", len(staged))
	}
	if staged[0].SourceID != urls[1] || staged[1].SourceID != urls[2] {
		t.Fatalf("StagedAssets = [%q, %q], want [%q, %q]",
			staged[0].SourceID, staged[1].SourceID, urls[1], urls[2])
	}

	plans := runner.State().Plan
	if len(plans) != 2 {
		t.Fatalf("Plan = %d clips, want 2 (failed source plans dropped)", len(plans))
	}
	for _, plan := range plans {
		if plan.SourceID == urls[0] {
			t.Fatalf("plan for failed source %q must be dropped", urls[0])
		}
	}
	if got := runner.State().SourceErrors[urls[0]]; got == "" {
		t.Fatalf("SourceErrors[%q] is empty; the failure must stay visible in the result", urls[0])
	}
}
