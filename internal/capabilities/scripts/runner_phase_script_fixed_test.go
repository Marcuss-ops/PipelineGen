package scriptgeneration

import (
	"context"
	"strings"
	"sync"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// TestApplyFixedSectionsStampsExplicitRoles certifies that injected fixed
// sections carry the explicit SceneRole (opening/closing) alongside their
// ExecutionMode, so projections and documents derive section semantics from
// Role — never from the scene ID.
func TestApplyFixedSectionsStampsExplicitRoles(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "en",
		Intro: &scriptpkg.FixedSection{
			ClipIDs:     []string{"intro-a", "intro-b"},
			DisplayText: "Welcome",
			Playback:    scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, SourceInMS: 0, SourceOutMS: 4_000},
		},
		Outro: &scriptpkg.FixedSection{
			ClipIDs:     []string{"outro-a"},
			DisplayText: "See you next time",
			Playback:    scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, SourceInMS: 0, SourceOutMS: 2_000},
		},
	}
	scenes, err := applyFixedSections(req, []Scene{{
		ID: "body", Index: 0, DurationUS: 5_000_000, Text: map[Language]string{"en": "BODY"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(scenes) != 3 {
		t.Fatalf("scene count = %d, want 3 (intro + body + outro)", len(scenes))
	}
	intro := scenes[0]
	if !intro.ExecutionMode.IsFixedMedia() || intro.Role != scriptpkg.SceneRoleOpening {
		t.Fatalf("intro scene = mode %q role %q, want fixed_media/opening", intro.ExecutionMode, intro.Role)
	}
	if intro.ID != "scene-intro" || intro.Index != 0 {
		t.Fatalf("intro identity = %q@%d, want scene-intro@0", intro.ID, intro.Index)
	}
	if len(intro.Clips) != 2 || intro.Clip == nil || intro.Clip.ID != "intro-a" {
		t.Fatalf("intro clips = %d (primary %v), want both intro clips", len(intro.Clips), intro.Clip)
	}
	if text := strings.TrimSpace(intro.Text[req.SourceLanguage]); text != "Welcome" {
		t.Fatalf("intro text = %q, want display text only", text)
	}
	body := scenes[1]
	if body.ExecutionMode.IsFixedMedia() || body.ID != "body" {
		t.Fatalf("body scene mutated: mode %q id %q", body.ExecutionMode, body.ID)
	}
	outro := scenes[2]
	if !outro.ExecutionMode.IsFixedMedia() || outro.Role != scriptpkg.SceneRoleClosing {
		t.Fatalf("outro scene = mode %q role %q, want fixed_media/closing", outro.ExecutionMode, outro.Role)
	}
	if outro.ID != "scene-outro" || outro.Index != 2 {
		t.Fatalf("outro identity = %q@%d, want scene-outro@2", outro.ID, outro.Index)
	}
}

func TestApplySegmentNoVoiceoverUsesRuntimeClipDurationWhenOmitted(t *testing.T) {
	const runtimeDurationMS = int64(29_000)
	req := GenerateRequest{
		SourceLanguage: "en",
		Render:         scriptpkg.VideoRenderSpec{Enabled: true},
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "cutaway", NoVoiceover: true, ClipIDs: []string{"obama-clip"},
		}}},
	}
	// A fresh local probe is the certified physical duration a full-clip
	// cutaway may use as its playback window.
	clip := &ClipReference{ID: "obama-clip", DurationUS: runtimeDurationMS * 1000, DurationSource: kernelasset.DurationProbe}
	scenes := []Scene{{ID: "cutaway", Index: 0, Clip: clip, Clips: []*ClipReference{clip}}}
	applySegmentNoVoiceoverScenes(req, scenes)
	if scenes[0].DurationMS != runtimeDurationMS || scenes[0].FixedPlayback == nil || scenes[0].FixedPlayback.SourceOutMS != runtimeDurationMS {
		t.Fatalf("runtime clip duration was not applied: duration=%d playback=%+v", scenes[0].DurationMS, scenes[0].FixedPlayback)
	}
	if scenes[0].NativeClip {
		t.Fatal("render-enabled cutaway must use the Chronon rendering lane")
	}
}

