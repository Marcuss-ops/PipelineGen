package scriptgeneration

import (
	"context"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// replayPreTTSSceneTextSnapshot feeds a persisted scene-text snapshot into the
// coordinator of the CURRENT attempt.
//
// A retry that reuses the pre-TTS checkpoint (preTTSSceneTextSnapshot) never
// re-enters the streaming generator, and the streaming generator's emit
// callback is the only place that submits scenes to the coordinator. The fresh
// coordinator therefore stayed empty, and scene_ready_wait failed in ~0s with
// "scene ready coordinator missing scene 0" on every attempt — masking the
// provider error that actually failed the previous attempt (ticket 30, carte
// v2d: 4/3 attempts burned without a single synthesis).
//
// The replay applies the SAME preparation the emit callback applies, in the
// same order, so a replayed scene is byte-identical to the one the first
// attempt submitted: phrase hints, the no_voiceover cutaway projection, the
// explicit editorial duration, the durable stock binding and the durable
// SceneCommitObserver emission (attempt-scoped, so it must be replayed even
// though the scenes were already committed by the previous attempt).
func (r *Runner) replayPreTTSSceneTextSnapshot(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, scenes []contract.Scene, ready *sceneReadyCoordinator) error {
	if r == nil || ready == nil {
		return nil
	}
	bodyOrdinal := 0
	for i := range scenes {
		scene := applyOwnedImportantPhraseHints(req, scenes[i])
		noVoiceoverScene := []contract.Scene{scene}
		applySegmentNoVoiceoverScenes(req, noVoiceoverScene)
		scene = noVoiceoverScene[0]
		applyExplicitSegmentDuration(req, &scene)
		if !scene.ExecutionMode.IsFixedMedia() {
			if err := applyDurableStockBindingToScene(req, &scene, bodyOrdinal); err != nil {
				return err
			}
			bodyOrdinal++
		}
		// The snapshot keeps the first attempt's text-ready instant, which is
		// the honest start of this scene's translation/TTS critical path.
		if scene.TextReadyAt.IsZero() {
			scene.TextReadyAt = time.Now().UTC()
		}
		if err := r.emitSceneCommit(ctx, runID, req, exec, scene); err != nil {
			return err
		}
		ready.submit(scene)
	}
	return nil
}
