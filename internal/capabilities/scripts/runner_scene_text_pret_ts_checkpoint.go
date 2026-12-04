package scriptgeneration

import (
	"context"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// Pre-TTS scene-text checkpoint (Ticket 04, 2026-12-03).
//
// scene_ready_wait joins translation + TTS for the scenes emitted by the LLM.
// When ONE scene fails there, the whole GENERATING_SCENE_TEXT stage fails, and
// the next attempt used to call Gemma again from scratch: every text_hash
// changed, so the voiceover cache of the 30+ scenes that had already been
// synthesized was invalidated with it. The stage now persists the texts the
// generator emitted BEFORE the barrier, so a retry of the same run reuses them
// verbatim and only the failed scene is re-synthesized.
//
// This is deliberately a snapshot of GENERATED TEXT, not of downstream work:
// translation/TTS products have their own content-addressed caches, and the
// post-processing (fixed sections, clip bindings, word gates) is deterministic
// and re-applied by assembleSceneTextResult on every attempt.

// preTTSSceneTextSnapshot returns the texts a previous attempt of this run had
// already generated, when reusing them is safe:
//   - only the streaming path has a barrier whose failure loses the texts;
//   - only a RETRY (AttemptCount > 0) can own a snapshot from an earlier attempt;
//   - a force_refresh request explicitly asks for new text;
//   - every scene must carry usable text (a half-written snapshot is ignored
//     rather than replayed).
func (r *Runner) preTTSSceneTextSnapshot(run *GenerationRun, req contract.GenerateRequest, streaming bool) ([]contract.Scene, bool) {
	if !streaming || r == nil || run == nil || run.Result == nil || run.AttemptCount <= 0 {
		return nil, false
	}
	if req.ScriptParams.ForceRefresh || len(run.Result.Scenes) == 0 {
		return nil, false
	}
	for i := range run.Result.Scenes {
		if !sceneHasReusableText(run.Result.Scenes[i]) {
			return nil, false
		}
	}
	return run.Result.Scenes, true
}

// sceneHasReusableText reports whether a snapshot scene carries the narration
// the barrier consumes. Fixed-media and native-clip scenes legitimately own no
// generated text; a narrated scene with no text is an incomplete snapshot.
func sceneHasReusableText(scene contract.Scene) bool {
	if scene.NativeClip || scene.ExecutionMode.IsFixedMedia() {
		return true
	}
	for _, text := range scene.Text {
		if strings.TrimSpace(text) != "" {
			return true
		}
	}
	return false
}

// persistPreTTSSceneText writes the generated texts to the durable run before
// scene_ready_wait starts. Failures are logged by the caller and never fail the
// stage: the checkpoint is a recovery optimization, not a correctness gate.
func (r *Runner) persistPreTTSSceneText(ctx context.Context, runID string, run *GenerationRun, scenes []contract.Scene) error {
	if r == nil || r.repo == nil || len(scenes) == 0 {
		return nil
	}
	snapshot := &contract.GenerateResult{}
	if run != nil && run.Result != nil {
		// Preserve everything an earlier attempt already established
		// (translations, source trace); only the scene texts are refreshed.
		*snapshot = *run.Result
	}
	snapshot.Scenes = scenes
	return r.repo.SavePartialResult(ctx, runID, snapshot)
}