func TestApplyFixedSectionsDefaultsOmittedPlaybackWindow(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "en",
		Intro:          &scriptpkg.FixedSection{ClipIDs: []string{"intro-default"}},
	}
	scenes, err := applyFixedSections(req, []Scene{{
		ID: "body", Index: 0, DurationUS: 1_000_000,
		Text: map[Language]string{"en": "BODY"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	intro := scenes[0]
	if intro.DurationMS != scriptpkg.DefaultFixedPlaybackDurationMS {
		t.Fatalf("default intro duration = %dms, want %dms", intro.DurationMS, scriptpkg.DefaultFixedPlaybackDurationMS)
	}
	if intro.FixedPlayback == nil || intro.FixedPlayback.SourceOutMS != scriptpkg.DefaultFixedPlaybackDurationMS {
		t.Fatalf("default intro playback = %#v", intro.FixedPlayback)
	}
}

// TestRenderUnitsForSceneFansTwoClipFixedSections certifies the canonical
// render-unit decomposition: a 2-clip fixed intro/outro produces two render
// units (one per clip) so the second clip receives its own final render,
// while a generated scene stays a single unit on its primary clip.
func TestRenderUnitsForSceneFansTwoClipFixedSections(t *testing.T) {
	fixed := Scene{
		ID: "scene-fixed-01", Index: 0,
		Role:          scriptpkg.SceneRoleOpening,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clip:          &ClipReference{ID: "intro-a", DurationUS: 4_000_000},
		Clips: []*ClipReference{
			{ID: "intro-a", DurationUS: 4_000_000},
			{ID: "intro-b", DurationUS: 4_000_000},
		},
	}
	units := RenderUnitsForScene(fixed)
	if len(units) != 2 {
		t.Fatalf("fixed 2-clip units = %d, want 2", len(units))
	}
	if units[0].ClipIndex != 0 || units[0].Clip.ID != "intro-a" {
		t.Fatalf("unit[0] = index %d clip %q", units[0].ClipIndex, units[0].Clip.ID)
	}
	if units[1].ClipIndex != 1 || units[1].Clip.ID != "intro-b" {
		t.Fatalf("unit[1] = index %d clip %q, want second fixed clip", units[1].ClipIndex, units[1].Clip.ID)
	}

	generated := Scene{
		ID: "scene-0", Index: 0, ExecutionMode: scriptpkg.SceneExecutionGenerated,
		Clip:  &ClipReference{ID: "clip-a"},
		Clips: []*ClipReference{{ID: "clip-a"}, {ID: "clip-b"}},
	}
	genUnits := RenderUnitsForScene(generated)
	if len(genUnits) != 1 || genUnits[0].Clip.ID != "clip-a" {
		t.Fatalf("generated units = %+v, want single primary-clip unit", genUnits)
	}
	stock := Scene{
		ID: "scene-stock", Index: 1, ExecutionMode: scriptpkg.SceneExecutionGenerated,
		Clip:  &ClipReference{ID: "yt_source_audio_0_10_v1"},
		Stock: &scriptpkg.StockBinding{FolderID: "stock-folder"},
	}
	if units := RenderUnitsForScene(stock); len(units) != 0 {
		t.Fatalf("stock scene produced %d local render units; its Drive visual is sent directly to the remote Master", len(units))
	}

	if count := RenderUnitCount([]Scene{fixed, generated, stock}); count != 3 {
		t.Fatalf("RenderUnitCount = %d, want 3 (2 fixed + 1 generated; stock has no local render)", count)
	}
}

// TestRenderUnitsForSceneAcceptsAnyFixedSectionLength protects the public
// contract that fixed intro/outro sections are ordered sequences, not a
// two-clip special case.
func TestRenderUnitsForSceneAcceptsAnyFixedSectionLength(t *testing.T) {
	fixed := Scene{
		ID: "scene-fixed-many", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clips: []*ClipReference{
			{ID: "intro-a"}, {ID: "intro-b"}, {ID: "intro-c"}, {ID: "intro-d"},
		},
	}
	units := RenderUnitsForScene(fixed)
	if len(units) != 4 {
		t.Fatalf("fixed 4-clip units = %d, want 4", len(units))
	}
	for i, unit := range units {
		want := fixed.Clips[i].ID
		if unit.ClipIndex != i || unit.Clip == nil || unit.Clip.ID != want {
			t.Fatalf("unit[%d] = index %d clip %v, want ordered clip %q", i, unit.ClipIndex, unit.Clip, want)
		}
	}
}

// TestLocalizedRenderCaptionTextNeverFallsBackForFixedMedia certifies that a
// fixed scene with no display text renders with an empty caption: the BODY
// source_text must never leak into the intro/outro localized render.
func TestLocalizedRenderCaptionTextNeverFallsBackForFixedMedia(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "en", Source: Source{Type: SourceClips, SourceText: "BODY SOURCE TEXT"}}
	fixed := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Text: map[Language]string{"en": ""}}
	if text := localizedRenderCaptionText(req, fixed); text != "" {
		t.Fatalf("fixed caption = %q, want empty (no BODY fallback)", text)
	}
	fixedWithDisplay := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Text: map[Language]string{"en": "Welcome"}}
	if text := localizedRenderCaptionText(req, fixedWithDisplay); text != "Welcome" {
		t.Fatalf("fixed caption = %q, want display text", text)
	}
	generated := Scene{ID: "scene-0", ExecutionMode: scriptpkg.SceneExecutionGenerated, Text: map[Language]string{"en": ""}}
	if text := localizedRenderCaptionText(req, generated); text != "BODY SOURCE TEXT" {
		t.Fatalf("generated caption = %q, want BODY fallback preserved", text)
	}
}

