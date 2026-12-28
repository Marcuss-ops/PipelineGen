package scriptgeneration

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestMikeTyson1000WordManifestBuildsFiveSceneTenLanguageRuntimeRequest(t *testing.T) {
	body, err := os.ReadFile("../../../ops/jobs/mike_tyson_1000w_5scene_10lang.generate.json")
	if err != nil {
		t.Fatal(err)
	}
	var env scriptpkg.GenerationEnvelopeV2
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&env); err != nil {
		t.Fatalf("decode Mike Tyson runtime manifest: %v", err)
	}
	if len(env.Items) != 1 {
		t.Fatalf("manifest items=%d, want one", len(env.Items))
	}
	item := env.Items[0]
	if len(item.ScriptParams.Segments) != 5 || item.ScriptParams.TargetWords != 1000 || item.ScriptParams.MinWords != 950 {
		t.Fatalf("script target=%d minimum=%d scenes=%d, want 1000/950/5", item.ScriptParams.TargetWords, item.ScriptParams.MinWords, len(item.ScriptParams.Segments))
	}
	cities := []string{"Brooklyn", "Catskill", "Atlantic City", "Tokyo", "Las Vegas"}
	phrases := []string{
		"Origins Shape the Fighter.",
		"Discipline Builds the Foundation.",
		"Precision Changes the Outcome.",
		"A Loss Can Rewrite a Record.",
		"A Comeback Starts With One Round.",
	}
	for i, segment := range item.ScriptParams.Segments {
		if segment.TargetWords != 200 || segment.MinWords != 190 || segment.MaxWords != 0 {
			t.Errorf("scene %d word bounds=%d/%d/%d, want target/minimum 200/190 and a validator-derived maximum", i, segment.TargetWords, segment.MinWords, segment.MaxWords)
		}
		if strings.TrimSpace(segment.SourceText) == "" {
			t.Errorf("scene %d has no grounded brief", i)
		}
		if i < len(cities) && (!strings.Contains(segment.SourceText, cities[i]) || !strings.Contains(segment.SourceText, phrases[i])) {
			t.Errorf("scene %d brief must anchor city %q and phrase %q", i, cities[i], phrases[i])
		}
		for cityIndex, city := range cities {
			if cityIndex != i && strings.Contains(segment.SourceText, city) {
				t.Errorf("scene %d also names another scene's city %q", i, city)
			}
		}
	}

	request, err := BuildGenerateRequest(&env, "mike-tyson-contract-test")
	if err != nil {
		t.Fatalf("build runtime request: %v", err)
	}
	if request.Model != "gemma4:e4b" || request.SourceLanguage != "en" || len(request.Languages) != 9 || len(request.VoiceoverLanguages) != 10 {
		t.Fatalf("generation model/language fanout model=%q source=%q translations=%v voiceovers=%v", request.Model, request.SourceLanguage, request.Languages, request.VoiceoverLanguages)
	}
	// The rehearsal manifest deliberately forces regeneration so the run does
	// not reuse persisted generation/cache data; the top-level force_refresh
	// fans out to every surface in BuildGenerateRequest.
	if !request.ForceRefresh || !request.Source.ForceRefresh || !request.ScriptParams.ForceRefresh {
		t.Fatalf("manifest must force regeneration on every surface: request=%t source=%t script=%t", request.ForceRefresh, request.Source.ForceRefresh, request.ScriptParams.ForceRefresh)
	}
	if !request.SaveToDB || !request.Render.Enabled || !request.Render.RequiresGPU() || request.Render.Subtitles == nil || !request.Render.Subtitles.Enabled {
		t.Fatalf("persistence/render/subtitle contract not enabled: save=%t render=%+v", request.SaveToDB, request.Render)
	}
	// The rehearsal manifest publishes no Docs artifacts. Google Docs is
	// retired, so the tombstone is carried through verbatim.
	if request.Docs.Enabled {
		t.Fatalf("docs contract enabled=%t languages=%v, want docs disabled", request.Docs.Enabled, request.Docs.Languages)
	}
	if request.Audio != capabilityaudio.AudioModeCombinedTimeline || len(request.SoundEffects) != 5 || len(request.BackgroundMusic) != 1 {
		t.Fatalf("audio contract mode=%q SFX=%d BGM=%d, want combined/5/1", request.Audio, len(request.SoundEffects), len(request.BackgroundMusic))
	}
}

func TestBuildGenerateRequest_PropagatesLLMIdentity(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"test","language":"en","tone":"playful","style":"short funny social narration","model":"gemma4:e2b","source":{"type":"text","topic":"topic"}}]}`), &env)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "llm-identity-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "gemma4:e2b" || got.Tone != "playful" || got.Style != "short funny social narration" {
		t.Fatalf("LLM identity = model %q tone %q style %q", got.Model, got.Tone, got.Style)
	}
}

func TestBuildGenerateRequest_PropagatesEditorialGatePolicy(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"test","language":"en","editorial_gate_policy":" STRICT ","editorial_acceptance_profile":" Documentary.V1 ","source":{"type":"text","topic":"topic"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "editorial-policy")
	if err != nil {
		t.Fatal(err)
	}
	if got.EditorialGatePolicy != "strict" {
		t.Fatalf("editorial gate policy = %q, want normalized strict", got.EditorialGatePolicy)
	}
	if got.EditorialAcceptanceProfile != "documentary.v1" {
		t.Fatalf("editorial acceptance profile = %q, want normalized documentary.v1", got.EditorialAcceptanceProfile)
	}
}

func TestBuildGenerateRequest_PropagatesMinimumVisualMoments(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"test","language":"en","min_visual_moments_per_scene":10,"source":{"type":"text","topic":"topic"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "visual-moments")
	if err != nil {
		t.Fatal(err)
	}
	if got.MinVisualMomentsPerScene != 10 {
		t.Fatalf("minimum visual moments = %d, want 10", got.MinVisualMomentsPerScene)
	}
}

// The envelope has ONE final-render flag: final_job. The retired
// final_job_remote duplicate must be rejected at decode, and final_job alone
// must reach the durable request so the Master owns the complete video.
func TestBuildGenerateRequest_FinalJobForcesRemoteHandoff(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{"version":3,"final_job":true,"items":[{"title":"test","language":"en","tone":"playful","style":"short funny social narration","model":"gemma4:e2b","source":{"type":"text","topic":"topic"}}]}`), &env)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "remote-final-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.FinalJob {
		t.Fatal("final_job was dropped by the builder")
	}

	if _, err := scriptpkg.DecodeGenerationEnvelopeStrict([]byte(`{"version":3,"final_job_remote":true,"items":[]}`)); err == nil {
		t.Fatal("final_job_remote was retired; a payload still carrying it must fail closed")
	}
}

