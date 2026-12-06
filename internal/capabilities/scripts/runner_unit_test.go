// Package scriptgeneration — runner_unit_test.go covers pure helper-level tests.
package scriptgeneration

import (
	"errors"
	"fmt"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/assert"
)

func TestMaterializeGeneratedScenes_PreservesExplicitThreeSceneTopology(t *testing.T) {
	text := "Aerial drone footage follows a coastal highway.\n\nA barista pours milk into espresso and creates latte art.\n\nA trail runner climbs a mountain ridge at sunrise."
	req := GenerateRequest{
		Source:         Source{SourceText: text},
		SourceLanguage: "en",
		ScriptParams:   scriptpkg.ScriptSpec{SegmentWords: 60, Segments: []scriptpkg.ScriptSegment{{ID: "coastal-road"}, {ID: "latte-art"}, {ID: "trail-runner"}}},
	}
	got := materializeGeneratedScenes(req, []Scene{{ID: "scene-0", Index: 0, Text: map[Language]string{"en": text}}})

	if len(got) != 3 {
		t.Fatalf("materialized scenes = %d, want 3", len(got))
	}
	for i, scene := range got {
		wantID := []string{"coastal-road", "latte-art", "trail-runner"}[i]
		if scene.ID != wantID || scene.Index != i {
			t.Fatalf("scene %d identity = (%q,%d), want (%s,%d)", i, scene.ID, scene.Index, wantID, i)
		}
	}
	if got[0].Text["en"] == got[1].Text["en"] || got[1].Text["en"] == got[2].Text["en"] {
		t.Fatal("materialization collapsed distinct scene text")
	}
	assert.Contains(t, got[0].Text["en"], "coastal highway")
	assert.Contains(t, got[1].Text["en"], "latte art")
	assert.Contains(t, got[2].Text["en"], "mountain ridge")
}

func TestDeriveErrorCode(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		stage    Stage
		wantCode string
	}{
		{"nil error", nil, StageGeneratingSceneText, "GENERATING_SCENE_TEXT_FAILED"},
		{"timeout error", errors.New("context deadline exceeded"), StageTranslatingScenes, "PROVIDER_TIMEOUT"},
		{"unavailable provider", errors.New("connection refused"), StageGeneratingVoiceovers, "PROVIDER_UNAVAILABLE"},
		// A local miss is NOT a provider outage. Before this pin the phrase
		// "not found" was in the PROVIDER_UNAVAILABLE heuristic, so a missing
		// run row or artifact was reported as an infrastructure incident and a
		// retry bot waited out a provider cooldown for a condition no provider
		// can cure.
		{"local not-found is not a provider outage", errors.New("load run run-42: not found"), StageGeneratingVoiceovers, "GENERATING_VOICEOVERS_FAILED"},
		{"empty result", errors.New("generate scene text returned zero scenes"), StageGeneratingSceneText, "EMPTY_RESULT"},
		{"text generation failed", fmt.Errorf("generate scene text failed: %w", errors.New("ollama error")), StageGeneratingSceneText, "TEXT_GENERATION_FAILED"},
		{"translation failed", errors.New("translate scene scene-2 to es failed: model returned gibberish"), StageTranslatingScenes, "TRANSLATION_FAILED"},
		{"voiceover failed", errors.New("voiceover generation for scene scene-1 lang en failed: TTS error"), StageGeneratingVoiceovers, "VOICEOVER_FAILED"},
		{"document failed", errors.New("upsert document for language es failed: document content rejected"), StagePublishingDocuments, "DOCUMENT_FAILED"},
		{"generic fallback", errors.New("something unexpected happened"), StagePublishingDocuments, "PUBLISHING_DOCUMENTS_FAILED"},
		{"incomplete render set", errors.New("INCOMPLETE_RENDER_SET: expected=20 successful=19 failed=1"), StagePublishingDocuments, "INCOMPLETE_RENDER_SET"},
		// The certification verdict is classified BEFORE the generic heuristics:
		// without its own case, the "render" substring inside the message routed
		// the most actionable editorial failure to ENQUEUE_FAILED (observed on the
		// 2026-10-05 burst: 62 terminal runs whose IMAGE FANOUT root cause was
		// invisible in the error_code column).
		{"semantic certification failure", errors.New("vidrush semantic certification failed: CERTIFIED=false (IMAGE FANOUT: images available = 1, expected at least 2)"), StageGeneratingSceneText, "SEMANTIC_CERTIFICATION_FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantCode, deriveErrorCode(tt.err, tt.stage))
		})
	}
}

