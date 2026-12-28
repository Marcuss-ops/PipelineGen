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
					Events: []capabilityaudio.AudioEvent{
						{EventID: "sfx-0", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 0, DurationUS: 250_000},
						{EventID: "sfx-1", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 1_042_000, DurationUS: 250_000},
					},
				}},
				Automation: []capabilityaudio.AudioAutomation{
					{TargetTrackID: "sfx", StartUS: 0, EndUS: 250_000, ReleaseUS: 40_000},
					{TargetTrackID: "sfx", StartUS: 1_042_000, EndUS: 1_292_000, ReleaseUS: 40_000},
				},
			},
			FinalAudio: &contract.FinalAudioReference{DurationUS: 2_000_000},
		},
		ResolvedScenes: []contract.ResolvedScene{{
			ID: "intro", Index: 0, DurationUS: 2_000_000,
			VideoSegments: []capabilityaudio.VideoSegment{
				{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 1_000_000},
				{AssetID: "clip-b", TimelineOffsetUS: 1_041_667, TimelineDurationUS: 958_333},
			},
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
	if r == nil || r.SFXRequested != 2 || r.SFXMaterialized != 2 || r.SFXFadesVerified != 2 || r.TransitionsRequested != 2 || r.TransitionsRendered != 2 {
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

func TestCF07ReceiptDetectsMissingSFXFade(t *testing.T) {
	req, result := receiptFixture()
	result.AudioPlan.Automation = nil
	err := BuildAndValidateClipEffectsReceipt(req, result)
	if err == nil || !strings.Contains(err.Error(), "fade-out automation") {
		t.Fatalf("missing fade accepted: %v", err)
	}
	if result.ClipEffectsReceipt == nil || result.ClipEffectsReceipt.SFXFadesVerified != 0 {
		t.Fatalf("fade count wrong: %+v", result.ClipEffectsReceipt)
	}
}

// RJ-09: simultaneous cuts, a repeated clip and a fractional start each consume
// exactly one compiled event; removing one event fails 3/4.
func TestRJ09ReceiptMatchesEachOccurrenceOneToOne(t *testing.T) {
	req := contract.GenerateRequest{ClipEffects: &scriptpkg.ClipEffectsConfig{
		Seed: "rj09", SFX: &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"sfx-a"}},
	}}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{Version: capabilityaudio.TimelineVersion, DurationUS: 3_000_000,
				Segments: []capabilityaudio.TimelineSegment{{ID: "s", Index: 0, TimelineStartUS: 0, DurationUS: 3_000_000}}},
			AudioPlan: &capabilityaudio.CompiledAudioPlan{
				DurationUS: 3_000_000,
				Tracks: []capabilityaudio.AudioTrack{{TrackID: "sfx", Role: capabilityaudio.TrackSFX, Events: []capabilityaudio.AudioEvent{
					{EventID: "e0", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 0, DurationUS: 200_000},
					{EventID: "e1", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 0, DurationUS: 200_000},
					{EventID: "e2", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 1_000_000, DurationUS: 200_000},
					{EventID: "e3", Type: capabilityaudio.EventSFX, AssetID: "sfx-a", TimelineStartUS: 2_417_000, DurationUS: 200_000},
				}}},
				Automation: []capabilityaudio.AudioAutomation{
					{TargetTrackID: "sfx", StartUS: 0, EndUS: 200_000, ReleaseUS: 40_000},
					{TargetTrackID: "sfx", StartUS: 0, EndUS: 200_000, ReleaseUS: 40_000},
					{TargetTrackID: "sfx", StartUS: 1_000_000, EndUS: 1_200_000, ReleaseUS: 40_000},
					{TargetTrackID: "sfx", StartUS: 2_417_000, EndUS: 2_617_000, ReleaseUS: 40_000},
				},
			},
			FinalAudio: &contract.FinalAudioReference{DurationUS: 3_000_000},
		},
		ResolvedScenes: []contract.ResolvedScene{{ID: "s", Index: 0, DurationUS: 3_000_000, VideoSegments: []capabilityaudio.VideoSegment{
			{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 500_000},
			{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 500_000},
			{AssetID: "clip-a", TimelineOffsetUS: 1_000_000, TimelineDurationUS: 500_000},
			{AssetID: "clip-a", TimelineOffsetUS: 2_416_667, TimelineDurationUS: 500_000},
		}}},
		OverlayPlan: &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{ID: "x"}}},
	}
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		t.Fatalf("4/4 occurrences rejected: %v", err)
	}
	if result.ClipEffectsReceipt.SFXMaterialized != 4 {
		t.Fatalf("materialized = %d, want 4", result.ClipEffectsReceipt.SFXMaterialized)
	}
	keys := map[string]bool{}
	for _, cut := range result.ClipEffectsReceipt.Cuts {
		if cut.OccurrenceKey == "" || keys[cut.OccurrenceKey] {
			t.Fatalf("occurrence keys not stable/unique: %+v", result.ClipEffectsReceipt.Cuts)
		}
		keys[cut.OccurrenceKey] = true
	}
	// Remove one event: 3/4 must fail.
	result.AudioOutput.AudioPlan.Tracks[0].Events = result.AudioOutput.AudioPlan.Tracks[0].Events[:3]
	if err := BuildAndValidateClipEffectsReceipt(req, result); err == nil {
		t.Fatal("missing fourth event was accepted")
	}
	if result.ClipEffectsReceipt.SFXMaterialized != 3 {
		t.Fatalf("materialized after removal = %d, want 3", result.ClipEffectsReceipt.SFXMaterialized)
	}
}
