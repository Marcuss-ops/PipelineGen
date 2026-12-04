package scriptgeneration

import (
	"context"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestApplySegmentNoVoiceoverScenesKeepsDatabaseClipAndSkipsTTS(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID:          "cut-01",
			NoVoiceover: true,
			DurationMS:  8000,
			ClipIDs:     []string{"cliprender_cut"},
		}}},
	}
	clip := &ClipReference{ID: "cliprender_cut", Path: "/tmp/cliprender_cut.mp4"}
	scenes := []Scene{{
		ID: "cut-01", Index: 0, Clip: clip,
		Text: map[Language]string{"it": "descrizione non parlata"},
	}}

	applySegmentNoVoiceoverScenes(req, scenes)

	if !scenes[0].ExecutionMode.IsFixedMedia() {
		t.Fatalf("execution mode = %q, want fixed_media", scenes[0].ExecutionMode)
	}
	if !scenes[0].NativeClip {
		t.Fatal("the cutaway must be marked native_clip")
	}
	if scenes[0].FixedPlayback == nil || !scenes[0].FixedPlayback.Valid() {
		t.Fatalf("fixed playback = %+v, want a valid original_clip policy", scenes[0].FixedPlayback)
	}
	if scenes[0].FixedPlayback.AudioMode != scriptpkg.FixedPlaybackOriginalClip || scenes[0].FixedPlayback.SourceInMS != 0 || scenes[0].FixedPlayback.SourceOutMS != 8000 {
		t.Fatalf("fixed playback = %+v, want original_clip window 0..8000ms", scenes[0].FixedPlayback)
	}
	if scenes[0].ExecutionMode.AllowsTTS() {
		t.Fatal("the cutaway must not allow TTS")
	}
	if scenes[0].DurationMS != 8000 || scenes[0].DurationUS != 8_000_000 {
		t.Fatalf("duration = %dms/%dus, want 8000ms/8000000us", scenes[0].DurationMS, scenes[0].DurationUS)
	}
	if scenes[0].Text["it"] != "" {
		t.Fatalf("cutaway text = %q, want empty (the clip is the text surface)", scenes[0].Text["it"])
	}
	if clip.SourceInMS != 0 || clip.SourceOutMS != 8000 || clip.DurationUS != 8_000_000 {
		t.Fatalf("clip window = in:%d out:%d duration:%d, want 0/8000/8000000", clip.SourceInMS, clip.SourceOutMS, clip.DurationUS)
	}
	if len(scenes[0].AudioIntents) != 1 {
		t.Fatalf("audio intents = %+v, want exactly one protected original-clip intent", scenes[0].AudioIntents)
	}
	intent := scenes[0].AudioIntents[0]
	if intent.Mode != capabilityaudio.AudioClip || intent.ClipAssetID != "cliprender_cut" || !intent.UseOriginalAudio || !intent.ProtectedOriginalAudio {
		t.Fatalf("audio intent = %+v, want protected original clip audio", intent)
	}
}

func TestApplySegmentNoVoiceoverScenesDefersUnknownFullClipDuration(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "saviano-01", NoVoiceover: true, ClipIDs: []string{"7BVZlFKYz3k_main_01_part01"},
		}}},
	}
	scenes := []Scene{{
		ID: "saviano-01", Index: 0, DurationMS: 66_800, DurationUS: 66_800_000,
	}}

	applySegmentNoVoiceoverScenes(req, scenes)

	if scenes[0].FixedPlayback == nil || scenes[0].FixedPlayback.SourceOutMS != 0 {
		t.Fatalf("fixed playback = %+v, want an open end for the unresolved full clip", scenes[0].FixedPlayback)
	}
	if scenes[0].Clip == nil || scenes[0].Clip.SourceOutMS != 0 || scenes[0].Clip.DurationUS != 0 {
		t.Fatalf("clip = %+v, want no fabricated source end or asset duration", scenes[0].Clip)
	}
	if scenes[0].Audio.SourceDurationUS != 0 || scenes[0].Audio.TimelineDurationUS != 0 {
		t.Fatalf("audio intent = %+v, want duration deferred until media resolution", scenes[0].Audio)
	}
	if scenes[0].DurationMS != 66_800 {
		t.Fatalf("provisional scene duration = %dms, want narration estimate retained only for ordering", scenes[0].DurationMS)
	}
}

func TestApplySegmentNoVoiceoverScenesDefersUnprovenancedClipDuration(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "saviano-01", NoVoiceover: true, ClipIDs: []string{"saviano-clip"},
		}}},
	}
	clip := &ClipReference{ID: "saviano-clip", DurationUS: 52_000_000}
	scenes := []Scene{{ID: "saviano-01", Index: 0, Clip: clip}}

	applySegmentNoVoiceoverScenes(req, scenes)

	// A catalog DurationUS without provenance is the SOURCE length, not an
	// editorial trim: the caller omitted duration_ms, so the playback window
	// keeps the 0 sentinel for the media boundary to resolve.
	if scenes[0].FixedPlayback == nil || scenes[0].FixedPlayback.SourceOutMS != 0 {
		t.Fatalf("fixed playback = %+v, want an open end for the unresolved full clip", scenes[0].FixedPlayback)
	}
	if clip.SourceOutMS != 0 {
		t.Fatalf("clip source end = %dms, want the 0 sentinel until media resolution", clip.SourceOutMS)
	}
	// The known asset duration stays usable for provisional scene ordering.
	if scenes[0].DurationMS != 52_000 {
		t.Fatalf("provisional scene duration = %dms, want 52000ms for ordering only", scenes[0].DurationMS)
	}
}