func TestBuildGenerateRequestCarriesAnimationCounts(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"styles","language":"en","source":{"type":"text","topic":"topic"},"animation_counts":{"images":3,"important_phrase":4,"maps":2,"chain_mode_cumulative":1}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	request, err := BuildGenerateRequest(&env, "animation-counts")
	if err != nil {
		t.Fatal(err)
	}
	if request.AnimationCounts["images"] != 3 || request.AnimationCounts["important_phrase"] != 4 || request.AnimationCounts["maps"] != 2 || request.AnimationCounts["chain_mode_cumulative"] != 1 {
		t.Fatalf("animation_counts did not reach runtime request: %#v", request.AnimationCounts)
	}
	request.AnimationCounts["images"] = 1
	if env.Items[0].AnimationCounts["images"] != 3 {
		t.Fatal("runtime request aliases mutable envelope animation_counts")
	}
}

func TestBuildGenerateRequestCarriesAnimationDirectives(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"timeline","language":"it","source":{"type":"text","topic":"topic"},"animation_contract_version":2,"animation_directives":[{"scope":"element","scene_ref":"scene-01","target":"date","mode":"exact","motion_id":"date_typewriter_01"}]}]}`), &env); err != nil {
		t.Fatal(err)
	}
	request, err := BuildGenerateRequest(&env, "animation-directive")
	if err != nil {
		t.Fatal(err)
	}
	if request.AnimationContractVersion != 2 || len(request.AnimationDirectives) != 1 {
		t.Fatalf("animation directive contract lost: version=%d directives=%+v", request.AnimationContractVersion, request.AnimationDirectives)
	}
	got := request.Generation()
	if got.AnimationContractVersion != 2 || len(got.AnimationDirectives) != 1 || got.AnimationDirectives[0].SceneRef != "scene-01" {
		t.Fatalf("generation projection lost directive: %+v", got)
	}
}

func TestBuildGenerateRequestCarriesGenerateMetadata(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"plain","language":"it","source":{"type":"text","topic":"topic"},"output":{"generate_metadata":false}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	request, err := BuildGenerateRequest(&env, "metadata-disabled")
	if err != nil {
		t.Fatal(err)
	}
	if request.GenerateMetadata.AsBool() {
		t.Fatal("generate_metadata=false became enabled")
	}
	if request.Generation().GenerateMetadata.AsBool() {
		t.Fatal("generation projection lost generate_metadata=false")
	}
}

func TestBuildGenerateRequestDefaultsOverlayChainGapToFiveSeconds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		want   int
	}{
		{name: "default", want: 5000},
		{name: "explicit gap wins", config: `,"animation_counts":{"chain_gap_ms":1250}`, want: 1250},
		{name: "explicit disable wins", config: `,"animation_counts":{"chain_disabled":1}`, want: 0},
		{name: "explicit enabled uses default gap", config: `,"animation_counts":{"chain_enabled":1}`, want: 5000},
		{name: "disable dominates enabled", config: `,"animation_counts":{"chain_enabled":1,"chain_disabled":1}`, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var env scriptpkg.GenerationEnvelopeV2
			payload := `{"version":3,"items":[{"title":"chain","language":"en","source":{"type":"text","topic":"topic"}` + tc.config + `}]}`
			if err := json.Unmarshal([]byte(payload), &env); err != nil {
				t.Fatal(err)
			}
			request, err := BuildGenerateRequest(&env, "chain-default")
			if err != nil {
				t.Fatal(err)
			}
			if got := request.AnimationCounts["chain_gap_ms"]; got != tc.want {
				t.Fatalf("chain_gap_ms = %d, want %d (%#v)", got, tc.want, request.AnimationCounts)
			}
		})
	}
}

func TestBuildGenerateRequestPropagatesMixedMediaMode(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Version: 3, Items: []scriptpkg.GenerationItemV2{{
		ID: "mixed-builder", Language: "en", MediaMode: scriptpkg.MediaModeMixed,
		Source: scriptpkg.SourceSpec{Type: scriptpkg.SourceClips, ClipIDs: []string{"clip-0"}},
		Output: scriptpkg.OutputSpec{StockEnabled: scriptpkg.ToggleEnabled, StockBindings: []scriptpkg.StockBindingInput{{
			Index: 0, FolderID: "folder-1", FolderLink: "https://drive.google.com/drive/folders/folder-1", StartMs: 0, EndMs: 5000,
		}}},
	}}}
	got, err := BuildGenerateRequest(env, "mixed-builder-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.MediaMode != scriptpkg.MediaModeMixed {
		t.Fatalf("media mode = %q, want mixed", got.MediaMode)
	}
	if len(got.StockBindings) != 1 {
		t.Fatalf("stock bindings = %d, want 1", len(got.StockBindings))
	}
}

func TestBuildGenerateRequest_ForceRefreshReachesGenerationAndVidRush(t *testing.T) {
	env := scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{
			ID:           "force-refresh",
			Source:       scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "topic"},
			ScriptParams: scriptpkg.ScriptSpec{TargetWords: 100},
		}},
		ForceRefresh: true,
	}
	got, err := BuildGenerateRequest(&env, "force-refresh-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.ForceRefresh || !got.ScriptParams.ForceRefresh {
		t.Fatalf("force refresh was not propagated: request=%v script=%v", got.ForceRefresh, got.ScriptParams.ForceRefresh)
	}
	if !got.MediaPlan.ForceRefreshAssets || !got.MediaPlan.ForceRefreshExtraction || !got.MediaPlan.ForceRefreshBindings {
		t.Fatalf("force refresh did not reach VidRush media plan: %+v", got.MediaPlan)
	}
}

func TestBuildGenerateRequest_PropagatesSegmentEntityExtractionOverrides(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	payload := `{"version":3,"items":[{"source":{"type":"text","topic":"editorial"},"script_params":{"segments":[{"id":"scene-on","topic":"enabled","extract_entities":"enabled"},{"id":"scene-off","topic":"disabled","extract_entities":"disabled"}]},"output":{"extract_entities":"disabled"}}]}`
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "segment-extraction")
	if err != nil {
		t.Fatal(err)
	}
	if got.ExtractEntities != scriptpkg.ToggleDisabled || len(got.ScriptParams.Segments) != 2 {
		t.Fatalf("run toggle/segments were not carried: run=%q segments=%+v", got.ExtractEntities, got.ScriptParams.Segments)
	}
	if got.ScriptParams.Segments[0].ExtractEntities != scriptpkg.ToggleEnabled || got.ScriptParams.Segments[1].ExtractEntities != scriptpkg.ToggleDisabled {
		t.Fatalf("segment overrides = %+v", got.ScriptParams.Segments)
	}
}

func TestBuildGenerateRequest_PropagatesVerbatimSourceText(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"source":{"type":"text","topic":"existing script"},"script_params":{"source_text_verbatim":true,"segments":[{"id":"scene-one","topic":"first","source_text":"Exact scene text."}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "verbatim-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.ScriptParams.SourceTextVerbatim || len(got.ScriptParams.Segments) != 1 || got.ScriptParams.Segments[0].SourceText != "Exact scene text." {
		t.Fatalf("verbatim source text contract was not propagated: %+v", got.ScriptParams)
	}
}

func TestBuildGenerateRequest_PropagatesSaveToDB(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"persisted","language":"it","source":{"type":"text","topic":"topic"},"output":{"save_to_db":true}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "persist-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.SaveToDB {
		t.Fatal("output.save_to_db=true must reach GenerateRequest")
	}
}

func TestBuildGenerateRequest_PropagatesVideoRenderContract(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	// The canonical spelling is output.render.watermark / output.render
	// .subtitles. The legacy top-level output.watermark/output.subtitles
	// compatibility blocks were removed (SSOT: one owner per fact).
	err := json.Unmarshal([]byte(`{
		"version":3,
		"items":[{
			"language":"it",
			"source":{"type":"clips","clip_ids":["clip-a"]},
			"output":{
				"render":{
					"watermark":{"enabled":true,"asset_id":"wm-main","opacity":0.85},
					"subtitles":{"enabled":true}
				}
			}
		}]
	}`), &env)
	if err != nil {
		t.Fatal(err)
	}

	got, err := BuildGenerateRequest(&env, "render-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Render.Enabled || got.Render.Watermark == nil || !got.Render.Watermark.Enabled {
		t.Fatalf("watermark render contract not propagated: %+v", got.Render)
	}
	if got.Render.Watermark.AssetID != "wm-main" || got.Render.Watermark.Position != "top_right" {
		t.Fatalf("watermark defaults/asset not preserved: %+v", got.Render.Watermark)
	}
	if got.Render.Subtitles == nil || !got.Render.Subtitles.Enabled || got.Render.Subtitles.Mode != "burn" {
		t.Fatalf("subtitle render contract not propagated: %+v", got.Render.Subtitles)
	}
}

func TestBuildGenerateRequest_PropagatesOverlayStyle(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{
		"version":3,"items":[{
			"source":{"type":"clips","clip_ids":["clip-a"]},
			"overlay_style":{
				"color":[1,0.5,0.1,1],
				"size":{"width":640,"height":360,"font_size":72},
				"shadow":{"enabled":true,"color":"#000000","opacity":0.7,"blur":12,"offset":[0,6]},
				"transition_in":{"preset":"fade_in","duration_frames":12}
			},
			"phrase_motion_family":"modern_apple",
			"max_phrase_overlays":12
		}]
	}`), &env)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "overlay-style-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.OverlayStyle == nil || got.OverlayStyle.Size == nil || got.OverlayStyle.Size.Width == nil || *got.OverlayStyle.Size.Width != 640 {
		t.Fatalf("overlay style was not propagated: %+v", got.OverlayStyle)
	}
	if got.OverlayStyle.Shadow == nil || !got.OverlayStyle.Shadow.Enabled || got.OverlayStyle.TransitionIn == nil {
		t.Fatalf("overlay shadow/transition was not propagated: %+v", got.OverlayStyle)
	}
	if got.PhraseMotionFamily != "modern_apple" {
		t.Fatalf("phrase motion family = %q, want modern_apple", got.PhraseMotionFamily)
	}
	if got.MaxPhraseOverlays != 12 {
		t.Fatalf("max phrase overlays = %d, want the caller value 12", got.MaxPhraseOverlays)
	}
}