func TestBindExplicitClipSceneTextPreservesGeneratedNarration(t *testing.T) {
	req := GenerateRequest{Source: Source{Type: SourceClips, ClipIDs: []string{"c1", "c2"}, SourceText: "SCENE 1: source fact one\nSCENE 2: source fact two"}, SourceLanguage: "en"}
	scenes := []Scene{{Text: map[Language]string{"en": "A new funny line"}}, {Text: map[Language]string{"en": "Another new funny line"}}}
	bindExplicitClipSceneText(req, scenes)
	assert.Equal(t, "A new funny line", scenes[0].Text["en"])
	assert.Equal(t, "Another new funny line", scenes[1].Text["en"])
}

func TestApplyDurableStockBindingsPreservesMixedClipOwnership(t *testing.T) {
	req := GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		StockBindings: []scriptpkg.StockBindingInput{{
			Index: 0, SceneID: "scene-0", FolderID: "folder-1",
			FolderLink: "https://drive.google.com/drive/folders/folder-1", StartMs: 0, EndMs: 5000,
		}},
	}
	scenes := []Scene{
		{ID: "scene-intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia},
		{ID: "scene-0", Clip: &ClipReference{ID: "clip-0"}},
	}
	if err := applyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("apply durable stock bindings: %v", err)
	}
	if scenes[1].Clip == nil || scenes[1].Clip.ID != "clip-0" {
		t.Fatalf("mixed binding lost clip: %#v", scenes[1].Clip)
	}
	if scenes[1].Stock == nil || scenes[1].Stock.FolderID != "folder-1" {
		t.Fatalf("mixed binding missing stock: %#v", scenes[1].Stock)
	}
	if scenes[1].DurationMS != 5000 || scenes[1].DurationUS != 5_000_000 {
		t.Fatalf("stock editorial duration = %dms/%dus, want 5000ms/5000000us", scenes[1].DurationMS, scenes[1].DurationUS)
	}
	if scenes[0].Stock != nil {
		t.Fatal("fixed intro must not receive a body stock binding")
	}
}

// ORCH-07: the streaming path binds a scene before the SceneTextReady
// coordinator can observe it. This test pins the single-scene projection and
// its body index space, including the fixed-media exclusion.
func TestApplyDurableStockBindingToSceneProjectsBeforeCoordinator(t *testing.T) {
	req := GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		StockBindings: []scriptpkg.StockBindingInput{{
			Index: 1, FolderID: "folder-2", StartMs: 1000, EndMs: 4000,
		}},
	}
	intro := Scene{ID: "intro", ExecutionMode: scriptpkg.SceneExecutionFixedMedia}
	body0 := Scene{ID: "scene-0"}
	body1 := Scene{ID: "scene-1"}
	for _, call := range []struct {
		scene   *Scene
		ordinal int
	}{
		{&intro, 0}, {&body0, 0}, {&body1, 1},
	} {
		if err := applyDurableStockBindingToScene(req, call.scene, call.ordinal); err != nil {
			t.Fatalf("apply durable stock binding to scene %q: %v", call.scene.ID, err)
		}
	}
	if intro.Stock != nil {
		t.Fatal("fixed media must never receive a body stock binding")
	}
	if body0.Stock != nil {
		t.Fatalf("body ordinal 0 must not match binding index 1: %#v", body0.Stock)
	}
	if body1.Stock == nil || body1.Stock.FolderID != "folder-2" {
		t.Fatalf("body ordinal 1 must carry the stock binding: %#v", body1.Stock)
	}
	if body1.DurationMS != 3000 || body1.DurationUS != 3_000_000 {
		t.Fatalf("stock window = %dms/%dus, want 3000ms/3000000us", body1.DurationMS, body1.DurationUS)
	}
}

func TestApplyDurableStockBindingsSkipsOverlayOnlyRuns(t *testing.T) {
	req := GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		Render:    scriptpkg.VideoRenderSpec{OverlaysOnly: true},
		StockBindings: []scriptpkg.StockBindingInput{{
			Index: 0, SceneID: "scene-0", FolderID: "folder-1", StartMs: 0, EndMs: 5000,
		}},
	}
	scenes := []Scene{{ID: "scene-0"}}
	if err := applyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("overlay-only run must not fail stock binding: %v", err)
	}
	if scenes[0].Stock != nil {
		t.Fatalf("overlay-only run must not bind scene stock: %#v", scenes[0].Stock)
	}
	if scenes[0].DurationMS != 0 || scenes[0].DurationUS != 0 {
		t.Fatalf("overlay-only run must not adopt the stock window as duration: %dms/%dus", scenes[0].DurationMS, scenes[0].DurationUS)
	}
}

func TestContainsAny(t *testing.T) {
	assert.True(t, containsAny("hello world", "world"))
	assert.True(t, containsAny("timeout error", "timeout", "deadline"))
	assert.False(t, containsAny("hello world", "foo"))
	assert.False(t, containsAny("", "foo"))
}
