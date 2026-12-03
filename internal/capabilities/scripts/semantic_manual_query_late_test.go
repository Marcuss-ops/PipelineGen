package scriptgeneration

import (
	"testing"

	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestApplyCallerImageSearchesReportsLateQuery(t *testing.T) {
	plan := &SemanticProductionPlan{Units: []generationcontract.SemanticProductionUnit{{
		SceneID: "scene-1", RequiresMedia: true, Status: ProductionUnitPlanned,
		SearchStatus: ProductionSearchSatisfied,
	}}}
	added := semanticplan.ApplyCallerImageSearches(plan, []mediadomain.SegmentMediaSearch{{
		SegmentID: "scene-1", Slot: mediadomain.SlotSecondaryImage, Query: "courthouse exterior",
	}}, nil)
	if added != 0 {
		t.Fatalf("late query was applied to a settled unit: added=%d", added)
	}
	if plan.Metrics.SearchesTooLate != 1 {
		t.Fatalf("late query metric = %d, want 1", plan.Metrics.SearchesTooLate)
	}
}