func TestBuildGenerateRequest_PreservesEnglishPerClipSourceText(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{
		"version":3,
		"items":[{
			"language":"en",
			"source":{"type":"clips","transcript_policy":"source_text_fallback"},
			"script_params":{"segments":[
				{"id":"scene-0","topic":"Adam Driver interview","source_text":"Adam Driver reflects on his creative work during a thoughtful interview.","clip_ids":["clip-adam"]},
				{"id":"scene-1","topic":"Zendaya interview","source_text":"Zendaya answers questions with confidence and spontaneous energy.","clip_ids":["clip-zendaya"]}
			]}
		}]
	}`), &env)
	if err != nil {
		t.Fatal(err)
	}

	got, err := BuildGenerateRequest(&env, "english-clips-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceLanguage != "en" || len(got.ScriptParams.Segments) != 2 {
		t.Fatalf("english segment contract not preserved: language=%q segments=%d", got.SourceLanguage, len(got.ScriptParams.Segments))
	}
	for i, segment := range got.ScriptParams.Segments {
		if segment.SourceText == "" || len(segment.ClipIDs) != 1 {
			t.Fatalf("segment %d lost source_text or clip binding: %+v", i, segment)
		}
	}
}

func TestBuildGenerateRequest_MapsExplicitDocsConfig(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	err := json.Unmarshal([]byte(`{
		"version": 3,
		"items": [{
			"title": "test",
			"language": "it",
			"source": {"type": "text", "topic": "topic"},
			"docs": {"enabled": true, "languages": ["it"], "folder_id": "folder"}
		}]
	}`), &env)
	if err != nil {
		t.Fatal(err)
	}

	got, err := BuildGenerateRequest(&env, "key")
	if err != nil {
		t.Fatal(err)
	}

	if !got.Docs.Enabled || got.Docs.FolderID != "folder" {
		t.Fatalf("docs config not mapped: %+v", got.Docs)
	}
	if len(got.Docs.Languages) != 1 || got.Docs.Languages[0] != "it" {
		t.Fatalf("docs languages not mapped: %v", got.Docs.Languages)
	}
}

func TestBuildGenerateRequest_MapsResearchSourcePolicy(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{
		"version": 3,
		"items": [{
			"title": "research",
			"language": "it",
			"source": {
				"type": "research",
				"topic": "Maya",
				"query": "Maya archaeology",
				"search": true,
				"force_refresh": true,
				"cache": {"mode": "force_refresh", "ttl_hours": 168, "version": "research-v1"},
				"research": {"max_queries": 4, "max_pages": 8, "min_sources": 3, "require_citations": true}
			}
		}]
	}`), &env); err != nil {
		t.Fatal(err)
	}

	got, err := BuildGenerateRequest(&env, "research-policy-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Source.Type != SourceType(scriptpkg.SourceResearch) || !got.Source.Search || !got.Source.ForceRefresh {
		t.Fatalf("research source policy was not mapped: %+v", got.Source)
	}
	if got.Source.CachePolicy.Mode != scriptpkg.SourceCacheModeForceRefresh || got.Source.CachePolicy.Version != "research-v1" {
		t.Fatalf("research cache policy was not mapped: %+v", got.Source.CachePolicy)
	}
	if got.Source.Research.MaxQueries != 4 || got.Source.Research.MaxPages != 8 || got.Source.Research.MinSources != 3 || !got.Source.Research.RequireCitations {
		t.Fatalf("research policy was not mapped: %+v", got.Source.Research)
	}
}

