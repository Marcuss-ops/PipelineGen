// semantic_production_plan_facade.go — compatibility facade over the
// semanticplan leaf.
//
// The implementation moved to scripts/semanticplan because it is pure contract
// manipulation: it reads a consolidation and identities and writes the
// executable plan, with no runner state and no I/O. The historical root names
// stay here so in-tree callers see a relocation, not an API break — the same
// facade discipline the package already applies to its other extracted leaves.
package scriptgeneration

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// SemanticProductionPlanSchema versions the planner-owned execution view.
const SemanticProductionPlanSchema = semanticplan.Schema

// SemanticProductionPlanConfig is the planner budget, owned by semanticplan.
type SemanticProductionPlanConfig = semanticplan.Config

// DefaultSemanticProductionPlanConfig returns the certified run budget.
func DefaultSemanticProductionPlanConfig() SemanticProductionPlanConfig {
	return semanticplan.DefaultConfig()
}

// PlanScriptProduction derives the executable plan from one analysed batch.
func PlanScriptProduction(result *ScriptSemanticResult, configs ...SemanticProductionPlanConfig) (*contract.SemanticVisualConsolidation, *contract.SemanticProductionPlan, *contract.SemanticSearchFeedback, error) {
	return semanticplan.PlanScriptProduction(result, configs...)
}

// BuildSemanticProductionPlan applies the run budget to the consolidated view.
func BuildSemanticProductionPlan(consolidation *contract.SemanticVisualConsolidation, identities []contract.SemanticIdentity, config SemanticProductionPlanConfig) (*contract.SemanticProductionPlan, error) {
	return semanticplan.BuildPlan(consolidation, identities, config)
}

// ApplyCallerImageSearches attaches caller-authored image searches to a plan.
func ApplyCallerImageSearches(plan *contract.SemanticProductionPlan, searches []mediadomain.SegmentMediaSearch, assignments []mediadomain.SegmentMediaAssignment) int {
	return semanticplan.ApplyCallerImageSearches(plan, searches, assignments)
}