func TestFixedMediaClipProjectionUsesOriginalClipAudioAndSourceWindow(t *testing.T) {
	clips, intents, durationUS := fixedMediaClipProjection(
		[]string{"intro-1", "intro-2"},
		scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, SourceInMS: 1000, SourceOutMS: 4000},
	)
	if len(clips) != 2 || len(intents) != 2 || durationUS != 6_000_000 {
		t.Fatalf("projection = clips:%d intents:%d duration:%d", len(clips), len(intents), durationUS)
	}
	for i, intent := range intents {
		if intent.Mode != capabilityaudio.AudioClip || !intent.UseOriginalAudio || !intent.ProtectedOriginalAudio || intent.ClipAssetID != clips[i].ID {
			t.Fatalf("intent[%d] = %+v, want original CLIP_AUDIO", i, intent)
		}
		if intent.SourceInUS != 1_000_000 || intent.SourceDurationUS != 3_000_000 {
			t.Fatalf("intent[%d] source window = %+v", i, intent)
		}
	}
}

func TestFixedMediaClipProjectionCanMuteOriginalAudio(t *testing.T) {
	clips, intents, durationUS := fixedMediaClipProjection(
		[]string{"intro-1", "intro-2", "intro-3"},
		scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackSilence, SourceInMS: 0, SourceOutMS: 5_000},
	)
	if len(clips) != 3 || len(intents) != 3 || durationUS != 15_000_000 {
		t.Fatalf("projection = clips:%d intents:%d duration:%d", len(clips), len(intents), durationUS)
	}
	for i, intent := range intents {
		if intent.Mode != capabilityaudio.AudioSilence || intent.ClipAssetID != "" || intent.UseOriginalAudio || intent.ProtectedOriginalAudio {
			t.Fatalf("intent[%d] = %+v, want silent visual-only clip window", i, intent)
		}
		if intent.TimelineDurationUS != 5_000_000 || clips[i].AudioAssetID != "" {
			t.Fatalf("silent clip[%d] = %+v / %+v, want a 5s video window with no source audio", i, clips[i], intent)
		}
	}
	scene := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackSilence},
		Clips:         clips, AudioIntents: intents}
	if err := rebuildFixedMediaTiming(&scene); err != nil {
		t.Fatalf("rebuild muted fixed timing: %v", err)
	}
	if scene.DurationUS != durationUS || len(scene.AudioIntents) != 1 || scene.AudioIntents[0].Mode != capabilityaudio.AudioSilence || scene.AudioIntents[0].TimelineDurationUS != durationUS {
		t.Fatalf("rebuilt silent scene = duration:%d intents:%+v", scene.DurationUS, scene.AudioIntents)
	}
	resolved, err := ResolveScenes([]Scene{scene}, "en", capabilityaudio.AudioModeCombinedTimeline, false)
	if err != nil {
		t.Fatalf("resolve rebuilt silent scene: %v", err)
	}
	if _, err := compileResolvedSceneTimeline(resolved); err != nil {
		t.Fatalf("compile rebuilt silent scene: %v", err)
	}
}