func TestBuildGenerateRequest_MapsExplicitAudioMode(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"combined","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "audio-mode-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Audio != capabilityaudio.AudioModeCombinedTimeline {
		t.Fatalf("audio mode = %q, want %q", got.Audio, capabilityaudio.AudioModeCombinedTimeline)
	}
}

// TestBuildGenerateRequest_GenerateTimelineDoesNotImplyAudio certifies the
// semantic separation: output.generate_timeline produces timeline
// metadata/planning only and must not select an audio mode by itself. A
// Drive-only clip workflow can generate a script + canonical timeline
// without staging local binaries or enqueuing a render job.
func TestBuildGenerateRequest_GenerateTimelineDoesNotImplyAudio(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"timeline-only","language":"en","source":{"type":"text","topic":"topic"},"output":{"generate_timeline":true}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "timeline-only-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.GenerateTimeline != true {
		t.Fatalf("GenerateTimeline must be true, got %v", got.GenerateTimeline)
	}
	if got.Audio != capabilityaudio.AudioModeNone {
		t.Fatalf("timeline-only audio mode = %q, want %q", got.Audio, capabilityaudio.AudioModeNone)
	}
}

func TestBuildGenerateRequest_MapsMediaPlan(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		Title:            "media-plan",
		Language:         "en",
		MaxImageOverlays: 75,
		Source:           scriptpkg.SourceSpec{Type: scriptpkg.SourceType("text")},
		MediaPlan: mediadomain.MediaPlanSpec{
			ProviderPolicy: mediadomain.MediaProviderPolicy{
				Artlist:        mediadomain.MediaToggleEnabled,
				InternetImages: mediadomain.MediaToggleEnabled,
			},
			Extraction: mediadomain.MediaExtractionPolicy{Enabled: true, MaxEntitiesPerSegment: 7},
		},
	}}}

	got, err := BuildGenerateRequest(env, "media-plan-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.MediaPlan.ProviderPolicy.Artlist.AsBool() {
		t.Fatal("artlist provider toggle must be mapped from the envelope")
	}
	if !got.MediaPlan.ProviderPolicy.InternetImages.AsBool() {
		t.Fatal("internet_images provider toggle must be mapped from the envelope")
	}
	if got.MediaPlan.Extraction.MaxEntitiesPerSegment != 7 {
		t.Fatalf("extraction limits = %+v, want max entities 7", got.MediaPlan.Extraction)
	}
	if got.MediaPlan.Extraction.EntityImages.MaxImageOverlays != 75 {
		t.Fatalf("entity image budget = %d, want payload ceiling 75", got.MediaPlan.Extraction.EntityImages.MaxImageOverlays)
	}
}

// TestBuildGenerateRequest_CombinedTimelineIsTheOnlyAudioGate certifies that
// audio.mode=COMBINED_TIMELINE compiles a certified final_audio.m4a without
// any video render gate: the audio master is never blocked by render flags.
func TestBuildGenerateRequest_CombinedTimelineIsTheOnlyAudioGate(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"combined","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"generate_timeline":true,"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "audio-mode-no-render")
	if err != nil {
		t.Fatalf("COMBINED_TIMELINE must build: %v", err)
	}
	if got.Audio != capabilityaudio.AudioModeCombinedTimeline {
		t.Fatalf("audio mode = %q, want %q", got.Audio, capabilityaudio.AudioModeCombinedTimeline)
	}
}

// TestBuildGenerateRequest_MapsAudioIntentBlock certifies that the
// editorial audio intent block (mix_policy + background_music +
// sound_effects) reaches the durable GenerateRequest. The wire
// single-object background_music form is normalized to a slice at the
// domain boundary, so the durable request always works with
// []BackgroundMusicIntent.
func TestBuildGenerateRequest_MapsAudioIntentBlock(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"audio-intents","project":"test-project","language":"en",		"source":{"type":"text","topic":"topic"},"random_light_leak_on_clip_start":true,"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE","mix_policy":"voiceover_with_ducked_clip","random_sfx_on_clip_start":true,"random_sfx_on_image_overlay":true,"random_sfx_on_phrase_overlay":true,"background_music":{"asset_id":"music_123","start_ms":0,"end":"video_end","loop":true,"gain_db":-24},"sound_effects":[{"asset_id":"whoosh","scene_id":"scene_2","anchor":"end","offset_ms":-300,"gain_db":-8}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "audio-intents-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.MixPolicy != capabilityaudio.AudioMixPolicy("voiceover_with_ducked_clip") {
		t.Fatalf("mix policy = %q", got.MixPolicy)
	}
	if !got.RandomSFXOnClipStart || !got.RandomSFXOnImageOverlay || !got.RandomSFXOnPhraseOverlay {
		t.Fatalf("random SFX opt-ins were dropped from the payload: clip_start=%t image_overlay=%t phrase_overlay=%t", got.RandomSFXOnClipStart, got.RandomSFXOnImageOverlay, got.RandomSFXOnPhraseOverlay)
	}
	if !got.RandomLightLeakOnClipStart {
		t.Fatal("clip-start light-leak option was dropped from the payload")
	}
	if len(got.BackgroundMusic) != 1 {
		t.Fatalf("BackgroundMusic = %+v, want exactly one entry (single-object wire form must normalize to a slice)", got.BackgroundMusic)
	}
	b := got.BackgroundMusic[0]
	if b.AssetID != "music_123" || !b.Loop || b.GainDB != -24 || !b.End.IsVideoEnd() {
		t.Fatalf("bgm = %+v (end=%+v)", b, b.End)
	}
	if len(got.SoundEffects) != 1 {
		t.Fatalf("SoundEffects = %+v, want exactly one entry", got.SoundEffects)
	}
	s := got.SoundEffects[0]
	if s.AssetID != "whoosh" || s.SceneID != "scene_2" || s.Anchor != scriptpkg.SFXAnchorEnd || s.OffsetMS != -300 || s.GainDB != -8 {
		t.Fatalf("sfx = %+v", s)
	}
}

func TestBuildGenerateRequest_SFXWithoutModeEnablesCombinedTimeline(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"sfx-auto-mix","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"audio":{"sound_effects":[{"asset_id":"whoosh","at_ms":1000}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "sfx-auto-mix")
	if err != nil {
		t.Fatalf("SFX intent without an explicit mode must select the combined timeline: %v", err)
	}
	if got.Audio != capabilityaudio.AudioModeCombinedTimeline || len(got.SoundEffects) != 1 {
		t.Fatalf("audio mode/SFX = %q/%d, want combined timeline/one SFX", got.Audio, len(got.SoundEffects))
	}
}

