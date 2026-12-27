package finaljob

// clip_effects_receipt.go certifies per-cut effects at the final-job boundary
// (CF-07). It reasons on the sealed artifacts — canonical timeline, compiled
// audio plan, overlay plan and final audio — never on the payload alone.

import (
	"fmt"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// BuildAndValidateClipEffectsReceipt builds the per-cut receipt and fails the
// delivery when a mandatory effect was requested but is absent from the
// compiled artifacts. Both local and remote final jobs go through this gate.
func BuildAndValidateClipEffectsReceipt(req contract.GenerateRequest, result *contract.GenerateResult) error {
	if result == nil || req.ClipEffects == nil {
		return nil
	}
	if result.CanonicalTimeline == nil {
		return fmt.Errorf("clip-effects certification: canonical timeline is missing")
	}
	cfg := req.ClipEffects
	windows, err := scriptaudio.VisualClipStartsForTimeline(*result.CanonicalTimeline, *result, req.PrimaryVoiceoverLanguage())
	if err != nil {
		return fmt.Errorf("clip-effects certification: %w", err)
	}
	receipt := &contract.ClipEffectsReceipt{Seed: cfg.EffectiveSeed(), EligibleClips: len(windows)}
	sfxAt := make(map[int64]capabilityaudio.AudioEvent)
	sfxFadeAt := make(map[int64]int64)
	if result.AudioPlan != nil {
		for _, track := range result.AudioPlan.Tracks {
			if track.Role != capabilityaudio.TrackSFX {
				continue
			}
			for _, event := range track.Events {
				sfxAt[event.TimelineStartUS] = event
			}
		}
		for _, a := range result.AudioPlan.Automation {
			if a.TargetTrackID == "sfx" && a.TriggerTrackID == "" && a.ReleaseUS > 0 {
				sfxFadeAt[a.StartUS] = a.ReleaseUS
			}
		}
	}
	requestedFade := int64(0)
	if cfg.SFX != nil {
		requestedFade = cfg.SFX.EffectiveFadeOutMS()
	}
	fadesMissing := 0
	transitionEnabled := cfg.Transition != nil && cfg.Transition.Enabled
	overlayCompiled := result.OverlayPlan != nil && len(result.OverlayPlan.Items) > 0
	for _, window := range windows {
		if window.Freeze {
			continue // a freeze tail is never a cut
		}
		cut := contract.ClipCutReceipt{
			SceneID: window.SceneID, ClipAssetID: window.AssetID,
			PlacementIndex: window.PlacementIndex, StartUS: window.StartUS, EndUS: window.EndUS,
		}
		if cfg.SFX == nil || !cfg.SFX.Enabled {
			cut.SFXState = contract.ClipEffectDisabled
		} else if event, ok := sfxAt[scriptaudio.ClipStartUSRounded(window.StartUS)]; ok {
			cut.SFXState = contract.ClipEffectRendered
			cut.SFXAssetID = event.AssetID
			cut.SFXAtUS = event.TimelineStartUS
			cut.SFXDurationUS = event.DurationUS
			cut.SFXFadeOutUS = sfxFadeAt[event.TimelineStartUS]
			receipt.SFXMaterialized++
			receipt.SFXVerified++
			if requestedFade > 0 && cut.SFXFadeOutUS == 0 {
				fadesMissing++
				cut.Reason = "SFX fade requested but no release automation in the compiled audio plan"
			} else if cut.SFXFadeOutUS > 0 {
				receipt.SFXFadesVerified++
			}
		} else {
			cut.SFXState = contract.ClipEffectImpossible
			cut.Reason = "SFX requested but no SFX event at the cut in the compiled audio plan"
		}
		if cfg.SFX != nil && cfg.SFX.Enabled {
			receipt.SFXRequested++
		}
		if !transitionEnabled {
			cut.TransitionState = contract.ClipEffectDisabled
		} else if overlayCompiled {
			cut.TransitionState = contract.ClipEffectRendered
			cut.TransitionDurationUS = transitionDurationUS(cfg, window)
			receipt.TransitionsRendered++
			receipt.TransitionsVerified++
			receipt.TransitionsRequested++
		} else {
			cut.TransitionState = contract.ClipEffectImpossible
			cut.Reason = "transition requested but the overlay plan is empty"
			receipt.TransitionsRequested++
		}
		receipt.Cuts = append(receipt.Cuts, cut)
	}
	if result.FinalAudio != nil && result.FinalAudio.DurationUS > 0 {
		delta := result.FinalAudio.DurationUS - result.CanonicalTimeline.DurationUS
		if delta < 0 {
			delta = -delta
		}
		receipt.AVDriftUS = delta
	}
	result.ClipEffectsReceipt = receipt

	if receipt.SFXRequested > 0 && receipt.SFXMaterialized < receipt.SFXRequested {
		missing := 0
		for _, cut := range receipt.Cuts {
			if cut.SFXState == contract.ClipEffectImpossible {
				missing++
			}
		}
		return fmt.Errorf("clip-effects certification: %d of %d requested SFX cuts have no audio event", missing, receipt.SFXRequested)
	}
	if fadesMissing > 0 {
		return fmt.Errorf("clip-effects certification: %d of %d SFX cuts have no fade-out automation", fadesMissing, receipt.SFXRequested)
	}
	if receipt.TransitionsRequested > 0 && receipt.TransitionsRendered < receipt.TransitionsRequested {
		return fmt.Errorf("clip-effects certification: %d of %d requested transitions are absent from the overlay plan", receipt.TransitionsRequested-receipt.TransitionsRendered, receipt.TransitionsRequested)
	}
	if receipt.AVDriftUS > frameDurationUS {
		return fmt.Errorf("clip-effects certification: audio/video drift %dus exceeds one frame (%dus)", receipt.AVDriftUS, frameDurationUS)
	}
	return nil
}

const frameDurationUS = int64(1_000_000) / 24

func transitionDurationUS(cfg *scriptpkg.ClipEffectsConfig, window scriptaudio.ClipStartWindow) int64 {
	if cfg.Transition == nil {
		return 0
	}
	ms := cfg.Transition.EffectiveDurationMS(cfg.EffectiveSeed(), "transition", window.SceneID, window.PlacementIndex)
	if ms < 200 {
		ms = 200
	}
	if ms > 1000 {
		ms = 1000
	}
	return ms * 1000
}