func TestCompileResolvedSceneTimelineAllowsSceneWithoutAudioIntent(t *testing.T) {
	_, err := compileResolvedSceneTimeline([]ResolvedScene{{
		ID: "visual-only", Index: 0, DurationUS: 1_000_000,
	}})
	if err != nil {
		t.Fatalf("compile visual-only scene: %v", err)
	}
}

func TestFixedSectionsCompileWithOriginalAudioOnlyAcrossMixPolicies(t *testing.T) {
	req := GenerateRequest{
		SourceLanguage: "en",
		Intro: &scriptpkg.FixedSection{
			ClipIDs:  []string{"intro-clip"},
			Playback: scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, SourceInMS: 0, SourceOutMS: 3_000},
		},
		Outro: &scriptpkg.FixedSection{
			ClipIDs:  []string{"outro-clip"},
			Playback: scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, SourceInMS: 0, SourceOutMS: 2_000},
		},
	}
	scenes, err := applyFixedSections(req, []Scene{{
		ID: "body", Index: 0, DurationUS: 5_000_000,
		AudioIntents: []capabilityaudio.AudioIntent{
			{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: "body-vo", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000},
			{Mode: capabilityaudio.AudioClip, ClipAssetID: "body-clip", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000, UseOriginalAudio: true},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, policy := range []capabilityaudio.AudioMixPolicy{capabilityaudio.MixVoiceoverOnly, capabilityaudio.MixVoiceoverWithDuckedClip} {
		resolved, err := ResolveScenes(scenes, "en", capabilityaudio.AudioModeCombinedTimeline, false)
		if err != nil {
			t.Fatalf("resolve scenes for policy %q: %v", policy, err)
		}
		timeline, err := compileResolvedSceneTimeline(resolved)
		if err != nil {
			t.Fatalf("compile timeline for policy %q: %v", policy, err)
		}
		plan, err := capabilityaudio.CompileWithMixPolicy(timeline, capabilityaudio.DefaultAudioProfile(), policy)
		if err != nil {
			t.Fatalf("compile audio for policy %q: %v", policy, err)
		}
		voiceover := eventsForRole(plan, capabilityaudio.TrackVoiceover)
		for _, event := range voiceover {
			if event.TimelineStartUS < 3_000_000 || event.TimelineStartUS+event.DurationUS > 8_000_000 {
				t.Fatalf("policy %q emitted voiceover inside fixed section: %+v", policy, event)
			}
		}
		clipEvents := eventsForRole(plan, capabilityaudio.TrackClipAudio)
		for _, event := range clipEvents {
			if event.AssetID == "intro-clip" || event.AssetID == "outro-clip" {
				if !event.ProtectedOriginalAudio || !event.UseOriginalAudio || event.GainDB != 0 {
					t.Fatalf("policy %q altered fixed clip audio: %+v", policy, event)
				}
			}
		}
	}
}

func TestResolveScenesFixedMediaDropsGeneratedAudioAndProtectsOriginalClip(t *testing.T) {
	scenes, err := ResolveScenes([]Scene{{
		ID: "scene-intro", Index: 0, DurationUS: 3_000_000,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		AudioIntents: []capabilityaudio.AudioIntent{
			{Mode: capabilityaudio.AudioVoiceover, VoiceoverAssetID: "must-not-render", SourceDurationUS: 3_000_000, TimelineDurationUS: 3_000_000},
			{Mode: capabilityaudio.AudioClip, ClipAssetID: "intro-clip", SourceDurationUS: 3_000_000, TimelineDurationUS: 3_000_000},
		},
		Clips: []*ClipReference{{ID: "intro-clip", SourceInMS: 0, SourceOutMS: 3000}},
	}}, "en", capabilityaudio.AudioModeCombinedTimeline, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(scenes) != 1 || len(scenes[0].AudioIntents) != 1 {
		t.Fatalf("resolved fixed scene intents = %+v, want one clip intent", scenes)
	}
	intent := scenes[0].AudioIntents[0]
	if intent.Mode != capabilityaudio.AudioClip || intent.ClipAssetID != "intro-clip" || !intent.UseOriginalAudio || !intent.ProtectedOriginalAudio || intent.GainDB != 0 {
		t.Fatalf("resolved fixed audio = %+v, want protected original clip audio", intent)
	}
}

// TestFixedRenderLanguagesPinsSourceFirstDedupedOrder certifies the Intro V2
// fan-out language list: source first, then caller targets, deduplicated.
func TestFixedRenderLanguagesPinsSourceFirstDedupedOrder(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "en", Languages: []Language{"it", "en", "it", "", "es"}}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	scene := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia}
	got := fixedRenderLanguages(req, scene)
	want := []Language{"en", "it", "es"}
	if len(got) != len(want) {
		t.Fatalf("fixedRenderLanguages = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("fixedRenderLanguages = %v, want %v", got, want)
		}
	}
}

func TestFixedRenderLanguagesUsesRequestedRegionalVariantForSameBaseSource(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "pt", Languages: []Language{"pt-BR"}}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	scene := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia}
	got := fixedRenderLanguages(req, scene)
	if len(got) != 1 || got[0] != "pt-BR" {
		t.Fatalf("fixedRenderLanguages = %v, want only requested regional variant pt-BR", got)
	}
}