func TestBuildGenerateRequest_RejectsSFXInExplicitNonCombinedMode(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"sfx-muted","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"audio":{"mode":"NONE","sound_effects":[{"asset_id":"whoosh","at_ms":1000}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildGenerateRequest(&env, "sfx-muted"); err == nil || !strings.Contains(err.Error(), "require audio.mode=COMBINED_TIMELINE") {
		t.Fatalf("explicit NONE with SFX must fail clearly, got %v", err)
	}
}

func TestBuildGenerateRequestCarriesOverlayGroupSFX(t *testing.T) {
	const payload = `{"version":3,"preset":"custom","items":[{"id":"group-sfx","project":"group-sfx","title":"group sfx","language":"en","source":{"type":"text","topic":"test"},"script_params":{"target_words":1,"segments":[{"id":"scene-1","kind":"narration","topic":"test","target_words":1,"min_words":1,"source_text":"Hello."}]},"output":{"voiceover_enabled":"enabled"},"audio":{"mode":"COMBINED_TIMELINE","overlay_group_sfx":{"maps":{"mode":"fixed","asset_id":"map-hit"},"phrases":{"mode":"random","family":"transition"}}}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "group-sfx-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.OverlayGroupSFX["maps"].Mode != "fixed" || got.OverlayGroupSFX["maps"].AssetID != "map-hit" || got.OverlayGroupSFX["phrases"].Family != "transition" {
		t.Fatalf("group SFX config not propagated: %+v", got.OverlayGroupSFX)
	}
}

func TestBuildGenerateRequest_MapsOverlayStartLightLeak(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"leak","project":"leak","language":"it","source":{"type":"text","topic":"topic"},"random_light_leak_on_overlay_start":true}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "overlay-leak-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.RandomLightLeakOnOverlayStart {
		t.Fatal("overlay-start light-leak option was dropped from the payload")
	}
}

// TestBuildGenerateRequest_MapsOverlayEndLightLeak is the exit twin of the
// overlay-start flag: the payload can close each overlay on a light-leak
// transition instead of only opening on one.
func TestBuildGenerateRequest_MapsOverlayEndLightLeak(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"leak-end","project":"leak-end","language":"it","source":{"type":"text","topic":"topic"},"random_light_leak_on_overlay_end":true}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "overlay-leak-end-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.RandomLightLeakOnOverlayEnd {
		t.Fatal("overlay-end light-leak option was dropped from the payload")
	}
}

// TestBuildGenerateRequest_MapsSegmentedBackgroundMusic certifies that
// multiple segmented BGM layers (disjoint windows with end_ms / end)
// survive the builder untouched.
func TestBuildGenerateRequest_MapsSegmentedBackgroundMusic(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"segmented-bgm","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE","background_music":[{"asset_id":"music_intro","start_ms":0,"end_ms":60000,"loop":true},{"asset_id":"music_dark","start_ms":60000,"end":"video_end","loop":true}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "segmented-bgm-key")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.BackgroundMusic) != 2 {
		t.Fatalf("BackgroundMusic = %+v, want two segmented layers", got.BackgroundMusic)
	}
	if got.BackgroundMusic[0].AssetID != "music_intro" || got.BackgroundMusic[0].End == nil || got.BackgroundMusic[0].End.Ms != 60000 {
		t.Fatalf("first layer = %+v (end=%+v)", got.BackgroundMusic[0], got.BackgroundMusic[0].End)
	}
	if got.BackgroundMusic[1].AssetID != "music_dark" || !got.BackgroundMusic[1].End.IsVideoEnd() {
		t.Fatalf("second layer = %+v (end=%+v)", got.BackgroundMusic[1], got.BackgroundMusic[1].End)
	}
}

// TestBuildGenerateRequest_UsesCanonicalAudioIntent certifies that audio
// intent is read from the single item-level audio block.
func TestBuildGenerateRequest_UsesCanonicalAudioIntent(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"canonical","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE","mix_policy":"VOICEOVER_ONLY","background_music":[{"asset_id":"music"}]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "audio-intent-canonical-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.MixPolicy != capabilityaudio.AudioMixPolicy("VOICEOVER_ONLY") {
		t.Fatalf("mix policy = %q, want VOICEOVER_ONLY", got.MixPolicy)
	}
	if len(got.BackgroundMusic) != 1 || got.BackgroundMusic[0].AssetID != "music" {
		t.Fatalf("background_music = %+v", got.BackgroundMusic)
	}
}

// TestBuildGenerateRequest_NoAudioIntentsGetPolicyDefaults certifies the
// Intro V2 background-centralizzato contract: an absent BGM block in
// COMBINED_TIMELINE is filled with the canonical policy default at the single
// ingress (BuildGenerateRequest); mix policy and SFX stay empty (the policy
// never invents a mix and never auto-places SFX).
func TestBuildGenerateRequest_NoAudioIntentsGetPolicyDefaults(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"plain","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "plain-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.MixPolicy != "" || len(got.SoundEffects) != 0 {
		t.Fatalf("mix/sfx must stay empty, got mix=%q sfx=%d", got.MixPolicy, len(got.SoundEffects))
	}
	if len(got.BackgroundMusic) != 1 {
		t.Fatalf("absent BGM in COMBINED_TIMELINE must get the policy default, got bgm=%d", len(got.BackgroundMusic))
	}
}

// TestBuildGenerateRequest_PropagatesVoiceoverTiming certifies that the
// canonical top-level audio.timing policy (mode/boundary/formats) reaches
// GenerateRequest.Timing so the durable runner can enforce the
// required/best-effort fail-closed semantics end-to-end.
func TestBuildGenerateRequest_PropagatesVoiceoverTiming(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"timing","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE","timing":{"mode":"required","boundary":"word","formats":["json","srt","vtt"]}}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "timing-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Timing == nil {
		t.Fatal("audio.timing must map to GenerateRequest.Timing")
	}
	if got.Timing.Mode != capabilityaudio.TimingRequired {
		t.Fatalf("timing mode = %q, want required", got.Timing.Mode)
	}
	if got.Timing.BoundaryMode != capabilityaudio.BoundaryWord {
		t.Fatalf("boundary mode = %q, want word", got.Timing.BoundaryMode)
	}
	if len(got.Timing.Formats) != 3 {
		t.Fatalf("formats = %v, want [json srt vtt]", got.Timing.Formats)
	}
}

func TestBuildGenerateRequest_PropagatesVoiceoverLanguageSelection(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"source-only-voice","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true,"languages":["it","de"]},"audio":{"mode":"CHUNKED_VOICEOVER","voiceover_languages":["en"]}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "voiceover-language-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.VoiceoverLanguages == nil || len(got.VoiceoverLanguages) != 1 || got.VoiceoverLanguages[0] != "en" {
		t.Fatalf("voiceover languages = %v, want explicit source-only selection", got.VoiceoverLanguages)
	}
	if len(got.Languages) != 2 || got.Languages[0] != "it" || got.Languages[1] != "de" {
		t.Fatalf("translation languages = %v, voiceover selection must not narrow translations", got.Languages)
	}
}

// TestBuildGenerateRequest_ResolvesExplicitProject certifies the single
// routing resolution point: GenerateRequest.Project is resolved ONCE from
// the explicit generation input, so no downstream component re-derives it.
func TestBuildGenerateRequest_ResolvesExplicitProject(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"mike-tyson-documentary","project":"project-namespace","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "project-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Project != "project-namespace" {
		t.Fatalf("Project = %q, want %q (resolved once from explicit project)", got.Project, "project-namespace")
	}
}

// TestBuildGenerateRequest_VoiceoverWithoutProjectFailsAtPreflight certifies
// the fail-fast Project gate: a voiceover-producing audio mode with an empty
// Project is rejected at the preflight boundary (BuildGenerateRequest) instead
// of failing at the voiceover phase after the pipeline has already started.
func TestBuildGenerateRequest_VoiceoverWithoutProjectFailsAtPreflight(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode string
	}{
		{"chunked voiceover", "CHUNKED_VOICEOVER"},
		{"combined timeline", "COMBINED_TIMELINE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var env scriptpkg.GenerationEnvelopeV2
			raw := `{"version":3,"items":[{"title":"no-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"` + tc.mode + `"}}]}`
			if err := json.Unmarshal([]byte(raw), &env); err != nil {
				t.Fatal(err)
			}
			_, err := BuildGenerateRequest(&env, "no-project-key")
			if err == nil {
				t.Fatalf("voiceover mode %s with empty Project must fail at preflight", tc.mode)
			}
			if !strings.Contains(err.Error(), "Project is required") {
				t.Fatalf("error should mention Project required, got %q", err.Error())
			}
		})
	}
}

