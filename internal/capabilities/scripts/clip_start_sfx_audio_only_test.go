package scriptgeneration

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// cf01Fixture builds an audio-only final-job result with an intro of four
// clips, a narration scene whose footage lives in the post-segment coda, a
// clip starting at 41667us, a reused asset, and a freeze tail.
func cf01Fixture() contract.GenerateResult {
	vo := func(id string, sec float64) contract.AudioReference {
		return contract.AudioReference{ID: id, FilePath: "/audio/" + id + ".m4a", Duration: sec}
	}
	scene := func(id string, idx int, durUS int64, clips []*contract.ClipReference, videos []audio.VideoSegment) (contract.Scene, contract.ResolvedScene) {
		s := contract.Scene{
			ID: id, Index: idx, DurationUS: durUS,
			Clips: clips,
			Voiceover: map[contract.Language]contract.AudioReference{
				"it": vo("vo-"+id, float64(durUS)/1e6),
			},
			AudioIntents: []audio.AudioIntent{{Mode: audio.AudioVoiceover}},
		}
		rs := contract.ResolvedScene{
			ID: id, Index: idx, DurationUS: durUS,
			VideoSegments: videos,
			AudioIntents:  s.AudioIntents,
		}
		if len(videos) > 0 {
			rs.Video = videos[0]
		}
		return s, rs
	}
	introClips := []*contract.ClipReference{
		{ID: "clip-a", Path: "/media/clip-a.mp4"},
		{ID: "clip-b", Path: "/media/clip-b.mp4"},
		{ID: "clip-c", Path: "/media/clip-c.mp4"},
		{ID: "clip-d", Path: "/media/clip-d.mp4"},
	}
	introVideos := []audio.VideoSegment{
		{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 500_000},
		{AssetID: "clip-b", TimelineOffsetUS: 500_000, TimelineDurationUS: 500_000},
		{AssetID: "clip-c", TimelineOffsetUS: 1_000_000, TimelineDurationUS: 500_000},
		{AssetID: "clip-d", TimelineOffsetUS: 1_500_000, TimelineDurationUS: 500_000},
	}
	sIntro, rIntro := scene("intro", 0, 2_000_000, introClips, introVideos)
	// Body scene has no inline clips; its footage lives in the coda scene.
	sBody, rBody := scene("body", 1, 2_000_000, nil, nil)
	sBody.Clip = &contract.ClipReference{ID: "clip-e", Path: "/media/clip-e.mp4"}
	// Coda scene start is not the body start; the body uses its coda footage at
	// the body timeline start plus the coda video offset (41667us).
	sCoda, rCoda := scene("finaljob-post-segment-body", 2, 2_000_000, nil, []audio.VideoSegment{
		{AssetID: "clip-e", TimelineOffsetUS: 41_667, TimelineDurationUS: 1_958_333},
	})
	// Reuse of clip-a in another scene.
	sReuse, rReuse := scene("reuse", 3, 2_000_000, nil, []audio.VideoSegment{
		{AssetID: "clip-a", TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000},
	})
	// Freeze tail: one real clip then a synthetic freeze segment.
	sFreeze, rFreeze := scene("freeze", 4, 2_000_000, nil, []audio.VideoSegment{
		{AssetID: "clip-d", TimelineOffsetUS: 0, TimelineDurationUS: 1_000_000},
		{AssetID: "clip-d", TimelineOffsetUS: 1_000_000, TimelineDurationUS: 1_000_000, Freeze: true},
	})
	return contract.GenerateResult{
		Scenes:         []contract.Scene{sIntro, sBody, sCoda, sReuse, sFreeze},
		ResolvedScenes: []contract.ResolvedScene{rIntro, rBody, rCoda, rReuse, rFreeze},
		AudioOutput:    contract.AudioOutput{AudioMode: audio.AudioModeCombinedTimeline},
	}
}

