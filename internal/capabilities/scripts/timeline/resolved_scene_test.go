package timeline

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestFitAudioIntentsToSceneDropsOutOfRangeClipAudio(t *testing.T) {
	intents := []audio.AudioIntent{
		{
			Mode: audio.AudioClip, ClipAssetID: "in-range",
			SourceDurationUS: 8_000_000, TimelineOffsetUS: 4_000_000,
			TimelineDurationUS: 8_000_000,
		},
		{
			Mode: audio.AudioClip, ClipAssetID: "at-boundary",
			SourceDurationUS: 3_000_000, TimelineOffsetUS: 10_000_000,
			TimelineDurationUS: 3_000_000,
		},
		{
			Mode: audio.AudioClip, ClipAssetID: "after-boundary",
			SourceDurationUS: 3_000_000, TimelineOffsetUS: 12_000_000,
			TimelineDurationUS: 3_000_000,
		},
	}

	got := fitAudioIntentsToScene(intents, 10_000_000)
	if len(got) != 1 {
		t.Fatalf("fitted intents = %+v, want only the in-range clip", got)
	}
	if got[0].ClipAssetID != "in-range" || got[0].TimelineDurationUS != 6_000_000 || got[0].SourceDurationUS != 6_000_000 {
		t.Fatalf("in-range intent = %+v, want duration clamped to remaining 6s", got[0])
	}
	if len(intents) != 3 || intents[0].TimelineDurationUS != 8_000_000 {
		t.Fatalf("input intents mutated: %+v", intents)
	}
}

// Ticket 11 criterion 3: a verbatim segment's estimated speech can outlast the
// clip it is bound to. The narration is the timeline, so the scene keeps the
// full speech window and the short clip freezes on its last frame; truncating
// the voiceover to the source would silently cut the script.
func TestSceneDurationResolverKeepsNarrationLongerThanShortClip(t *testing.T) {
	scene := contract.Scene{ID: "contesto-11", Clips: []*contract.ClipReference{{
		ID: "short_clip_1_2_v1", DurationUS: 4_000_000,
	}}}
	got, err := (SceneDurationResolver{}).Resolve(
		scene, audio.AudioModeCombinedTimeline, true, nil, 9_200_000,
	)
	if err != nil {
		t.Fatalf("resolve scene duration: %v", err)
	}
	if got != 9_200_000 {
		t.Fatalf("scene duration = %dus, want the full 9,200,000us narration", got)
	}
}

func TestResolvedVideoRejectsSourceWindowOutsidePhysicalClip(t *testing.T) {
	scene := contract.Scene{ID: "contesto-10", Clips: []*contract.ClipReference{{
		ID: "7BVZlFKYz3k_main_07_part01", DurationUS: 60_010_000,
		SourceInMS: 50_000, SourceOutMS: 70_000,
	}}}
	_, err := resolvedVideos(scene, nil, false)
	if err == nil {
		t.Fatal("out-of-bounds physical source window unexpectedly passed")
	}
	for _, value := range []string{"contesto-10", "7BVZlFKYz3k_main_07_part01", "[50000..70000]ms", "60010ms"} {
		if !strings.Contains(err.Error(), value) {
			t.Fatalf("error %q does not identify %q", err, value)
		}
	}
}

func TestAudioSourceWindowRejectsOriginCoordinatesAgainstCutAsset(t *testing.T) {
	scene := contract.Scene{ID: "contesto-10", Clips: []*contract.ClipReference{{
		ID: "7BVZlFKYz3k_main_07_part01", DurationUS: 60_010_000,
	}}}
	intents := []audio.AudioIntent{{Mode: audio.AudioClip, ClipAssetID: "7BVZlFKYz3k_main_07_part01", SourceInUS: 706_000_000, SourceDurationUS: 60_000_000}}
	err := validateAudioSourceWindows(scene, intents)
	if err == nil {
		t.Fatal("origin coordinates unexpectedly passed as a physical audio window")
	}
	for _, value := range []string{"contesto-10", "7BVZlFKYz3k_main_07_part01", "[706000..766000]ms", "60010ms"} {
		if !strings.Contains(err.Error(), value) {
			t.Fatalf("error %q does not identify %q", err, value)
		}
	}
}
