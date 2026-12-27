package scriptgeneration

import (
	"context"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	audiocontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/audio"
	portexec "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports/exec"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Compatibility facade: execution ports moved to scripts/ports/exec.
type (
	OverlayPrepareEnqueuer          = portexec.OverlayPrepareEnqueuer
	OverlayRenderEnqueuer           = portexec.OverlayRenderEnqueuer
	LocalizedRenderInput            = portexec.LocalizedRenderInput
	LocalizedOverlayLineage         = portexec.LocalizedOverlayLineage
	LocalizedRenderEnqueuer         = portexec.LocalizedRenderEnqueuer
	LocalizedRenderPreflighter      = portexec.LocalizedRenderPreflighter
	FrameCertificateReader          = portexec.FrameCertificateReader
	LocalizedRenderRecoveryEnqueuer = portexec.LocalizedRenderRecoveryEnqueuer
	CombinedAudioRenderer           = portexec.CombinedAudioRenderer
	MediaPreflight                  = portexec.MediaPreflight
	FinalAudioPublishResult         = portexec.FinalAudioPublishResult
	FinalAudioPublisher             = portexec.FinalAudioPublisher
	ExecutionContext                = portexec.ExecutionContext
	ExecutionStep                   = portexec.ExecutionStep
	ArtifactOperation               = portexec.ArtifactOperation
	ExecutionRecorder               = portexec.ExecutionRecorder
)

var NewExecutionContext = portexec.NewExecutionContext

const (
	OperationTranslation = portexec.OperationTranslation
	OperationTTS         = portexec.OperationTTS
	OperationSubtitles   = portexec.OperationSubtitles
	OperationRender      = portexec.OperationRender
	OperationValidation  = portexec.OperationValidation
	OperationDriveUpload = portexec.OperationDriveUpload
)

type AudioAssetResolver = scriptaudio.AssetResolver

var NewAudioAssetResolver = scriptaudio.NewAssetResolver

// Compatibility facade for the pure audio resolvers in scripts/audio.
type (
	AudioAutomationCompiler = scriptaudio.AudioAutomationCompiler
	AudioIntentResolver     = scriptaudio.AudioIntentResolver
	BackgroundMusicResolver = scriptaudio.BackgroundMusicResolver
)

const (
	DefaultBGMDuckGainDB    = scriptaudio.DefaultBGMDuckGainDB
	DefaultBGMDuckAttackUS  = scriptaudio.DefaultBGMDuckAttackUS
	DefaultBGMDuckReleaseUS = scriptaudio.DefaultBGMDuckReleaseUS
	CanonicalBGMDuckFloorDB = scriptaudio.CanonicalBGMDuckFloorDB
)

var (
	NewAudioAutomationCompiler = scriptaudio.NewAudioAutomationCompiler
	NewAudioIntentResolver     = scriptaudio.NewAudioIntentResolver
	NewBackgroundMusicResolver = scriptaudio.NewBackgroundMusicResolver
)

// AudioIntentCompileResult and CompileAudioWithIntents remain on the scripts
// facade; the pure plan construction is owned by scripts/audio.
type AudioIntentCompileResult = scriptaudio.IntentCompileResult

func CompileAudioWithIntents(
	ctx context.Context,
	timeline audio.CanonicalTimeline,
	profile audio.CanonicalAudioProfile,
	policy audio.AudioMixPolicy,
	bgmIntents []scriptpkg.BackgroundMusicIntent,
	sfxIntents []scriptpkg.SoundEffectIntent,
	source contract.AudioAssetSource,
) (AudioIntentCompileResult, error) {
	return scriptaudio.CompileWithIntents(ctx, timeline, profile, policy, bgmIntents, sfxIntents, source)
}

// noopExecutionRecorder keeps local/unit runtimes safe when durable lineage
// is intentionally not wired. Production composition injects the Job Registry
// adapter; this is not a fake success path for registry writes.
type noopExecutionRecorder struct{}

func (noopExecutionRecorder) StartStep(context.Context, ExecutionContext, ExecutionStep) error {
	return nil
}
func (noopExecutionRecorder) CompleteStep(context.Context, ExecutionContext, ExecutionStep) error {
	return nil
}
func (noopExecutionRecorder) FailStep(context.Context, ExecutionContext, ExecutionStep, error) error {
	return nil
}
func (noopExecutionRecorder) AttachInputAsset(context.Context, ExecutionContext, string, string, int) error {
	return nil
}
func (noopExecutionRecorder) AttachOutputAsset(context.Context, ExecutionContext, string, string, int) error {
	return nil
}
func (noopExecutionRecorder) RecordMetric(context.Context, ExecutionContext, string, string, float64, string) error {
	return nil
}
func (noopExecutionRecorder) RecordOperation(context.Context, ExecutionContext, ArtifactOperation) error {
	return nil
}

// CompileCanonicalAudioPlanAudioOnlyWithIntentsPool is the same compile with
// an explicit clip-start SFX selection pool (the indexed SFX library). An
// empty pool keeps the built-in whoosh vocabulary.
func CompileCanonicalAudioPlanAudioOnlyWithIntentsPool(
	ctx context.Context,
	result contract.GenerateResult,
	language contract.Language,
	profile audio.CanonicalAudioProfile,
	source contract.AudioAssetSource,
	policy audio.AudioMixPolicy,
	bgm []scriptpkg.BackgroundMusicIntent,
	sfx []scriptpkg.SoundEffectIntent,
	clipStartSFX []scriptpkg.ClipStartSoundEffectIntent,
	randomSFXOnClipStart bool,
	overlayGroupSFX map[string]scriptpkg.GroupSFXPolicy,
	sfxPool []string,
	familyPools map[string][]string,
) (audio.CanonicalTimeline, audio.CompiledAudioPlan, audio.ResolvedAudioAssets, audiocontract.CompileTimings, error) {
	// The same selector used by the no-intents audio-only path removes
	// ordinary clip intents before timeline resolution and asset lookup, while
	// retaining protected and stock original tracks under VOICEOVER_ONLY.
	timeline, primaryAssets, timings, err := buildCanonicalTimelineAndPrimaryAssetsWithMixPolicy(result, language, false, policy)
	if err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	// CF-01: recover the real visual clip starts from the resolved scenes.
	// The audio-only timeline strips video windows so the narration governs
	// scene duration, but the effect selectors must still see every real cut.
	clipWindows, err := scriptaudio.VisualClipStartsForTimeline(timeline, result, language)
	if err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	var clipStartIntents []scriptpkg.SoundEffectIntent
	if len(clipStartSFX) > 0 {
		explicit, err := scriptaudio.ClipStartSFXIntentsForWindows(clipWindows, clipStartSFX)
		if err != nil {
			return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
		}
		clipStartIntents = append(clipStartIntents, explicit...)
		sfx = append(append([]scriptpkg.SoundEffectIntent(nil), sfx...), explicit...)
	}
	excluded := make([]string, 0, len(clipStartSFX))
	for _, cue := range clipStartSFX {
		excluded = append(excluded, cue.ClipID)
	}
	groupIntents := scriptaudio.ClipStartGroupSFXIntentsForWindows(clipWindows, overlayGroupSFX, randomSFXOnClipStart, sfxPool, familyPools, excluded)
	clipStartIntents = append(clipStartIntents, groupIntents...)
	sfx = append(append([]scriptpkg.SoundEffectIntent(nil), sfx...), groupIntents...)
	if err := scriptaudio.VerifyClipStartSFXCoverage(clipWindows, clipStartSFX, overlayGroupSFX, randomSFXOnClipStart, clipStartIntents); err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	planStarted := time.Now()
	compiled, err := CompileAudioWithIntents(ctx, timeline, profile, policy, bgm, sfx, source)
	timings.AudioPlanCompileMS = time.Since(planStarted).Milliseconds()
	timings.AudioAssetResolveMS = compiled.AudioAssetResolveMS
	if err != nil {
		return audio.CanonicalTimeline{}, audio.CompiledAudioPlan{}, nil, timings, err
	}
	return timeline, compiled.Plan, scriptaudio.MergeResolvedAssets(primaryAssets, compiled.Assets), timings, nil
}