// TestFixedMediaUnprovenancedDurationCannotExceedPhysicalSource is the
// regression test for the P1 fixed-media ticket: the v5 job failed in
// COMPILING_AUDIO after asking for [0,70800]ms from a 49,002ms asset. The
// provisional 70,800ms scene estimate must never become the playback window.
func TestFixedMediaUnprovenancedDurationCannotExceedPhysicalSource(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "clip-originale-21", NoVoiceover: true, ClipIDs: []string{"vuqdEtl_gd0_main_02_part01"},
		}}},
	}
	// The materialized scene carried a narration/WPM estimate; the clip itself
	// was copied from the catalog before its duration was certified.
	clip := &ClipReference{ID: "vuqdEtl_gd0_main_02_part01", DurationUS: 70_800_000}
	scenes := []Scene{{
		ID: "clip-originale-21", Index: 0, DurationMS: 70_800, DurationUS: 70_800_000, Clip: clip,
	}}

	applySegmentNoVoiceoverScenes(req, scenes)

	if scenes[0].FixedPlayback == nil || scenes[0].FixedPlayback.SourceOutMS != 0 {
		t.Fatalf("fixed playback = %+v, want the 0 sentinel for the complete clip", scenes[0].FixedPlayback)
	}
	if err := ApplyFixedPlaybackWindow(&scenes[0], scenes[0].Clip, 49_002_000); err != nil {
		t.Fatalf("media resolution must certify the 49,002ms source: %v", err)
	}
	if scenes[0].Clip.SourceOutMS != 49_002 {
		t.Fatalf("clip source end = %dms, want the certified 49,002ms source", scenes[0].Clip.SourceOutMS)
	}
}

func TestApplySegmentNoVoiceoverScenesUsesExplicitClipCutWindow(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "saviano-01", NoVoiceover: true, ClipIDs: []string{"saviano-clip"},
		}}},
	}
	clip := &ClipReference{ID: "saviano-clip", DurationUS: 52_000_000, SourceOutMS: 31_000}
	scenes := []Scene{{ID: "saviano-01", Index: 0, Clip: clip}}

	applySegmentNoVoiceoverScenes(req, scenes)

	if scenes[0].FixedPlayback == nil || scenes[0].FixedPlayback.SourceOutMS != 31_000 {
		t.Fatalf("fixed playback = %+v, want the clip's explicit 31,000ms cut window", scenes[0].FixedPlayback)
	}
	if clip.SourceOutMS != 31_000 {
		t.Fatalf("clip source end = %dms, want the explicit 31,000ms cut window", clip.SourceOutMS)
	}
}

func TestCutClipOriginRangeSurvivesNarratedThenFixedSceneAudioCompilation(t *testing.T) {
	const clipID = "7BVZlFKYz3k_main_07_part01"
	// The catalog evidence retains the parent's YouTube coordinates separately;
	// both scene bindings below must use only the already-cut 60.010s file.
	clipForNarration := &ClipReference{ID: clipID, DurationUS: 60_010_000, SourceInMS: 0, SourceOutMS: 60_010}
	clipForCutaway := &ClipReference{ID: clipID, DurationUS: 60_010_000, SourceInMS: 0, SourceOutMS: 60_010}
	req := GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "contesto-10", ClipIDs: []string{clipID}},
			{ID: "saviano-documenti-10", NoVoiceover: true, DurationMS: 59_810, ClipIDs: []string{clipID}},
		}},
	}
	scenes := []Scene{
		{
			ID: "contesto-10", Index: 0, ExecutionMode: scriptpkg.SceneExecutionGenerated, DurationUS: 60_010_000, DurationMS: 60_010,
			Clip: clipForNarration, Clips: []*ClipReference{clipForNarration},
			AudioIntents: []capabilityaudio.AudioIntent{
				{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: "narration", SourceDurationUS: 60_010_000, TimelineDurationUS: 60_010_000},
				{Mode: capabilityaudio.AudioClip, ClipAssetID: clipID, SourceInUS: 0, SourceDurationUS: 60_010_000, TimelineDurationUS: 60_010_000, UseOriginalAudio: true},
			},
		},
		{
			ID: "saviano-documenti-10", Index: 1, DurationUS: 59_810_000, DurationMS: 59_810,
			Clip: clipForCutaway, Clips: []*ClipReference{clipForCutaway},
			AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioClip, ClipAssetID: clipID, SourceInUS: 0, SourceDurationUS: 59_810_000, TimelineDurationUS: 59_810_000, UseOriginalAudio: true}},
		},
	}
	applySegmentNoVoiceoverScenes(req, scenes)
	if scenes[0].ExecutionMode.IsFixedMedia() || !scenes[1].ExecutionMode.IsFixedMedia() {
		t.Fatalf("scene modes = %q / %q, want narrated then fixed-media cutaway", scenes[0].ExecutionMode, scenes[1].ExecutionMode)
	}
	for i, scene := range scenes {
		clip := scene.Clip
		if clip == nil || clip.SourceInMS != 0 || clip.SourceOutMS > 60_010 {
			t.Fatalf("scene %d physical source window = %+v, want [0..60010]ms", i, clip)
		}
	}
	resolved, err := ResolveScenes(scenes, "it", capabilityaudio.AudioModeCombinedTimeline, false)
	if err != nil {
		t.Fatalf("resolve narrated + fixed cut-clip scenes: %v", err)
	}
	timeline, err := compileResolvedSceneTimeline(resolved)
	if err != nil {
		t.Fatalf("compile combined audio timeline: %v", err)
	}
	plan, err := capabilityaudio.CompileWithMixPolicy(timeline, capabilityaudio.DefaultAudioProfile(), capabilityaudio.MixVoiceoverWithDuckedClip)
	if err != nil {
		t.Fatalf("compile voiceover_with_ducked_clip plan: %v", err)
	}
	if len(eventsForRole(plan, capabilityaudio.TrackVoiceover)) == 0 {
		t.Fatal("narrated scene lost its voiceover while compiling the adjacent fixed cutaway")
	}
	for _, event := range eventsForRole(plan, capabilityaudio.TrackClipAudio) {
		if event.SourceInUS < 0 || event.SourceInUS+event.SourceDurationUS > 60_010_000 {
			t.Fatalf("compiled clip event escaped the physical file window: %+v", event)
		}
	}
}