// TestFixedCaptionTextFallsBackToSourceNeverBody certifies per-language fixed
// captions: translated display text wins, source display text is the fallback,
// BODY narration never leaks.
func TestFixedCaptionTextFallsBackToSourceNeverBody(t *testing.T) {
	scene := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text: map[Language]string{"en": "Welcome", "it": "Benvenuti"}}
	if got := fixedCaptionText(scene, "en", "it"); got != "Benvenuti" {
		t.Fatalf("fixedCaptionText(it) = %q, want translated display text", got)
	}
	if got := fixedCaptionText(scene, "en", "es"); got != "Welcome" {
		t.Fatalf("fixedCaptionText(es) = %q, want source fallback", got)
	}
	empty := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text: map[Language]string{"en": ""}}
	if got := fixedCaptionText(empty, "en", "it"); got != "" {
		t.Fatalf("fixedCaptionText empty = %q, want empty (no BODY fallback)", got)
	}
}

// TestFixedMediaRenderUnitsSizesTheFailureChannel pins the counter that sizes
// the voiceover phase's render-failure channel: it counts ONLY the fixed part
// of the matrix, and it counts exactly what the fixed fan-out can spawn.
func TestFixedMediaRenderUnitsSizesTheFailureChannel(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "en", Languages: []Language{"it", "es"}}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	fixed := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text:  map[Language]string{"en": "INTRO"},
		Clips: []*ClipReference{{ID: "intro-1"}, {ID: "intro-2"}}}
	generated := Scene{ID: "scene-0", ExecutionMode: scriptpkg.SceneExecutionGenerated,
		Clip: &ClipReference{ID: "clip-0"}}
	if got := fixedMediaRenderUnits(req, []Scene{fixed, generated}); got != 6 {
		t.Fatalf("fixedMediaRenderUnits = %d, want 6 (2 clips x 3 languages)", got)
	}
	if got := fixedMediaRenderUnits(req, []Scene{generated}); got != 0 {
		t.Fatalf("fixedMediaRenderUnits(generated only) = %d, want 0", got)
	}
}

