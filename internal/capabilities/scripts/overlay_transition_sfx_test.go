package scriptgeneration

import (
	"context"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// TestOverlayTransitionSFXCuesPinBothEdges pins the "choose it and hear it"
// contract: a cue selected on transition_in fires at the item start, a cue on
// transition_out ends with the item, and both travel through the same master
// audio projection as every other overlay cue.
func TestOverlayTransitionSFXCuesPinBothEdges(t *testing.T) {
	gain := -12.0
	duration := int64(400)
	style := &scriptpkg.OverlayStyleSpec{
		TransitionIn: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 12,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh-in", GainDB: &gain, DurationMS: &duration},
		},
		TransitionOut: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_out", DurationFrames: 8,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh-out", GainDB: &gain, DurationMS: &duration},
		},
	}
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-transition-sfx", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
			StartMs: 1000, EndMs: 3000,
		}},
	}
	request := GenerateRequest{OverlayStyle: style}
	intents, err := overlaySFXIntentsForPlan(request, plan, []string{"whoosh-in", "whoosh-out"})
	if err != nil {
		t.Fatalf("project transition SFX: %v", err)
	}
	if len(intents) != 2 {
		t.Fatalf("intents = %+v, want two (in and out)", intents)
	}
	// Chronological order: entrance at 1000ms, exit anchored to end at 2600ms.
	if intents[0].AssetID != "whoosh-in" || intents[0].AtMS != 1000 || intents[0].DurationMS != 400 || intents[0].GainDB != -12 {
		t.Fatalf("entrance cue = %+v, want whoosh-in at 1000ms/400ms/-12dB", intents[0])
	}
	if intents[1].AssetID != "whoosh-out" || intents[1].AtMS != 2600 || intents[1].DurationMS != 400 || intents[1].GainDB != -12 {
		t.Fatalf("exit cue = %+v, want whoosh-out at 2600ms/400ms/-12dB", intents[1])
	}
}

// TestOverlayTransitionSFXReachesMasterAudioPlan proves the cue is not merely
// projected: it lands on the SFX track of the sealed master plan the audio
// renderer receives, so a chosen transition effect is actually heard.
func TestOverlayTransitionSFXReachesMasterAudioPlan(t *testing.T) {
	duration := int64(400)
	style := &scriptpkg.OverlayStyleSpec{
		TransitionIn: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 12,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "chosen", DurationMS: &duration},
		},
	}
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-transition-audio", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
			StartMs: 1000, EndMs: 3000,
		}},
	}
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 5_000_000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: "scene_1", Index: 0, TimelineStartUS: 0, DurationUS: 5_000_000,
		}},
	}
	compiled, err := capabilityaudio.Compile(timeline, capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile fixture plan: %v", err)
	}
	source := newFakeAudioAssetSource(nil)
	canonical := capabilityaudio.CanonicalAssetID("chosen")
	source.assets[canonical] = capabilityaudio.ResolvedAudioAsset{AssetID: canonical, Path: "/p/chosen.m4a", DurationUS: 1_000_000}
	runner := &Runner{audioAssetSource: source, log: zap.NewNop()}

	extended, assets, err := runner.extendAudioPlanWithOverlaySFX(
		context.Background(), "run", GenerateRequest{OverlayStyle: style},
		&GenerateResult{OverlayPlan: plan}, timeline, compiled, nil)
	if err != nil {
		t.Fatalf("extend master plan: %v", err)
	}
	starts := []int64{}
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX {
			continue
		}
		for _, event := range track.Events {
			starts = append(starts, event.TimelineStartUS)
			if event.AssetID != "chosen" {
				t.Fatalf("sealed SFX asset = %q, want chosen", event.AssetID)
			}
		}
	}
	if len(starts) != 1 || starts[0] != 1_000_000 {
		t.Fatalf("sealed SFX starts = %v, want one cue at 1s", starts)
	}
	if len(assets) == 0 {
		t.Fatal("the merged asset table must carry the chosen cue")
	}
}

// TestOverlayTransitionSFXReplacesGroupCue keeps one entrance sound per item:
// the caller's explicit transition cue wins over the group/legacy lane instead
// of doubling it.
func TestOverlayTransitionSFXReplacesGroupCue(t *testing.T) {
	style := &scriptpkg.OverlayStyleSpec{
		TransitionIn: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 12,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "chosen"},
		},
	}
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-transition-sfx-dedup", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "phrase", SceneID: "s1", Kind: "important_phrase", TemplateID: "IMPORTANT_PHRASE",
			StartMs: 1000, EndMs: 3000,
		}},
	}
	request := GenerateRequest{
		OverlayStyle: style,
		AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
			"phrases": {Mode: "fixed", AssetID: "group-cue"},
		}},
	}
	intents, err := overlaySFXIntentsForPlan(request, plan, nil)
	if err != nil {
		t.Fatalf("project transition SFX: %v", err)
	}
	if len(intents) != 1 || intents[0].AssetID != "chosen" {
		t.Fatalf("intents = %+v, want only the caller's chosen cue", intents)
	}
}