func TestValidateClipSceneOutputSkipsNativeCutaway(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "it"}
	scenes := []Scene{{
		ID: "cut-01", Index: 1,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia, NativeClip: true,
		Text: map[Language]string{"it": ""},
	}}
	if !(&Runner{}).validateClipSceneOutput(context.Background(), "run", req, ExecutionContext{}, ExecutionStep{}, scenes) {
		t.Fatal("a native cutaway must not be validated as narration")
	}
}

func TestFixedMediaNeedsLocalizedRenderSkipsNativeClipCutaways(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "it",
		Render:         scriptpkg.VideoRenderSpec{Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: true}},
	}
	opening := Scene{ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Role: scriptpkg.SceneRoleOpening, Text: map[Language]string{"it": "Apertura"}}
	closing := Scene{ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Role: scriptpkg.SceneRoleClosing, Text: map[Language]string{"it": "Chiusura"}}
	body := Scene{ExecutionMode: scriptpkg.SceneExecutionFixedMedia, NativeClip: true, Role: scriptpkg.SceneRoleBody, Text: map[Language]string{"it": ""}}
	if !fixedMediaNeedsLocalizedRender(req, opening) {
		t.Fatal("a captioned opening must use the localized subtitle render lane")
	}
	if !fixedMediaNeedsLocalizedRender(req, closing) {
		t.Fatal("a captioned closing must use the localized subtitle render lane")
	}
	if fixedMediaNeedsLocalizedRender(req, body) {
		t.Fatal("a body fixed-media clip cutaway must stay native, never localized")
	}
}

func TestBuildFinalJobPayloadsBodyFixedClipUsesDatabaseAsset(t *testing.T) {
	result := &GenerateResult{

		Scenes: []Scene{{
			ID: "cut-01", Index: 0,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia, NativeClip: true, Role: scriptpkg.SceneRoleBody,
			Clip: &ClipReference{ID: "cliprender_cut", DurationUS: 2_000_000, SourceOutMS: 2_000},
			Text: map[Language]string{"it": ""},
		}}, AudioOutput: AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
			DurationUS: 2_000_000,
			Segments: []capabilityaudio.TimelineSegment{{
				ID: "cut-01", DurationUS: 2_000_000, FixedMedia: true,
				AudioIntents: []capabilityaudio.AudioIntent{{
					Mode: capabilityaudio.AudioClip, ClipAssetID: "cliprender_cut",
					SourceDurationUS: 2_000_000, TimelineDurationUS: 2_000_000, UseOriginalAudio: true,
				}},
			}},
		},
			FinalAudio: certifiedFinalAudio(2_000)},
	}

	pre, _, err := BuildFinalJobPayloads(context.Background(), "run-cut", GenerateRequest{Title: "Cutaway", SourceLanguage: "it"}, result, finalJobPayloadResolver{})
	if err != nil {
		t.Fatalf("BuildFinalJobPayloads: %v", err)
	}
	plan := decodeFinalJobPlanForTest(t, pre)
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 {
		t.Fatalf("compiled plan = %+v, want one body clip segment", plan.VideoTracks)
	}
	if got := plan.VideoTracks[0].Segments[0].AssetID; got != "drive-asset" {
		t.Fatalf("compiled clip asset = %q, want the database asset resolved by the library (not a localized render)", got)
	}
}