// TestBuildGenerateRequest_WhitespaceProjectFailsAtPreflight certifies that a
// whitespace-only Project is treated as empty (TrimSpace) at the gate.
func TestBuildGenerateRequest_WhitespaceProjectFailsAtPreflight(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"ws-project","project":"   ","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "ws-project-key")
	if err == nil || !strings.Contains(err.Error(), "Project is required") {
		t.Fatalf("whitespace-only Project must fail, got %v", err)
	}
}

// TestBuildGenerateRequest_NoAudioDoesNotRequireProject certifies the gate is
// conditional: a non-voiceover request (no audio mode) must NOT require Project.
func TestBuildGenerateRequest_NoAudioDoesNotRequireProject(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"text-only","language":"en","source":{"type":"text","topic":"topic"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "text-only-key")
	if err != nil {
		t.Fatalf("text-only generation without Project must build: %v", err)
	}
	if got.Project != "" {
		t.Fatalf("Project = %q, want empty for non-voiceover request", got.Project)
	}
}

// TestBuildGenerateRequest_NoTimingStaysNil certifies that an absent timing
// policy stays nil (the pipeline applies the canonical defaults downstream —
// capture is never implicitly mandatory).
func TestBuildGenerateRequest_NoTimingStaysNil(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":3,"items":[{"title":"no-timing","project":"test-project","language":"en","source":{"type":"text","topic":"topic"},"output":{"voiceover_enabled":true},"audio":{"mode":"COMBINED_TIMELINE"}}]}`), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "no-timing-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Timing != nil {
		t.Fatalf("absent timing must stay nil, got %+v", got.Timing)
	}
}

// TestBuildGenerateRequest_FinalPayloadEnablesNLPAndVeloxRender certifies the
// final generation envelope used by the combined test: entity extraction is
// explicitly enabled for the NLP/overlay path, while video reconstruction is
// explicitly enabled on the independent output.render path.
func TestBuildGenerateRequest_FinalPayloadEnablesNLPAndVeloxRender(t *testing.T) {
	const raw = `{
		"version": 3,
		"items": [{
			"id": "michael-jordan-overlay-cert",
			"title": "Michael Jordan overlay certification",
			"language": "en",
			"source": {"type": "text", "source_text": "Michael Jordan worked with Nike in Chicago."},
			"output": {
				"extract_entities": true,
				"render": {
					"enabled": true,
					"watermark": {"enabled": true, "asset_id": "wm-cert"},
					"subtitles": {"enabled": true, "mode": "burn", "style_id": "shorts-v1"}
				}
			}
		}]
	}`

	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("decode final payload: %v", err)
	}
	if len(env.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(env.Items))
	}
	item := env.Items[0]
	if item.Output.ExtractEntities != scriptpkg.ToggleEnabled {
		t.Fatalf("output.extract_entities = %q, want enabled after boolean true decode", item.Output.ExtractEntities)
	}
	if !item.Output.Render.Enabled {
		t.Fatal("output.render.enabled must be true in the final payload")
	}

	got, err := BuildGenerateRequest(&env, "michael-jordan-overlay-cert-key")
	if err != nil {
		t.Fatalf("build final payload: %v", err)
	}
	if got.ExtractEntities != scriptpkg.ToggleEnabled || got.EntityExtractionDisabled() {
		t.Fatalf("NLP path lost extract_entities=true: %q", got.ExtractEntities)
	}
	if !got.Render.Enabled {
		t.Fatalf("VeloxEditing path lost output.render.enabled=true: %+v", got.Render)
	}
	if got.Render.Watermark == nil || !got.Render.Watermark.Enabled || got.Render.Watermark.AssetID != "wm-cert" {
		t.Fatalf("render watermark contract not propagated: %+v", got.Render.Watermark)
	}
	if got.Render.Subtitles == nil || !got.Render.Subtitles.Enabled || got.Render.Subtitles.Mode != "burn" {
		t.Fatalf("render subtitles contract not propagated: %+v", got.Render.Subtitles)
	}
}