// TestLaunchFixedMediaRenders_DispatchesEveryClipPerLanguage pins the local
// Chronon render matrix for fixed intro/outro clips.
func TestLaunchFixedMediaRenders_DispatchesEveryClipPerLanguage(t *testing.T) {
	rec := &recordingLocalizedRenderEnqueuer{}
	runner := NewRunner(newInMemRunRepository(), newStubTextGenerator(nil), newStubTranslator(),
		&entityTimelineVoiceoverGenerator{})
	runner.SetLogger(zap.NewNop())
	runner.SetLocalizedRenderEnqueuer(rec)

	req := defaultTestRequest()
	req.Source.Type = SourceText
	req.SourceLanguage = "en"
	req.Languages = []Language{"it"}
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}

	scene := Scene{
		ID: "scene-intro", Index: 0, Role: scriptpkg.SceneRoleOpening,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text:          map[Language]string{"en": "MILTON LEITE PRESO!", "it": "MILTON LEITE PRESO!"},
		Clips: []*ClipReference{
			{ID: "intro-a", DurationUS: 5_000_000},
			{ID: "intro-b", DurationUS: 5_000_000},
			{ID: "intro-c", DurationUS: 5_000_000},
		},
	}
	scene.Clip = scene.Clips[0]

	var wg sync.WaitGroup
	var failures []LocalizedRenderFailure
	runner.launchFixedMediaRenders(context.Background(), "run-fixed", req,
		scriptpkg.ArtifactRoutingContext{}, ExecutionContext{JobID: "job-fixed"},
		scene, &wg, nil, fixedMediaRenderSink{
			OnFailed: func(failure LocalizedRenderFailure) error {
				failures = append(failures, failure)
				return nil
			},
		})
	wg.Wait()

	rec.mu.Lock()
	inputs := append([]LocalizedRenderInput(nil), rec.inputs...)
	rec.mu.Unlock()
	if len(failures) != 0 {
		t.Fatalf("fixed fan-out reported failures: %+v", failures)
	}
	if len(inputs) != 6 {
		t.Fatalf("dispatched %d fixed renders, want 6 (3 clips x 2 languages)", len(inputs))
	}
	// Every fixed-media unit must carry its own playback window. Without
	// MaxDurationMS the worker renders the whole source clip and the
	// final-job duration check rejects the certified render (V1 intro:
	// 9 s requested, 46 s produced).
	for _, in := range inputs {
		if in.MaxDurationMS != 5_000 {
			t.Fatalf("fixed render %q/%s window = %dms, want the 5000ms clip playback window", in.ClipID, in.Language, in.MaxDurationMS)
		}
	}
}

// TestExpectedRenderUnitsCountsFixedMultilingualFanout certifies the
// INCOMPLETE_RENDER_SET denominator: a 2-clip intro with 3 render languages
// counts 6, a generated scene still counts 1.
func TestExpectedRenderUnitsCountsFixedMultilingualFanout(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "en", Languages: []Language{"it", "es"}}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	fixed := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text:  map[Language]string{"en": "INTRO"},
		Clips: []*ClipReference{{ID: "intro-1"}, {ID: "intro-2"}}}
	generated := Scene{ID: "scene-0", ExecutionMode: scriptpkg.SceneExecutionGenerated,
		Clip: &ClipReference{ID: "clip-0"}}
	if got := expectedRenderUnits(req, []Scene{fixed, generated}); got != 7 {
		t.Fatalf("expectedRenderUnits = %d, want 7 (2 clips x 3 langs + 1 generated)", got)
	}
	solo := GenerateRequest{SourceLanguage: "en"}
	// Without subtitles, the fixed intro falls back to its library asset while
	// the generated body still needs a certified clip render for final assembly.
	if got := expectedRenderUnits(solo, []Scene{fixed, generated}); got != 1 {
		t.Fatalf("expectedRenderUnits source-only = %d, want 1 (generated body remains certified)", got)
	}
}

