package finaljob

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func receiptFixture() (contract.GenerateRequest, *contract.GenerateResult) {
	req := contract.GenerateRequest{
		ClipEffects: &scriptpkg.ClipEffectsConfig{
			Seed: "receipt", SFX: &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"sfx-a"}},
			Transition: &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "random", MotionIDs: []string{"lightleak_a"}},
		},
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				Version: capabilityaudio.TimelineVersion, DurationUS: 2_000_000,
				Segments: []capabilityaudio.TimelineSegment{{ID: "intro", Index: 0, TimelineStartUS: 0, DurationUS: 2_000_000}},
			},
			AudioPlan: &capabilityaudio.CompiledAudioPlan{
				DurationUS: 2_000_000,
				Tracks: []capabilityaudio.AudioTrack{{
					TrackID: "sfx", Role: capabilityaudio.TrackSFX,
					Events: []capabilityaudio.AudioEvent{{EventID: "sfx-0", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 0, DurationUS: 250_000}},
				}},
			},
			FinalAudio: &contract.FinalAudioReference{DurationUS: 2_000_000},
		},
		ResolvedScenes: []contract.ResolvedScene{{
			ID: "intro", Index: 0, DurationUS: 2_000_000,
			VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000}},
		}},
		OverlayPlan: &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{ID: "leak", SceneID: "intro", StartMs: 0, EndMs: 400}}},
	}
	return req, result
}

func TestCF07ReceiptCertifiesRenderedEffects(t *testing.T) {
	req, result := receiptFixture()
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatalf("certification rejected a fully materialized run: %v", err)
	}
	r := result.ClipEffectsReceipt
	if r == nil || r.SFXRequested != 1 || r.SFXMaterialized != 1 || r.TransitionsRequested != 1 || r.TransitionsRendered != 1 {
		t.Fatalf("receipt = %+v", r)
	}
	if r.Cuts[0].SFXState != capabilityStateRendered() {
		t.Fatalf("cut state = %s", r.Cuts[0].SFXState)
	}
}

func TestCF07ReceiptDetectsMuteBusAndEmptyOverlay(t *testing.T) {
	req, result := receiptFixture()
	result.AudioPlan.Tracks = nil // mute SFX bus
	err := BuildAndValidateClipEffectsReceipt(req, result)
	if err == nil || !strings.Contains(err.Error(), "SFX") {
		t.Fatalf("mute bus accepted: %v", err)
	}
	req, result = receiptFixture()
	result.OverlayPlan.Items = nil // transparent / empty overlay plan
	err = BuildAndValidateClipEffectsReceipt(req, result)
	if err == nil || !strings.Contains(err.Error(), "transition") {
		t.Fatalf("empty overlay accepted: %v", err)
	}
	// A/V drift above one frame must block delivery.
	req, result = receiptFixture()
	result.FinalAudio.DurationUS += 2_000_000
	if err := BuildAndValidateClipEffectsReceipt(req, result); err == nil || !strings.Contains(err.Error(), "drift") {
		t.Fatalf("2s A/V drift accepted: %v", err)
	}
}

func capabilityStateRendered() contract.ClipEffectState { return contract.ClipEffectRendered }
