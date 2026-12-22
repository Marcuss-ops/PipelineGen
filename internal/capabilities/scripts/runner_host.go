package scriptgeneration

import (
	"context"
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptrunner "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runner"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// Host implementation: the root owns the phase ports and their implementations;
// scripts/runner owns the sequence, run-scoped state and failure semantics.

func (r *Runner) Logger() *zap.Logger {
	if r == nil || r.log == nil {
		return zap.NewNop()
	}
	return r.log
}

func (r *Runner) MeasurePhase(ctx context.Context, stage kernobs.StageName, fn func(context.Context) bool) bool {
	return r.measurePhase(ctx, stage, fn)
}

func (r *Runner) Checkpoint(ctx context.Context, runID string, result *contract.GenerateResult) error {
	return r.checkpoint(ctx, runID, result)
}

func (r *Runner) FailRunWithRetry(ctx context.Context, runID string, stage Stage, err error) {
	r.failRunWithRetry(ctx, runID, stage, err)
}

func (r *Runner) GetRun(ctx context.Context, runID string) (*GenerationRun, error) {
	return r.repo.Get(ctx, runID)
}

func (r *Runner) RepairOverlayCheckpointOnResume(ctx context.Context, runID string, resumeStage Stage, result *GenerateResult) (Stage, bool) {
	return r.repairOverlayCheckpointOnResume(ctx, runID, resumeStage, result)
}

func (r *Runner) UpdateStage(ctx context.Context, runID string, status RunStatus, stage Stage) error {
	return r.updateStage(ctx, runID, status, stage)
}

func (r *Runner) MediaPreflight() scriptrunner.MediaPreflight {
	return r.mediaPreflight
}

func (r *Runner) ValidateEnabledVidRushProviders(ctx context.Context, req contract.GenerateRequest) error {
	if availability, ok := r.mediaPreflight.(scriptrunner.VidRushProviderAvailabilityPreflight); ok {
		return availability.RunVidRushProviderAvailability(ctx, req).AsError()
	}
	return RunVidRushProviderAvailabilityPreflight(ctx, req.MediaPlan, nil).AsError()
}

func (r *Runner) BeginVidRush(ctx context.Context, runID string, req contract.GenerateRequest) (any, error) {
	coordinator, err := r.beginVidRush(ctx, runID, req)
	if coordinator == nil {
		return nil, err
	}
	return coordinator, err
}

func (r *Runner) EndVidRush(runID string) { r.endVidRush(runID) }

func (r *Runner) RunNormalizePhase(ctx context.Context, runID string, exec ExecutionContext, resumeIdx int) bool {
	return r.runNormalizePhase(ctx, runID, exec, resumeIdx)
}

func (r *Runner) RunSceneTextPhase(ctx context.Context, runID string, req contract.GenerateRequest, routing scriptpkg.ArtifactRoutingContext, exec ExecutionContext, run *GenerationRun, resumeIdx int) (*contract.GenerateResult, bool) {
	return r.runSceneTextPhase(ctx, runID, req, routing, exec, run, resumeIdx)
}

func (r *Runner) RunTranslationPhase(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult) bool {
	return r.runTranslationPhase(ctx, runID, req, exec, resumeIdx, result)
}

func (r *Runner) RunVoiceoverPhase(ctx context.Context, runID string, req contract.GenerateRequest, routing scriptpkg.ArtifactRoutingContext, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult) bool {
	return r.runVoiceoverPhase(ctx, runID, req, routing, exec, resumeIdx, result)
}

func (r *Runner) AudioCompilePhase(ctx context.Context, runID string, req contract.GenerateRequest, routing scriptpkg.ArtifactRoutingContext, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult) bool {
	join := r.takeLocalizedRenderJoin(runID)
	if join == nil || !r.audioRenderOverlap {
		return r.audioCompilePhase(ctx, runID, req, routing, exec, resumeIdx, result)
	}
	compiledResult, err := r.detachResultUnderRenderLock(result)
	if err != nil {
		join.cancel()
		_ = r.finishLocalizedRenderJoin(ctx, join, true)
		r.failRunWithRetry(ctx, runID, StageCompilingAudio, fmt.Errorf("audio/render DAG snapshot: %w", err))
		return false
	}
	compiled := r.audioCompilePhase(ctx, runID, req, routing, exec, resumeIdx, compiledResult)
	if !compiled {
		join.cancel()
	} else if err := join.binding.validateAudioSnapshot(compiledResult); err != nil {
		// The audio branch compiled a different plan revision: tearing down both
		// branches is the only safe outcome (ticket #146, no wrong-revision join).
		compiled = false
		join.cancel()
		r.failRunWithRetry(ctx, runID, StageCompilingAudio, err)
	}
	joined := r.finishLocalizedRenderJoin(ctx, join, !compiled)
	mergeCompiledAudioResult(result, compiledResult)
	if snapshot, snapshotErr := r.detachResultUnderRenderLock(result); snapshotErr == nil && snapshot != nil {
		_ = r.checkpoint(ctx, runID, snapshot)
	} else if snapshotErr != nil {
		r.log.Warn("audio/render DAG checkpoint snapshot failed", zap.String("run_id", runID), zap.Error(snapshotErr))
	}
	return compiled && joined
}

func (r *Runner) CancelPendingLocalizedRenders(ctx context.Context, runID string) {
	join := r.takeLocalizedRenderJoin(runID)
	if join == nil {
		return
	}
	join.cancel()
	_ = r.finishLocalizedRenderJoin(context.WithoutCancel(ctx), join, true)
}

// mergeCompiledAudioResult adopts the isolated audio/DAG phase writes while
// retaining the concurrent localized-render projection owned by the live run.
func mergeCompiledAudioResult(dst, compiled *contract.GenerateResult) {
	if dst == nil || compiled == nil {
		return
	}
	r := *dst
	aligner := dst.Aligner
	first, last := dst.RenderFirstStartedAt, dst.RenderLastFinishedAt
	*dst = *compiled
	dst.Scenes = r.Scenes
	dst.LocalizedRenders = r.LocalizedRenders
	dst.LocalizedRenderStaged = r.LocalizedRenderStaged
	dst.LocalizedRenderFailures = r.LocalizedRenderFailures
	dst.RenderMetrics = r.RenderMetrics
	dst.ExpectedRenderCount = r.ExpectedRenderCount
	dst.LocalizedRenderAudioOverlapMS = r.LocalizedRenderAudioOverlapMS
	dst.StageProgress = r.StageProgress
	dst.Aligner = aligner
	dst.RenderFirstStartedAt = first
	dst.RenderLastFinishedAt = last
}

func (r *Runner) SubmitFinalJob(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult) bool {
	return r.submitFinalJob(ctx, runID, req, result)
}

func (r *Runner) PersistScript(ctx context.Context, runID string, req contract.GenerateRequest, exec ExecutionContext, resumeIdx int, result *contract.GenerateResult) bool {
	return r.persistScript(ctx, runID, req, exec, resumeIdx, result)
}

func (r *Runner) CompleteRun(ctx context.Context, runID string, result *contract.GenerateResult) error {
	return r.completeRun(ctx, runID, result)
}

func (r *Runner) AudioAssetSource() contract.AudioAssetSource { return r.audioAssetSource }

func (r *Runner) SoundEffectPool(ctx context.Context, runID string) []string {
	return r.soundEffectPool(ctx, runID)
}

func (r *Runner) SnapshotSceneText(scenes []contract.Scene, language contract.Language, req contract.GenerateRequest) []scriptrunner.SceneTextSnapshot {
	return snapshotSceneText(scenes, language, req)
}

func (r *Runner) LocalizedNLPSnapshot(result *contract.GenerateResult) *contract.GenerateResult {
	return localizedNLPSnapshot(result)
}

func (r *Runner) SourceTraceFromResult(result *contract.GenerateResult) scriptpkg.SourceTrace {
	return sourceTraceFromResult(result)
}

func (r *Runner) RunVidRushJoinAndPrepare(ctx context.Context, runID string, req contract.GenerateRequest, snapshot []scriptrunner.SceneTextSnapshot) (scriptrunner.PrepareResult, error) {
	prepared, err := r.runVidRushJoinAndPrepare(ctx, runID, req, snapshot)
	if err != nil {
		return scriptrunner.PrepareResult{}, err
	}
	return scriptrunner.PrepareResult{
		Segments:       prepared.segments,
		Annotations:    prepared.annotations,
		DisabledScenes: prepared.disabledScenes,
		Intents:        prepared.intents,
	}, nil
}

func (r *Runner) ComputeLocalizedAnnotations(ctx context.Context, req contract.GenerateRequest, result *contract.GenerateResult, sourceAnnotations map[int]*scriptpkg.SceneAnnotations) (map[int]map[contract.Language]*scriptpkg.SceneAnnotations, error) {
	return r.computeLocalizedAnnotations(ctx, req, result, sourceAnnotations)
}

func (r *Runner) ApplyVidRushPrepareProjections(result *contract.GenerateResult, prepared scriptrunner.PrepareResult) {
	applyVidRushPrepareProjections(result, vidRushPrepareResult{
		segments:       prepared.Segments,
		annotations:    prepared.Annotations,
		disabledScenes: prepared.DisabledScenes,
		intents:        prepared.Intents,
	})
}

func (r *Runner) ApplyLocalizedAnnotations(result *contract.GenerateResult, localized map[int]map[contract.Language]*scriptpkg.SceneAnnotations) {
	applyLocalizedAnnotations(result, localized)
}

func (r *Runner) VoiceoverPublishDrainer() interface{ Wait() } { return r.voiceoverPublishDrainer }

// WithResultLock is the execution-facing half of the shared result mutex.
// The localized renderer holds the same lock while appending certified
// units, so phase projections and checkpoint snapshots cannot interleave
// with a render write (ORCH-07 / JF-02 race).
func (r *Runner) WithResultLock(fn func()) {
	if r == nil || fn == nil {
		return
	}
	r.localizedRenderMu.Lock()
	defer r.localizedRenderMu.Unlock()
	fn()
}

// detachResultUnderRenderLock serialises the full-result marshal against the
// render recorder. The audio/render overlap path takes this snapshot while
// sibling render callbacks can still be appending to result.LocalizedRenders.
func (r *Runner) detachResultUnderRenderLock(result *contract.GenerateResult) (*contract.GenerateResult, error) {
	var (
		snapshot *contract.GenerateResult
		err      error
	)
	r.WithResultLock(func() {
		snapshot, err = detachCheckpointResult(result)
	})
	return snapshot, err
}