// TestFixedMediaRenderUnitsSkipsWhenSubtitlesAreDisabled pins the render-lane
// contract: the localization path always burns a subtitle track, so a fixed
// intro whose request disables subtitles must not be enqueued. The final-job
// payload uses the library clip instead.
func TestFixedMediaRenderUnitsSkipsWhenSubtitlesAreDisabled(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "en", Languages: []Language{"it"}}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: false}
	fixed := Scene{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Text:  map[Language]string{"en": "Garlasco — introduzione"},
		Clips: []*ClipReference{{ID: "intro-1"}, {ID: "intro-2"}}}
	if got := fixedMediaRenderUnits(req, []Scene{fixed}); got != 0 {
		t.Fatalf("fixedMediaRenderUnits without subtitles = %d, want 0", got)
	}
	if got := expectedRenderUnits(req, []Scene{fixed}); got != 0 {
		t.Fatalf("expectedRenderUnits without subtitles = %d, want 0", got)
	}
}

func TestGeneratedSceneStillRendersWhenSubtitlesDisabled(t *testing.T) {
	scene := Scene{ID: "scene-body", ExecutionMode: scriptpkg.SceneExecutionGenerated,
		Clip: &ClipReference{ID: "yt_source_clip", DurationUS: 60_000_000}}
	req := GenerateRequest{SourceLanguage: "it",
		Render: scriptpkg.VideoRenderSpec{Enabled: true, Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: false}}}
	if got := expectedRenderUnits(req, []Scene{scene}); got != 1 {
		t.Fatalf("expected render units = %d, want 1 for final assembly certification", got)
	}
	req.Render.Subtitles.Enabled = true
	if got := expectedRenderUnits(req, []Scene{scene}); got != 1 {
		t.Fatalf("expected render units = %d, want 1 when subtitles are enabled", got)
	}
}

type fixedFailureEnqueuer struct{}

func (fixedFailureEnqueuer) EnqueueLocalizedRender(_ context.Context, in LocalizedRenderInput) error {
	if in.ClipID == "first" {
		if err := in.OnFailed(LocalizedRenderFailure{ClipID: in.ClipID, ErrorCode: "LOCALIZED_RENDER_FAILED", Error: "renderer failed"}); err != nil {
			return err
		}
	}
	return context.DeadlineExceeded
}

func TestFixedMediaFailureRecordedOncePerPlacement(t *testing.T) {
	r := NewRunner(newInMemRunRepository(), newStubTextGenerator(nil), newStubTranslator(), &entityTimelineVoiceoverGenerator{})
	r.SetLogger(zap.NewNop())
	r.SetLocalizedRenderEnqueuer(fixedFailureEnqueuer{})
	req := defaultTestRequest()
	req.Source.Type = SourceText
	req.SourceLanguage = "it"
	req.Languages = nil
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true}
	scene := Scene{ID: "intro", Role: scriptpkg.SceneRoleOpening, ExecutionMode: scriptpkg.SceneExecutionFixedMedia, Text: map[Language]string{"it": "Test"}, Clips: []*ClipReference{{ID: "first", DurationUS: 5000000}, {ID: "second", DurationUS: 5000000}}}
	scene.Clip = scene.Clips[0]
	var wg sync.WaitGroup
	failures := make(chan LocalizedRenderFailure, 4)
	phase := make(chan error, 4)
	r.launchFixedMediaRenders(context.Background(), "run", req, scriptpkg.ArtifactRoutingContext{}, ExecutionContext{JobID: "job"}, scene, &wg, phase, fixedMediaRenderSink{OnFailed: func(f LocalizedRenderFailure) error { failures <- f; return nil }})
	wg.Wait()
	close(failures)
	if len(failures) != 2 || len(phase) != 2 {
		t.Fatalf("reports=%d phase errors=%d", len(failures), len(phase))
	}
	codes := map[string]string{}
	for f := range failures {
		codes[f.ClipID] = f.ErrorCode
	}
	if codes["first"] != "LOCALIZED_RENDER_FAILED" || codes["second"] != "LOCALIZED_RENDER_ENQUEUE_FAILED" {
		t.Fatal(codes)
	}
}
