package scriptgeneration

// Re-exports for the small cross-cutting policy seams extracted to
// scripts/seams (build identity stamping, entity-image ownership rule and
// scene-stage recording). The root keeps the historical names for callers.

import (
	"context"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/seams"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

const (
	EntityImageDecisionSemanticPlanner = seams.EntityImageDecisionSemanticPlanner
	EntityImageDecisionMediaPipeline   = seams.EntityImageDecisionMediaPipeline
)

func attachBuildIdentity(result *contract.GenerateResult) { seams.AttachBuildIdentity(result) }

func vidRushEntityImageOwnsDiscovery(plan mediadomain.MediaPlanSpec) bool {
	return seams.VidRushEntityImageOwnsDiscovery(plan)
}

func semanticSearchBatchDisabled(plan mediadomain.MediaPlanSpec) bool {
	return seams.SemanticSearchBatchDisabled(plan)
}

func ResolveEntityImageDecisionOwner(plan mediadomain.MediaPlanSpec) contract.EntityImageDecisionOwner {
	return seams.ResolveEntityImageDecisionOwner(plan)
}

func recordSceneStage(ctx context.Context, sceneID string, stage kernobs.SceneStage, times kernobs.SceneStageTimes, language string, err error) {
	seams.RecordSceneStage(ctx, sceneID, stage, times, language, err)
}