func TestBuildGenerateRequest_ConnectsOutputDriveFolderToRender(t *testing.T) {
	const raw = `{
		"version": 3,
		"items": [{
			"title": "Mike Tyson overlay",
			"language": "it",
			"source": {"type": "text", "topic": "Mike Tyson"},
			"output": {
				"drive_folder_id": "drive-root",
				"render": {"enabled": true}
			}
		}]
	}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "drive-routing-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.Render.DriveFolderID != "drive-root" {
		t.Fatalf("render drive folder = %q, want drive-root", got.Render.DriveFolderID)
	}
	if !strings.HasPrefix(got.Render.DriveSubfolderName, "Mike Tyson overlay-") {
		t.Fatalf("render subfolder = %q, want title-derived run-scoped folder", got.Render.DriveSubfolderName)
	}
}

func TestBuildGenerateRequest_OneSourceFansOutLanguages(t *testing.T) {
	const raw = `{
		"version": 3,
		"items": [{
			"id": "multilingual-source-once",
			"title": "multilingual overlay",
			"language": "en",
			"source": {"type": "text", "topic": "controlled source", "source_text": "One source text is generated once."},
			"output": {"languages": ["it", "es", "en"], "extract_entities": true},
			"media_plan": {"mode": "auto", "extraction": {"enabled": true}}
		}]
	}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "multilingual-source-once-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceLanguage != "en" {
		t.Fatalf("source language = %q, want en", got.SourceLanguage)
	}
	if len(got.Languages) != 3 || got.Languages[0] != "it" || got.Languages[1] != "es" || got.Languages[2] != "en" {
		t.Fatalf("target languages = %#v, want [it es en]", got.Languages)
	}
	if got.ExtractEntities != scriptpkg.ToggleEnabled {
		t.Fatalf("entity extraction was lost at the durable request boundary: %q", got.ExtractEntities)
	}
}

// TestBuildGenerateRequest_RejectsTranslationProviderWithoutTarget is the R108
// regression gate: language=it + output.languages=[it] + an explicit translator
// delivered source text tagged as Italian and still reached SUCCEEDED. A
// configured translator with no differing target is now rejected at submit.
func TestBuildGenerateRequest_RejectsTranslationProviderWithoutTarget(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"r108","language":"it","translation":{"provider":"argos"},"source":{"type":"text","topic":"topic"},"output":{"languages":["it"]}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "r108-key")
	if err == nil || !strings.Contains(err.Error(), "no target different from source") {
		t.Fatalf("source-only payload with a translator must fail closed, got %v", err)
	}
}

func TestBuildGenerateRequest_AcceptsTranslationProviderWithTarget(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"r109","language":"en","translation":{"provider":"argos"},"source":{"type":"text","topic":"topic"},"output":{"languages":["it"]}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "r109-key")
	if err != nil {
		t.Fatalf("explicit en->it translation must build: %v", err)
	}
	if got.SourceLanguage != "en" || len(got.Languages) != 1 || got.Languages[0] != "it" {
		t.Fatalf("translation contract = source %q targets %v", got.SourceLanguage, got.Languages)
	}
}

// TestBuildGenerateRequest_DefaultsEntityImageMotionPool closes the R103
// gap at the request boundary: the Rust planner rejects an admitted entity
// image when canvas.entity_image_motions is empty, but an omitted pool means
// automatic rotation. The builder now resolves the certified pool once.
func TestBuildGenerateRequest_DefaultsEntityImageMotionPool(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"entity-pool","language":"en","source":{"type":"text","topic":"topic"},"media_plan":{"extraction":{"entity_images":{"enabled":true}}}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "entity-pool-key")
	if err != nil {
		t.Fatal(err)
	}
	want := capabilityoverlay.CertifiedEntityImageMotions()
	if len(want) == 0 || len(got.EntityImageMotions) != len(want) {
		t.Fatalf("entity_image_motions = %d, want the certified %d-entry pool", len(got.EntityImageMotions), len(want))
	}
	wantCaptions := capabilityoverlay.CertifiedEntityCaptionMotions()
	if len(wantCaptions) == 0 || len(got.EntityCaptionMotions) != len(wantCaptions) {
		t.Fatalf("entity_caption_motions = %d, want the certified %d-entry pool", len(got.EntityCaptionMotions), len(wantCaptions))
	}
}

// TestBuildGenerateRequest_DefaultsMotionSeedToTheJobIdentity closes the
// runtime repetition gap: a payload that omits motion_seed used to inherit a
// seed derived only from plan/video/project, so every new run of the same job
// replayed the same animation prefix. The idempotency key is unique per new
// submission and stable across retries, which is exactly the required
// semantics; an explicit motion_seed still wins.
func TestBuildGenerateRequest_DefaultsMotionSeedToTheJobIdentity(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"motion-seed","language":"en","source":{"type":"text","topic":"topic"}}]}`
	build := func(key string) string {
		t.Helper()
		var env scriptpkg.GenerationEnvelopeV2
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			t.Fatal(err)
		}
		got, err := BuildGenerateRequest(&env, key)
		if err != nil {
			t.Fatal(err)
		}
		return got.MotionSeed
	}
	first, retry, second := build("job-a"), build("job-a"), build("job-b")
	if first != "job-a" || retry != first {
		t.Fatalf("same job must reuse its seed: first=%q retry=%q", first, retry)
	}
	if first == second {
		t.Fatalf("different jobs must not share a seed: both = %q", first)
	}
}

func TestBuildGenerateRequest_PreservesExplicitMotionSeed(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"motion-seed","language":"en","motion_seed":"pinned-seed","source":{"type":"text","topic":"topic"}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "job-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.MotionSeed != "pinned-seed" {
		t.Fatalf("explicit motion_seed was rewritten to %q", got.MotionSeed)
	}
}

func TestBuildGenerateRequest_DefaultDriveSubfolderIsRunScoped(t *testing.T) {
	build := func(key string) string {
		t.Helper()
		const raw = `{"version":3,"items":[{"title":"Same title","language":"en","source":{"type":"text","topic":"Same topic"},"output":{"render":{"enabled":true}}}]}`
		var env scriptpkg.GenerationEnvelopeV2
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			t.Fatal(err)
		}
		got, err := BuildGenerateRequest(&env, key)
		if err != nil {
			t.Fatal(err)
		}
		return got.Render.DriveSubfolderName
	}
	first, retry, second := build("run-a"), build("run-a"), build("run-b")
	if first != retry {
		t.Fatalf("same idempotency key must reuse its folder: %q vs %q", first, retry)
	}
	if first == second {
		t.Fatalf("different runs must not share a folder: both = %q", first)
	}
	if !strings.HasPrefix(first, "Same title-") {
		t.Fatalf("default folder = %q, want title-derived run-scoped folder", first)
	}
}

func TestBuildGenerateRequest_PreservesExplicitDriveSubfolder(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"t","language":"en","source":{"type":"text","topic":"topic"},"output":{"render":{"enabled":true,"drive_subfolder_name":"operator-folder"}}}]}`
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "run-c")
	if err != nil {
		t.Fatal(err)
	}
	if got.Render.DriveSubfolderName != "operator-folder" {
		t.Fatalf("explicit folder was rewritten to %q", got.Render.DriveSubfolderName)
	}
}

const publishingBuilderItem = `{"title":"La storia di Roma","language":"it","source":{"type":"text","topic":"topic"}}`

