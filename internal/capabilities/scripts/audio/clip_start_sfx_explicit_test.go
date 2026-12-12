package audio

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func explicitClipSFXTimeline() capabilityaudio.CanonicalTimeline {
	return capabilityaudio.CanonicalTimeline{
		Version:    capabilityaudio.TimelineVersion,
		DurationUS: 6_000_000,
		Segments: []capabilityaudio.TimelineSegment{
			{
				ID: "intro", Index: 0, TimelineStartUS: 0, DurationUS: 2_000_000, FixedMedia: true,
				Video: capabilityaudio.VideoSegment{AssetID: "intro-a", TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000},
			},
			{
				ID: "body", Index: 1, TimelineStartUS: 2_000_000, DurationUS: 4_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{
					{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000},
					{AssetID: "clip-b", TimelineOffsetUS: 2_000_000, TimelineDurationUS: 2_000_000},
				},
			},
		},
	}
}

func TestClipStartSFXIntentsUseExplicitCueAtEachStart(t *testing.T) {
	gain := -4.0
	duration := scriptpkg.MaxEntranceSFXDurationMS
	cues := []scriptpkg.ClipStartSoundEffectIntent{
		{ClipID: "intro-a", AssetID: "impact", GainDB: &gain, DurationMS: &duration},
		{ClipID: "clip-a", AssetID: "riser"},
		{ClipID: "clip-b", AssetID: "whoosh1"},
	}
	intents, err := ClipStartSFXIntents(explicitClipSFXTimeline(), cues)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 3 {
		t.Fatalf("intents = %d, want intro, first body clip and second body clip", len(intents))
	}
	wantStarts := []int64{0, 2000, 4000}
	wantAssets := []string{"impact", "riser", "whoosh1"}
	for i, intent := range intents {
		if intent.AtMS != wantStarts[i] || intent.AssetID != wantAssets[i] {
			t.Errorf("intent %d = %+v, want %s at %dms", i, intent, wantAssets[i], wantStarts[i])
		}
		if i == 0 {
			if intent.GainDB != -4 || intent.DurationMS != scriptpkg.MaxEntranceSFXDurationMS {
				t.Errorf("explicit intro cue = %+v, want -4dB/%dms", intent, scriptpkg.MaxEntranceSFXDurationMS)
			}
			continue
		}
		if intent.GainDB != scriptpkg.DefaultClipStartSFXGainDB || intent.DurationMS != scriptpkg.DefaultClipStartSFXDurationMS {
			t.Errorf("intent %d default = %+v, want -6dB/250ms", i, intent)
		}
	}
}

func TestClipStartSFXIntentsFailClosed(t *testing.T) {
	if _, err := ClipStartSFXIntents(explicitClipSFXTimeline(), []scriptpkg.ClipStartSoundEffectIntent{{ClipID: "missing", AssetID: "whoosh1"}}); err == nil || !strings.Contains(err.Error(), "not present") {
		t.Fatalf("missing clip error = %v", err)
	}
	if _, err := ClipStartSFXIntents(explicitClipSFXTimeline(), []scriptpkg.ClipStartSoundEffectIntent{
		{ClipID: "clip-a", AssetID: "whoosh1"},
		{ClipID: "clip-a", AssetID: "whoosh2"},
	}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate cue error = %v", err)
	}
	if _, err := ClipStartSFXIntents(explicitClipSFXTimeline(), []scriptpkg.ClipStartSoundEffectIntent{{ClipID: "clip-a"}}); err == nil {
		t.Fatal("missing asset_id must fail")
	}
}

func TestRandomClipStartSFXExcludesExplicitClips(t *testing.T) {
	pool := []string{"pool-a", "pool-b", "pool-c"}
	intents := RandomClipStartSFXIntentsWithPoolExcluding(explicitClipSFXTimeline(), pool, []string{"intro-a", "clip-a"})
	if len(intents) != 1 {
		t.Fatalf("intents = %d, want only the unpinned clip-b", len(intents))
	}
	if intents[0].AtMS != 4000 {
		t.Fatalf("random cue = %+v, want clip-b at 4000ms", intents[0])
	}
}

func TestClipStartGroupSFXFixedOverridesRandomAndRespectsPins(t *testing.T) {
	duration, gain := int64(500), -12.0
	policies := map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "none"},
		"clips":   {Mode: "fixed", AssetID: "fixed-cue", DurationMS: &duration, GainDB: &gain},
	}
	intents := ClipStartGroupSFXIntents(explicitClipSFXTimeline(), policies, true, nil, nil, []string{"intro-a"})
	if len(intents) != 2 {
		t.Fatalf("intents=%+v, want fixed cue on two unpinned clips", intents)
	}
	for i, wantAt := range []int64{2000, 4000} {
		if intents[i].AssetID != "fixed-cue" || intents[i].AtMS != wantAt || intents[i].DurationMS != duration || intents[i].GainDB != gain {
			t.Errorf("intent[%d]=%+v", i, intents[i])
		}
	}
}

func TestClipStartGroupSFXNoneOverridesLegacyAndFamilyIsRestricted(t *testing.T) {
	timeline := explicitClipSFXTimeline()
	if got := ClipStartGroupSFXIntents(timeline, map[string]scriptpkg.GroupSFXPolicy{"default": {Mode: "none"}}, true, []string{"legacy"}, nil, nil); len(got) != 0 {
		t.Fatalf("none policy emitted cues: %+v", got)
	}
	policy := map[string]scriptpkg.GroupSFXPolicy{"clips": {Mode: "random", Family: "photo"}}
	got := ClipStartGroupSFXIntents(timeline, policy, false, []string{"transition-only"}, map[string][]string{"photo": {"photo-only"}}, nil)
	if len(got) != 3 {
		t.Fatalf("family cues=%+v, want one per real clip", got)
	}
	for _, cue := range got {
		if cue.AssetID != "photo-only" {
			t.Errorf("cue=%+v escaped photo family", cue)
		}
	}
	// A family the deployment has not indexed must not silence the lane: the
	// flat editorial pool is the fallback (and the built-in whoosh aliases when
	// even that is empty).
	got = ClipStartGroupSFXIntents(timeline, policy, false, []string{"transition-only"}, nil, nil)
	if len(got) != 3 {
		t.Fatalf("missing family pool silenced the lane: %+v", got)
	}
	for _, cue := range got {
		if cue.AssetID != "transition-only" {
			t.Errorf("fallback cue=%+v, want the flat pool asset", cue)
		}
	}
}
