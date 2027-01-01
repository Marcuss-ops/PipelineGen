package scriptgeneration

// visual_coverage.go owns the post-TTS guard that a narration scene cannot
// request more video frames than its fixed clip binding contains (postmortem
// ticket 04). Preflight catches the deterministic word-budget case early; this
// guard uses the exact synthesized duration and runs before the scene's render
// is enqueued.

import (
	"context"
	"fmt"
	"math"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// visualCoverageToleranceMS is the single-frame final-frame hold the muxer is
// allowed to absorb (24 fps = 41.67 ms, rounded up to 42 ms). Two missing
// frames or more remain a hard error, matching FinalJobValidateVideoCoverage.
const visualCoverageToleranceMS int64 = 42

// ttsDurationMS converts a synthesized duration in seconds to the ceiling in
// milliseconds, so 62.001 s never rounds down into a passing 62.000 s window.
func ttsDurationMS(seconds float64) int64 {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0
	}
	return int64(math.Ceil(seconds * 1000))
}

// validateNarrationVisualCoverage rejects a scene whose exact TTS duration
// exceeds the fixed visual source window by more than one frame. Scenes whose
// visual is supplied by stock (or stock-marked clips / fixed media) are exempt.
func validateNarrationVisualCoverage(scene contract.Scene, audioDurationMS int64) error {
	if audioDurationMS <= 0 || scene.Stock != nil || scene.ExecutionMode.IsFixedMedia() {
		return nil
	}
	units := renderunits.RenderUnitsForScene(scene)
	if len(units) == 0 {
		return nil
	}
	var availableMS int64
	for _, unit := range units {
		sourceInMS, _, windowMS := renderunits.LocalizedRenderUnitWindow(unit)
		estimatedWindow := renderunits.LocalizedRenderUnitWindowIsEstimated(unit)
		var physicalDurationMS int64
		if unit.Clip != nil {
			physicalDurationMS = unit.Clip.DurationUS / 1000
			if physicalDurationMS <= 0 && unit.Clip.Duration > 0 {
				physicalDurationMS = int64(unit.Clip.Duration * 1000)
			}
		}
		if estimatedWindow && physicalDurationMS <= 0 {
			clipID := ""
			if unit.Clip != nil {
				clipID = unit.Clip.ID
			}
			return fmt.Errorf(
				"%w: scene %q clip %q has a narration-estimated window but no measured physical duration; certify the source before render",
				ErrVisualSourceDurationUnverified, scene.ID, clipID)
		}
		if physicalDurationMS > 0 {
			physicalWindowMS := physicalDurationMS - sourceInMS
			if physicalWindowMS < 0 {
				physicalWindowMS = 0
			}
			if estimatedWindow {
				// A narration-derived end is only an estimate, not an editorial
				// trim. Compare measured TTS to the complete certified source.
				windowMS = physicalWindowMS
			} else if windowMS <= 0 || physicalWindowMS < windowMS {
				windowMS = physicalWindowMS
			}
		}
		if windowMS > 0 {
			availableMS += windowMS
		}
	}
	if availableMS <= 0 || audioDurationMS <= availableMS+visualCoverageToleranceMS {
		return nil
	}
	clipID := ""
	if clip := renderunits.PrimaryVisualClip(scene); clip != nil {
		clipID = clip.ID
	}
	return &NarrationCoverageError{scene.ID, clipID, audioDurationMS, availableMS}
}

type NarrationCoverageError struct {
	SceneID, ClipID      string
	AudioMS, AvailableMS int64
}

func (e *NarrationCoverageError) StableFailureCode() string {
	return "TTS_DURATION_EXCEEDS_CLIP_SOURCE"
}
func (e *NarrationCoverageError) Error() string {
	return fmt.Sprintf(
		"TTS_DURATION_EXCEEDS_CLIP_SOURCE: scene %q clip %q narration is %dms but bound source window covers only %dms (single-frame tolerance %dms); bind a certified stock_pool/stock_binding, add more clips, or split the scene",
		e.SceneID, e.ClipID, e.AudioMS, e.AvailableMS, visualCoverageToleranceMS)
}

// resolveEstimatedNarrationWindow replaces a speech-derived placeholder
// window with the measured TTS window after the source coverage gate passes.
// It leaves authored cuts unchanged and never lets an estimated end exceed
// the probed physical source.
func resolveEstimatedNarrationWindow(scene *contract.Scene, audioDurationMS int64) bool {
	if scene == nil || audioDurationMS <= 0 {
		return false
	}
	units := renderunits.RenderUnitsForScene(*scene)
	if len(units) != 1 || !renderunits.LocalizedRenderUnitWindowIsEstimated(units[0]) || units[0].Clip == nil {
		return false
	}
	clip := units[0].Clip
	physicalMS := clip.DurationUS / 1000
	if physicalMS <= 0 && clip.Duration > 0 {
		physicalMS = int64(clip.Duration * 1000)
	}
	if physicalMS <= 0 {
		return false
	}
	sourceInMS := clip.SourceInMS
	if sourceInMS < 0 {
		sourceInMS = 0
	}
	physicalOutMS := sourceInMS + physicalMS
	measuredOutMS := sourceInMS + audioDurationMS
	if measuredOutMS > physicalOutMS {
		measuredOutMS = physicalOutMS
	}
	clip.SourceInMS = sourceInMS
	clip.SourceOutMS = measuredOutMS
	scene.DurationMS = audioDurationMS
	scene.DurationUS = audioDurationMS * 1000
	sourceDurationUS := (measuredOutMS - sourceInMS) * 1000
	for i := range scene.AudioIntents {
		intent := &scene.AudioIntents[i]
		if intent.Mode != capabilityaudio.AudioClip || intent.ClipAssetID != clip.ID {
			continue
		}
		intent.SourceInUS = sourceInMS * 1000
		intent.SourceDurationUS = sourceDurationUS
		intent.TimelineOffsetUS = 0
		intent.TimelineDurationUS = scene.DurationUS
	}
	if scene.Audio.Mode == capabilityaudio.AudioClip && scene.Audio.ClipAssetID == clip.ID {
		scene.Audio.SourceInUS = sourceInMS * 1000
		scene.Audio.SourceDurationUS = sourceDurationUS
		scene.Audio.TimelineOffsetUS = 0
		scene.Audio.TimelineDurationUS = scene.DurationUS
	}
	return true
}