func TestCF01AudioOnlySFXCoversRealClipStarts(t *testing.T) {
	result := cf01Fixture()
	source := &fakeAudioAssetSource{assets: map[string]audio.ResolvedAudioAsset{
		"sfx-whoosh-a": {AssetID: "sfx-whoosh-a", Path: "/sfx/whoosh1.wav", DurationUS: 900_000},
		"sfx-whoosh-b": {AssetID: "sfx-whoosh-b", Path: "/sfx/whoosh2.wav", DurationUS: 900_000},
	}}
	duration := int64(400)
	policy := map[string]scriptpkg.GroupSFXPolicy{
		"clips": {Mode: "fixed", AssetID: "sfx-whoosh-a", DurationMS: &duration},
	}
	timeline, plan, _, _, err := CompileCanonicalAudioPlanAudioOnlyWithIntentsPool(
		context.Background(), result, "it", audio.DefaultAudioProfile(), source,
		audio.MixVoiceoverWithDuckedClip, nil, nil, nil, false, policy, []string{"sfx-whoosh-a"}, nil,
	)
	if err != nil {
		t.Fatalf("audio-only compile failed: %v", err)
	}
	var sfxEvents []audio.AudioEvent
	for _, track := range plan.Tracks {
		if track.Role == audio.TrackSFX {
			sfxEvents = append(sfxEvents, track.Events...)
		}
	}
	// 4 intro clips + 1 body coda clip + 1 reuse + 1 real freeze clip = 7 real
	// cuts; the synthetic freeze tail is never a cut.
	if len(sfxEvents) != 7 {
		t.Fatalf("SFX events = %d, want one per real cut (7): %+v", len(sfxEvents), sfxEvents)
	}
	starts := map[int64]int{}
	for _, event := range sfxEvents {
		starts[event.TimelineStartUS/1000]++
	}
	if starts[2042] != 1 {
		t.Fatalf("clip at 41667us offset (2042ms absolute) missing: %v", starts)
	}
	if starts[2000] < 1 {
		t.Fatalf("reuse clip at 2000ms missing: %v", starts)
	}
	// The narration scene at 41667us in the coda: body starts at 2000ms +
	// 41667us rounded -> 2042ms. (Same bucket as the offset clip above is a
	// coincidence of the fixture; both must be present -> count 2.)
	if starts[2042] != 2 {
		t.Fatalf("expected two distinct cues at 2042ms (coda offset + ...): got %d, all=%v", starts[2042], starts)
	}
	// Voice duration must be unchanged by the SFX lane.
	if plan.DurationUS != timeline.DurationUS {
		t.Fatalf("plan duration %d != timeline %d", plan.DurationUS, timeline.DurationUS)
	}

	// Both channels off -> zero SFX events and no failure.
	resultOff := cf01Fixture()
	_, planOff, _, _, err := CompileCanonicalAudioPlanAudioOnlyWithIntentsPool(
		context.Background(), resultOff, "it", audio.DefaultAudioProfile(), source,
		audio.MixVoiceoverWithDuckedClip, nil, nil, nil, false, nil, []string{"sfx-whoosh-a"}, nil,
	)
	if err != nil {
		t.Fatalf("compile with effects off failed: %v", err)
	}
	for _, track := range planOff.Tracks {
		if track.Role == audio.TrackSFX && len(track.Events) != 0 {
			t.Fatalf("effects off must emit zero SFX events, got %d", len(track.Events))
		}
	}
}

func TestCF01FreezeTailNeverGetsCue(t *testing.T) {
	windows := scriptaudio.ClipStartWindowsFromTimeline(audio.CanonicalTimeline{
		Version: audio.TimelineVersion, DurationUS: 4_000_000,
		Segments: []audio.TimelineSegment{{
			ID: "freeze", Index: 0, TimelineStartUS: 0, DurationUS: 4_000_000,
			VideoSegments: []audio.VideoSegment{
				{AssetID: "clip-d", TimelineOffsetUS: 0, TimelineDurationUS: 2_000_000},
				{AssetID: "clip-d", TimelineOffsetUS: 2_000_000, TimelineDurationUS: 2_000_000, Freeze: true},
			},
		}},
	})
	got := scriptaudio.ClipStartGroupSFXIntentsForWindows(windows, map[string]scriptpkg.GroupSFXPolicy{
		"clips": {Mode: "fixed", AssetID: "sfx-whoosh-a"},
	}, false, nil, nil, nil)
	if len(got) != 1 || got[0].AtMS != 0 {
		t.Fatalf("freeze tail got a cue: %+v", got)
	}
}
