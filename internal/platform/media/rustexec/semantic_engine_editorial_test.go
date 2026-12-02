package rustexec

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	coreasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	semantic "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

type semanticEditorialRunner struct {
	transcript string
	manifest   []byte
	operations []string
}

func (r *semanticEditorialRunner) Run(_ context.Context, _ string, input []byte, _ int64) ([]byte, []byte, error) {
	var request struct {
		Operation string `json:"operation"`
	}
	if err := json.Unmarshal(input, &request); err != nil {
		return nil, nil, err
	}
	r.operations = append(r.operations, request.Operation)
	if request.Operation == "analyze_script" {
		return r.manifest, nil, nil
	}
	if request.Operation != "split_sentences" {
		return nil, nil, fmt.Errorf("unexpected operation %q", request.Operation)
	}
	var split struct {
		OK        bool `json:"ok"`
		Sentences []struct {
			Text      string `json:"text"`
			StartByte int    `json:"start_byte"`
			EndByte   int    `json:"end_byte"`
		} `json:"sentences"`
	}
	for _, sentence := range []string{
		"Marco Rossi founded the studio.",
		"Revenue grew 25% against 18% in 2024.",
		"The hearing was on 15 March 2008.",
	} {
		start := strings.Index(r.transcript, sentence)
		if start < 0 {
			return nil, nil, fmt.Errorf("split fixture sentence %q not present", sentence)
		}
		split.Sentences = append(split.Sentences, struct {
			Text      string `json:"text"`
			StartByte int    `json:"start_byte"`
			EndByte   int    `json:"end_byte"`
		}{Text: sentence, StartByte: start, EndByte: start + len(sentence)})
	}
	split.OK = true
	body, err := json.Marshal(split)
	return body, nil, err
}