// visual_source_preflight.go — the pre-TTS half of the JF-01 fix.
//
// The post-TTS coverage guard in visual_coverage.go is correct but late: by the
// time it fires, every scene has already paid for synthesized audio. This file
// resolves the physical source duration BEFORE TTS for narration-estimated
// windows, from the certified asset registry only. A clip ID, its file name,
// the narration estimate and the selected playback window are never used as
// substitutes for a measured asset duration.

func visualSourcePhysicalDurationUS(asset capabilityaudio.ResolvedAudioAsset) int64 {
	// A video clip's audio stream may end before its last frame. Visual
	// coverage must use the video/container extent when the resolver measured
	// it; the audio duration is the historical fallback for older adapters.
	if asset.VideoDurationUS > 0 {
		return asset.VideoDurationUS
	}
	return asset.DurationUS
}

// visualSourceDurationError keeps the stable failure code while preserving the
// concrete lookup reason. The old code discarded ResolveClipAudioAsset's error
// whenever the caller happened to see err == nil, which made four epilogues
// indistinguishable from a missing adapter.
type visualSourceDurationError struct {
	sceneID string
	clipID  string
	reason  string
	cause   error
}

func (e *visualSourceDurationError) Error() string {
	msg := fmt.Sprintf("%v: scene %q clip %q could not be certified before TTS",
		ErrVisualSourceDurationUnverified, e.sceneID, e.clipID)
	if e.reason != "" {
		msg += "; reason=" + e.reason
	}
	if e.cause != nil {
		msg += "; cause=" + e.cause.Error()
	}
	return msg
}

func (e *visualSourceDurationError) Unwrap() error { return ErrVisualSourceDurationUnverified }

// certifyVisualSourceDurationsBeforeTTS fills the certified total duration of
// every narration-estimated clip that still lacks one. It returns the stable
// VISUAL_SOURCE_DURATION_UNVERIFIED error when the registry cannot certify the
// source, so the voiceover phase stops before calling the TTS provider.
func (r *Runner) certifyVisualSourceDurationsBeforeTTS(ctx context.Context, result *contract.GenerateResult) error {
	if result == nil {
		return nil
	}
	var source contract.ClipAudioAssetSource
	if r != nil {
		source, _ = r.audioAssetSource.(contract.ClipAudioAssetSource)
	}
	for i := range result.Scenes {
		scene := &result.Scenes[i]
		if scene.Stock != nil || scene.ExecutionMode.IsFixedMedia() {
			continue
		}
		for _, unit := range renderunits.RenderUnitsForScene(*scene) {
			clip := unit.Clip
			if clip == nil || !renderunits.LocalizedRenderUnitWindowIsEstimated(unit) {
				continue
			}
			if clip.DurationUS > 0 || clip.Duration > 0 {
				continue
			}
			physicalUS := int64(0)
			reason := "no prefetched asset"
			var lookupErr error
			if result.AudioPrefetch != nil {
				if asset, ok := result.AudioPrefetch.ResolvedAudio[clip.ID]; ok {
					physicalUS = visualSourcePhysicalDurationUS(asset)
					if physicalUS <= 0 {
						reason = "prefetched asset has no measured video duration"
					}
				}
			}
			if physicalUS <= 0 {
				if source == nil {
					reason = "no audio-asset resolver adapter"
				} else {
					asset, err := source.ResolveClipAudioAsset(ctx, clip.ID)
					if err != nil {
						lookupErr = err
						reason = "asset lookup failed"
					} else if asset.AssetID == "" {
						reason = "source asset not found"
					} else {
						physicalUS = visualSourcePhysicalDurationUS(asset)
						if physicalUS <= 0 {
							reason = "resolver returned zero measured duration"
						}
					}
				}
			}
			if physicalUS <= 0 {
				return &visualSourceDurationError{sceneID: scene.ID, clipID: clip.ID, reason: reason, cause: lookupErr}
			}
			clip.DurationUS = physicalUS
			clip.Duration = float64(physicalUS) / 1e6
			clip.DurationSource = kernelasset.DurationProbe
			if clip.SourceOutMS > 0 && clip.SourceOutMS*1000 > physicalUS {
				// The narration estimate is not an editorial trim: an honest
				// estimated window may show at most the whole certified source.
				clip.SourceOutMS = physicalUS / 1000
			}
		}
	}
	return nil
}
