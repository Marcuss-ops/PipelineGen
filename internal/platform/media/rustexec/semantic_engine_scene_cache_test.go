package rustexec

import (
	"context"
	"encoding/json"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	semantic "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

// semanticFixtureWithEditorial adds the extractive section the unified batch
// requires; the base fixture is scoped to semantic extraction only.
func semanticFixtureWithEditorial(t *testing.T, sceneCount int) []byte {
	t.Helper()
	var response map[string]any
	if err := json.Unmarshal(semanticFixtureWithScenes(t, sceneCount), &response); err != nil {
		t.Fatal(err)
	}
	manifest, ok := response["manifest"].(map[string]any)
	if !ok {
		t.Fatal("fixture manifest is not an object")
	}
	manifest["editorial"] = map[string]any{
		"summary":          "Grounded summary.",
		"bullet_points":    []any{},
		"heavy_sentences":  []any{},
		"chapter_manifest": map[string]any{"schema_version": "chapter_manifest.v1", "chapters": []any{}},
		"scene_highlights": []any{},
		"timings":          map[string]any{},
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Ticket 02: the unified analyze_script pass already extracted every scene.
// The later SceneIR extraction must consume that run-scoped result instead of
// invoking the semantic worker (or visualner) a second time for the same text.
func TestWholeScriptAnalysisFeedsExtractionFromTheRunCache(t *testing.T) {
	batchRunner := &semanticRunner{output: semanticFixtureWithEditorial(t, 2)}
	adapter, err := NewSemanticEngineAdapter(executorForSemantic(batchRunner))
	if err != nil {
		t.Fatal(err)
	}
	ctx := semantic.WithSceneEntityCache(context.Background())
	transcript := semanticSceneOne + "\n\n" + semanticSceneTwo
	scenes := []scriptpkg.SceneAnalysisInput{
		{SceneID: "scene_01", Text: semanticSceneOne},
		{SceneID: "scene_02", Text: semanticSceneTwo},
	}
	if _, _, err := adapter.AnalyzeSemanticEditorial(ctx, transcript, "en", scenes, nil); err != nil {
		t.Fatalf("whole-script analysis: %v", err)
	}

	semanticExtractRunner := &semanticRunner{output: []byte(`{"ok":false}`)}
	semanticExtract, _ := NewSemanticEngineAdapter(executorForSemantic(semanticExtractRunner))
	entities, err := semanticExtract.Extract(ctx, "en", semanticSceneOne, 3)
	if err != nil {
		t.Fatalf("cached semantic extraction: %v", err)
	}
	if len(entities) != 1 || entities[0].Text != "Marco Rossi" || entities[0].Role != "named_entity" {
		t.Fatalf("cached entities = %+v, want the linked Marco Rossi", entities)
	}
	if semanticExtractRunner.calls != 0 {
		t.Fatalf("semantic worker calls = %d, want 0 on a run-cache hit", semanticExtractRunner.calls)
	}

	visualRunner := &semanticRunner{output: []byte(`{"entities":[]}`)}
	visual := &VisualNERAdapter{executor: executorForSemantic(visualRunner)}
	visualEntities, err := visual.Extract(ctx, "en", semanticSceneOne, 3)
	if err != nil {
		t.Fatalf("cached visualner extraction: %v", err)
	}
	if len(visualEntities) != 1 || visualEntities[0].Text != "Marco Rossi" {
		t.Fatalf("visualner cached entities = %+v", visualEntities)
	}
	if visualRunner.calls != 0 {
		t.Fatalf("visualner calls = %d, want 0 on a run-cache hit", visualRunner.calls)
	}
	if batchRunner.calls != 1 {
		t.Fatalf("whole-script worker calls = %d, want exactly 1", batchRunner.calls)
	}
}

// An empty cache entry must not suppress the per-scene extraction. This is
// the silent failure that made every scene of a run entity-free: the
// whole-script projection was empty, the cache stored it, and Extract served
// it as an authoritative hit.
func TestEmptySceneCacheEntryDoesNotSuppressExtraction(t *testing.T) {
	ctx := semantic.WithSceneEntityCache(context.Background())
	semantic.SceneEntityCacheFromContext(ctx).Put("en", semanticSceneOne, nil)

	runner := &semanticRunner{output: semanticExtractionFixture(t)}
	adapter, err := NewSemanticEngineAdapter(executorForSemantic(runner))
	if err != nil {
		t.Fatal(err)
	}
	entities, err := adapter.Extract(ctx, "en", semanticSceneOne, 3)
	if err != nil {
		t.Fatalf("extraction with an empty cache entry: %v", err)
	}
	if len(entities) == 0 {
		t.Fatal("empty cache entry suppressed the per-scene extraction")
	}
	if runner.calls != 1 {
		t.Fatalf("semantic worker calls = %d, want 1 after an empty cache hit", runner.calls)
	}
}

// The writer must not publish an empty projection either: the reader cannot
// distinguish it from a lost projection, and the next run would pay a second
// extraction anyway.
func TestCacheSemanticSceneEntitiesSkipsEmptyProjection(t *testing.T) {
	ctx := semantic.WithSceneEntityCache(context.Background())
	result := &semantic.ScriptSemanticResult{Scenes: map[string]*semantic.SemanticCandidateBundle{
		"scene_01": {},
	}}
	cacheSemanticSceneEntities(ctx, "en", []scriptpkg.SceneAnalysisInput{{SceneID: "scene_01", Text: "no entities here"}}, result)
	if entities, ok := semantic.SceneEntityCacheFromContext(ctx).Get("en", "no entities here"); ok {
		t.Fatalf("empty projection was cached: %+v", entities)
	}
}

// A cache hit must not leak into a later run that happens to contain the same
// sentence: the cache is run-scoped, and a fresh context performs the
// extraction call again.
func TestSceneCacheIsScopedToTheRunContext(t *testing.T) {
	batchRunner := &semanticRunner{output: semanticFixtureWithEditorial(t, 1)}
	adapter, err := NewSemanticEngineAdapter(executorForSemantic(batchRunner))
	if err != nil {
		t.Fatal(err)
	}
	ctx := semantic.WithSceneEntityCache(context.Background())
	if _, _, err := adapter.AnalyzeSemanticEditorial(ctx, semanticSceneOne, "en", []scriptpkg.SceneAnalysisInput{{SceneID: "scene_01", Text: semanticSceneOne}}, nil); err != nil {
		t.Fatalf("whole-script analysis: %v", err)
	}

	freshRunner := &semanticRunner{output: []byte(`{"entities":[]}`)}
	visual := &VisualNERAdapter{executor: executorForSemantic(freshRunner)}
	if _, err := visual.Extract(context.Background(), "en", semanticSceneOne, 3); err != nil {
		t.Fatalf("fresh-context extraction: %v", err)
	}
	if freshRunner.calls != 1 {
		t.Fatalf("fresh-context worker calls = %d, want 1", freshRunner.calls)
	}
}