// The publishing selection belongs to the run (one composite, one delivery per
// destination), so it must reach the durable request intact and by value.
func TestBuildGenerateRequestPropagatesPublishingIntent(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	raw := `{"version":3,"final_job":true,
		"publishing_targets":[{"workspace_id":5,"platform":"youtube","channel_name":"Storie Italiane"},{"destination_id":"extdst_documentari"}],
		"publication_metadata":{"title":"La storia di Roma","description":"Documentario","privacy_status":"public","tags":["storia","roma"]},
		"items":[` + publishingBuilderItem + `]}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenerateRequest(&env, "publishing-run")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.PublishingTargets) != 2 {
		t.Fatalf("publishing targets = %+v", got.PublishingTargets)
	}
	if got.PublishingTargets[0].ChannelName != "Storie Italiane" || got.PublishingTargets[1].DestinationID != "extdst_documentari" {
		t.Fatalf("publishing targets = %+v, want payload order preserved", got.PublishingTargets)
	}
	if got.PublicationMetadata == nil || got.PublicationMetadata.PrivacyStatus != "public" || len(got.PublicationMetadata.Tags) != 2 {
		t.Fatalf("publication metadata = %+v", got.PublicationMetadata)
	}

	got.PublishingTargets[0].ChannelName = "mutated"
	got.PublicationMetadata.Tags[0] = "mutated"
	if env.PublishingTargets[0].ChannelName != "Storie Italiane" {
		t.Fatal("runtime request aliases the envelope publishing targets")
	}
	if env.PublicationMetadata.Tags[0] != "storia" {
		t.Fatal("runtime request aliases the envelope publication metadata")
	}
}

// A target without final_job describes a composite nobody renders: the Master
// owns the final video, so the local lane would never produce a file to publish.
func TestBuildGenerateRequestRejectsPublishingTargetWithoutFinalJob(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	raw := `{"version":3,"publishing_targets":[{"destination_id":"extdst_x"}],"items":[` + publishingBuilderItem + `]}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "no-final-job")
	if err == nil || !strings.Contains(err.Error(), "requires final_job=true") {
		t.Fatalf("error = %v, want the final_job requirement", err)
	}
}

// One destination is delivered once. Both the opaque id and the human
// selection must be deduplicated, because either one names one channel.
func TestBuildGenerateRequestRejectsDuplicatePublishingTargets(t *testing.T) {
	for name, targets := range map[string]string{
		"same destination": `[{"destination_id":"extdst_x"},{"destination_id":" EXTDST_X "}]`,
		"same channel":     `[{"workspace_id":5,"platform":"youtube","channel_name":"Storie"},{"workspace_id":5,"channel_name":"storie"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			var env scriptpkg.GenerationEnvelopeV2
			raw := `{"version":3,"final_job":true,"publishing_targets":` + targets + `,"items":[` + publishingBuilderItem + `]}`
			if err := json.Unmarshal([]byte(raw), &env); err != nil {
				t.Fatal(err)
			}
			_, err := BuildGenerateRequest(&env, "duplicates")
			if err == nil || !strings.Contains(err.Error(), "duplicates") {
				t.Fatalf("error = %v, want the duplicate rule", err)
			}
		})
	}
}

func TestBuildGenerateRequestRejectsUnlocatablePublishingTarget(t *testing.T) {
	for name, targets := range map[string]string{
		"nothing":        `[{}]`,
		"name only":      `[{"channel_name":"Storie Italiane"}]`,
		"workspace only": `[{"workspace_id":5}]`,
		"zero workspace": `[{"workspace_id":0,"channel_name":"Storie Italiane"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			var env scriptpkg.GenerationEnvelopeV2
			raw := `{"version":3,"final_job":true,"publishing_targets":` + targets + `,"items":[` + publishingBuilderItem + `]}`
			if err := json.Unmarshal([]byte(raw), &env); err != nil {
				t.Fatal(err)
			}
			if _, err := BuildGenerateRequest(&env, "unlocatable"); err == nil {
				t.Fatal("a target with no destination and no resolvable selection was accepted")
			}
		})
	}
}

func TestBuildGenerateRequestRejectsUnsupportedPublishingPlatform(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	raw := `{"version":3,"final_job":true,"publishing_targets":[{"workspace_id":5,"platform":"tiktok","channel_name":"Storie"}],"items":[` + publishingBuilderItem + `]}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "platform")
	if err == nil || !strings.Contains(err.Error(), "not served by the publishing catalog") {
		t.Fatalf("error = %v, want the platform rule", err)
	}
}

// The provider's limits are enforced here, before a render is paid for.
func TestBuildGenerateRequestRejectsInvalidPublicationMetadata(t *testing.T) {
	cases := map[string]struct{ metadata, want string }{
		"privacy_status": {`{"title":"t","privacy_status":"secret"}`, "privacy_status must be one of"},
		"title":          {`{"title":"` + strings.Repeat("a", 101) + `"}`, "at most 100 characters"},
		"description":    {`{"title":"t","description":"` + strings.Repeat("a", 5001) + `"}`, "at most 5000 characters"},
		"tags":           {`{"title":"t","tags":["` + strings.Repeat("a", 501) + `"]}`, "at most 500 characters"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var env scriptpkg.GenerationEnvelopeV2
			raw := `{"version":3,"final_job":true,"publishing_targets":[{"destination_id":"extdst_x"}],"publication_metadata":` + tc.metadata + `,"items":[` + publishingBuilderItem + `]}`
			if err := json.Unmarshal([]byte(raw), &env); err != nil {
				t.Fatal(err)
			}
			_, err := BuildGenerateRequest(&env, "metadata")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

// Metadata without a destination is a mistake, not a harmless extra: it would
// describe a publication the run never asked for.
func TestBuildGenerateRequestRejectsMetadataWithoutTargets(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	raw := `{"version":3,"final_job":true,"publication_metadata":{"title":"t"},"items":[` + publishingBuilderItem + `]}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "orphan-metadata")
	if err == nil || !strings.Contains(err.Error(), "requires at least one publishing_target") {
		t.Fatalf("error = %v, want the orphan metadata rule", err)
	}
}

// YouTube rejects a titleless upload only after the render completed, so a run
// with neither a metadata title nor its own title cannot publish.
func TestBuildGenerateRequestRequiresATitleWhenPublishing(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	raw := `{"version":3,"final_job":true,"publishing_targets":[{"destination_id":"extdst_x"}],
		"items":[{"language":"it","source":{"type":"text","topic":"topic"}}]}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	_, err := BuildGenerateRequest(&env, "no-title")
	if err == nil || !strings.Contains(err.Error(), "publication_metadata.title") {
		t.Fatalf("error = %v, want the title requirement", err)
	}
}