func TestSemanticEngineEditorialUsesOneManifestRequestAndPreservesProducts(t *testing.T) {
	transcript := semanticSceneOne + "\n\n" + semanticSceneTwo
	startTwo := len(semanticSceneOne) + 2
	endOne := len(semanticSceneOne)
	endTwo := startTwo + len(semanticSceneTwo)
	scenes := []scriptpkg.SceneAnalysisInput{
		{SceneID: "scene_01", Text: semanticSceneOne, StartByte: ptrInt(0), EndByte: &endOne},
		{SceneID: "scene_02", Text: semanticSceneTwo, StartByte: &startTwo, EndByte: &endTwo},
	}

	editorial := `"editorial":{"summary":"Grounded summary.","bullet_points":[{"text":"Marco Rossi founded the studio.","sentence_index":0,"start":1.5,"end":3.5}],"heavy_sentences":[{"index":0,"text":"Marco Rossi founded the studio.","importance":0.9,"centrality":0.8,"novelty":0.7}],"chapter_manifest":{"schema_version":"chapter_manifest.v1","chapters":[]},"scene_highlights":[],"timings":{"split_ms":1,"embedding_ms":0,"similarity_ms":2,"ranking_ms":3,"summary_ms":1,"bullet_ms":1,"total_ms":8}},`
	fixture := strings.Replace(semanticFixture, `"scenes": [`, editorial+`"scenes": [`, 1)
	runner := &semanticRunner{output: []byte(fixture)}
	executor := &Executor{runner: runner, outputLimit: 64 * 1024, binaryPath: "semantic-engine"}
	adapter, err := NewSemanticEngineAdapter(executor)
	if err != nil {
		t.Fatal(err)
	}
	semanticScript, result, err := adapter.AnalyzeSemanticEditorial(context.Background(), transcript, "en", scenes, nil)
	if err != nil {
		t.Fatalf("combined semantic/editorial request failed: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("worker calls=%d, want one analyze_script request", runner.calls)
	}
	if len(semanticScript.Scenes) != 2 || result.Summary != "Grounded summary." || len(result.BulletPoints) != 1 || result.BulletPoints[0] != "Marco Rossi founded the studio." {
		t.Fatalf("combined result lost semantic or editorial products: bundles=%d result=%+v", len(semanticScript.Scenes), result)
	}
	if !result.SceneHighlightsCertified || result.Timings.TotalMS != 8 || result.ChapterManifest.SchemaVersion != "chapter_manifest.v1" {
		t.Fatalf("editorial metadata was not preserved: %+v", result)
	}
	if len(result.BulletDetails) != 1 || result.BulletDetails[0].SentenceIndex != 0 || result.BulletDetails[0].StartSec == nil || *result.BulletDetails[0].StartSec != 1.5 || result.BulletDetails[0].EndSec == nil || *result.BulletDetails[0].EndSec != 3.5 || result.HeavySentences[0].Centrality != 0.8 || result.HeavySentences[0].Novelty != 0.7 {
		t.Fatalf("editorial sentence metadata was lost: %+v", result)
	}
	var request semanticEngineRequest
	if err := json.Unmarshal(runner.input, &request); err != nil {
		t.Fatal(err)
	}
	if request.Operation != "analyze_script" || request.Editorial == nil || len(request.Editorial.Scenes) != 2 {
		t.Fatalf("request did not carry the editorial contract: %+v", request)
	}
	if request.Editorial.Request["lexical_only"] != true || request.Editorial.Request["transcript"] != transcript {
		t.Fatalf("editorial lexical fallback inputs differ from current worker contract: %+v", request.Editorial.Request)
	}
}

func TestSemanticEngineEditorialPreservesE5PassagesAndStillAnalyzesOnce(t *testing.T) {
	transcript := semanticSceneOne + "\n\n" + semanticSceneTwo
	startTwo := len(semanticSceneOne) + 2
	endOne := len(semanticSceneOne)
	endTwo := startTwo + len(semanticSceneTwo)
	scenes := []scriptpkg.SceneAnalysisInput{
		{SceneID: "scene_01", Text: semanticSceneOne, StartByte: ptrInt(0), EndByte: &endOne},
		{SceneID: "scene_02", Text: semanticSceneTwo, StartByte: &startTwo, EndByte: &endTwo},
	}
	editorial := `"editorial":{"summary":"Grounded summary.","bullet_points":[],"heavy_sentences":[],"chapter_manifest":{"schema_version":"chapter_manifest.v1","chapters":[]},"scene_highlights":[],"timings":{}},`
	manifest := []byte(strings.Replace(semanticFixture, `"scenes": [`, editorial+`"scenes": [`, 1))
	runner := &semanticEditorialRunner{transcript: transcript, manifest: manifest}
	executor := &Executor{runner: runner, outputLimit: 64 * 1024, binaryPath: "semantic-engine"}
	adapter, err := NewSemanticEngineAdapter(executor)
	if err != nil {
		t.Fatal(err)
	}
	embedder := &phraseImpactFakeEmbedder{batchResponse: func(texts []string) [][]float32 {
		vectors := make([][]float32, len(texts))
		for index := range texts {
			vectors[index] = []float32{1, 0}
		}
		return vectors
	}}
	adapter.SetPassageEmbedder(embedder)
	if _, _, err := adapter.AnalyzeSemanticEditorial(context.Background(), transcript, "en", scenes, nil); err != nil {
		t.Fatalf("combined E5 editorial analysis failed: %v", err)
	}
	if len(runner.operations) != 2 || runner.operations[0] != "split_sentences" || runner.operations[1] != "analyze_script" {
		t.Fatalf("worker operations=%v, want preparation split + one analyze_script", runner.operations)
	}
	if len(embedder.calls) != 1 || len(embedder.calls[0]) != 3 {
		t.Fatalf("E5 passage batches=%v, want the three canonical sentences", embedder.calls)
	}
}

// Ticket 02: when no requested product consumes E5 clustering, the adapter
// must not split sentences or call the CPU embedder at all.
func TestSemanticEngineEditorialLexicalOnlySkipsE5Passages(t *testing.T) {
	transcript := semanticSceneOne + "\n\n" + semanticSceneTwo
	startTwo := len(semanticSceneOne) + 2
	endOne := len(semanticSceneOne)
	endTwo := startTwo + len(semanticSceneTwo)
	scenes := []scriptpkg.SceneAnalysisInput{
		{SceneID: "scene_01", Text: semanticSceneOne, StartByte: ptrInt(0), EndByte: &endOne},
		{SceneID: "scene_02", Text: semanticSceneTwo, StartByte: &startTwo, EndByte: &endTwo},
	}
	editorial := `"editorial":{"summary":"Grounded summary.","bullet_points":[],"heavy_sentences":[],"chapter_manifest":{"schema_version":"chapter_manifest.v1","chapters":[]},"scene_highlights":[],"timings":{}},`
	manifest := []byte(strings.Replace(semanticFixture, `"scenes": [`, editorial+`"scenes": [`, 1))
	runner := &semanticEditorialRunner{transcript: transcript, manifest: manifest}
	executor := &Executor{runner: runner, outputLimit: 64 * 1024, binaryPath: "semantic-engine"}
	adapter, err := NewSemanticEngineAdapter(executor)
	if err != nil {
		t.Fatal(err)
	}
	embedder := &phraseImpactFakeEmbedder{batchResponse: func(texts []string) [][]float32 {
		return make([][]float32, len(texts))
	}}
	adapter.SetPassageEmbedder(embedder)
	if _, _, err := adapter.AnalyzeSemanticEditorial(context.Background(), transcript, "en", scenes, nil,
		semantic.EditorialOptions{LexicalOnly: true}); err != nil {
		t.Fatalf("lexical-only editorial analysis failed: %v", err)
	}
	if len(runner.operations) != 1 || runner.operations[0] != "analyze_script" {
		t.Fatalf("worker operations=%v, want one analyze_script and no sentence split", runner.operations)
	}
	if len(embedder.calls) != 0 {
		t.Fatalf("E5 embedder called in lexical-only mode: %d batches", len(embedder.calls))
	}
}

func TestSemanticEngineEditorialCarriesOnlyAGroundedIntroAgenda(t *testing.T) {
	transcript := "Marco Rossi founded the studio in 2005. The first album followed two years later. A long tour reached twenty cities. The final film closed the trilogy."
	sentences := []string{
		"Marco Rossi founded the studio in 2005.",
		"The first album followed two years later.",
		"A long tour reached twenty cities.",
	}
	manifest := &semanticEngineManifest{
		Editorial: &semanticEngineEditorialResult{
			Summary: "Grounded summary.",
			ChapterManifest: scriptpkg.ChapterManifest{
				SchemaVersion: "chapter_manifest.v1",
			},
		},
	}
	for index, sentence := range sentences {
		start := strings.Index(transcript, sentence)
		if start < 0 {
			t.Fatalf("fixture sentence %q not in transcript", sentence)
		}
		manifest.Editorial.IntroAgenda = append(manifest.Editorial.IntroAgenda, scriptpkg.IntroTopic{
			Text: sentence, SentenceIndex: index, StartByte: start, EndByte: start + len(sentence), Importance: 1 - float64(index)*0.1,
		})
	}
	editorial := &semanticEngineEditorial{Request: map[string]any{"transcript": transcript}}
	result, err := buildSemanticEditorialResult(editorial, manifest)
	if err != nil {
		t.Fatalf("grounded intro agenda rejected: %v", err)
	}
	if len(result.IntroAgenda) != 3 || result.IntroAgenda[0].Text != sentences[0] || result.IntroAgenda[2].EndByte != strings.Index(transcript, sentences[2])+len(sentences[2]) {
		t.Fatalf("intro agenda was not preserved: %+v", result.IntroAgenda)
	}

	manifest.Editorial.IntroAgenda[1].Text = "A sentence that is not in the transcript."
	if _, err := buildSemanticEditorialResult(editorial, manifest); err == nil {
		t.Fatal("an intro topic outside the transcript must be rejected")
	}

	manifest.Editorial.IntroAgenda = manifest.Editorial.IntroAgenda[:2]
	if _, err := buildSemanticEditorialResult(editorial, manifest); err == nil {
		t.Fatal("an intro agenda with fewer than three topics must be rejected")
	}
}

func TestChapterOverlayResultFailsClosedWhenWorkerIgnoresDirective(t *testing.T) {
	requested := &scriptpkg.ChapterOverlaySpec{
		Mode: scriptpkg.ChapterOverlayExplicit, StyleFamily: scriptpkg.ChapterStyleDocumentary,
		DurationMS: 3500, Grounding: scriptpkg.ChapterGroundingAuthored,
		Titles: []scriptpkg.ChapterOverlayTitle{{SceneID: "scene_02", Title: "Parte seconda", ChapterNumber: 1}},
	}
	scenes := []scriptpkg.SceneAnalysisInput{{SceneID: "scene_01"}, {SceneID: "scene_02"}}
	ignored := scriptpkg.ChapterManifest{SchemaVersion: "chapter_manifest.v1", Chapters: []scriptpkg.ChapterManifestEntry{{
		Title: "Titolo estratto", TitleSource: "extractive_keyphrase", OpeningSceneID: "scene_01",
	}}}
	if err := validateChapterOverlayResult(requested, ignored, scenes); err == nil || !strings.Contains(err.Error(), "mode was not honored") {
		t.Fatalf("an ignored explicit directive must fail closed, got %v", err)
	}
	honored := scriptpkg.ChapterManifest{
		SchemaVersion: "chapter_manifest.v1", Mode: scriptpkg.ChapterOverlayExplicit,
		StyleFamily: scriptpkg.ChapterStyleDocumentary, DurationMS: 3500,
		Chapters: []scriptpkg.ChapterManifestEntry{{
			Title: "Parte seconda", TitleSource: "authored", OpeningSceneID: "scene_02",
		}},
	}
	if err := validateChapterOverlayResult(requested, honored, scenes); err != nil {
		t.Fatalf("honored explicit directive rejected: %v", err)
	}
}

func ptrInt(value int) *int { return &value }

type phraseImpactFakeEmbedder struct {
	batchResponse func(texts []string) [][]float32
	calls         [][]string
}

func (f *phraseImpactFakeEmbedder) EmbedPassagesBatch(_ context.Context, texts []string) ([]coreasset.EmbeddingResult, error) {
	f.calls = append(f.calls, append([]string(nil), texts...))
	vectors := f.batchResponse(texts)
	out := make([]coreasset.EmbeddingResult, len(vectors))
	for index, vector := range vectors {
		out[index] = coreasset.EmbeddingResult{Vector: vector, Dimensions: len(vector)}
	}
	return out, nil
}
