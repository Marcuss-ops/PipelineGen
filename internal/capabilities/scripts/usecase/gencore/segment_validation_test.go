package gencore

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

type sequentialSegmentGenerator struct {
	mu       sync.Mutex
	results  []*scriptports.GenerationResult
	prompts  []string
	requests []scriptports.TextGenerationRequest
}

func (g *sequentialSegmentGenerator) GenerateScript(_ context.Context, req scriptports.TextGenerationRequest) (*scriptports.GenerationResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.prompts = append(g.prompts, req.Prompt)
	g.requests = append(g.requests, req)
	if len(g.results) == 0 {
		return nil, errors.New("no scripted result")
	}
	result := g.results[0]
	g.results = g.results[1:]
	return result, nil
}

func (g *sequentialSegmentGenerator) requestSnapshot() []scriptports.TextGenerationRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]scriptports.TextGenerationRequest(nil), g.requests...)
}

func (g *sequentialSegmentGenerator) promptSnapshot() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.prompts...)
}

func proseResult(text string) *scriptports.GenerationResult {
	return &scriptports.GenerationResult{Script: text, WordCount: len(strings.Fields(text)), Model: "test-model"}
}

func TestNormalizeGeneratedSegment_RemovesPresentationNoise(t *testing.T) {
	raw := "### Segment 1\n\nTesla changed the market.\n\nElectric vehicles became more common."
	got := normalizeGeneratedSegment(raw)
	if got != "Tesla changed the market. Electric vehicles became more common." {
		t.Fatalf("normalized segment = %q", got)
	}
	if len(splitGeneratedSegmentParagraphs(raw)) != 1 {
		t.Fatal("presentation line breaks must not create multiple segment paragraphs")
	}
}

func TestEngineGenerate_UsesGlobalSourceTextFallback(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(""), proseResult(""),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 1)
	plan := &scriptpkg.ResolvedGenerationPlan{
		Title: "fallback", Topic: "fallback", Language: "en", Mode: "text", TargetWords: 10,
		SourceText: "authoritative source text for this exact segment today",
		Segments:   []scriptpkg.ScriptSegment{{ID: "one", Topic: "one", TargetWords: 10}},
	}
	result, err := engine.Generate(context.Background(), plan)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if result.Output.Text == "" {
		t.Fatal("expected deterministic source fallback")
	}
}

func TestEngineGenerate_StockOnlyAcceptsNonEmptyShortNarration(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult("A short stock narration."),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 0)
	plan := &scriptpkg.ResolvedGenerationPlan{
		Title: "stock only", Topic: "stock only", Language: "en", Mode: "text",
		MediaMode: scriptpkg.MediaModeStockOnly, TargetWords: 35,
		// No explicit bounds: the stock-only latency relaxation applies to a
		// bare target. A declared min/max is a hard contract (ticket
		// 2026-12-03), so it would correctly reject this short narration.
		Segments: []scriptpkg.ScriptSegment{{ID: "scene-0", Topic: "stock", TargetWords: 35}},
	}
	result, err := engine.Generate(context.Background(), plan)
	if err != nil {
		t.Fatalf("stock-only short narration returned error: %v", err)
	}
	if result.Output.Text != "A short stock narration." {
		t.Fatalf("stock-only narration = %q", result.Output.Text)
	}
}

func segmentPlan(target int) *scriptpkg.ResolvedGenerationPlan {
	return &scriptpkg.ResolvedGenerationPlan{
		Title:       "segment validation",
		Topic:       "segment validation",
		Language:    "en",
		Mode:        "text",
		TargetWords: target,
		Segments: []scriptpkg.ScriptSegment{
			{ID: "one", Topic: "one", TargetWords: target / 2},
			{ID: "two", Topic: "two", TargetWords: target / 2},
		},
	}
}

func TestValidateSegmentShape_ExplicitBounds(t *testing.T) {
	item := scriptpkg.GenerationItemV2{
		ID:     "bounds",
		Source: scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "topic"},
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			Topic: "one", TargetWords: 10, MinWords: 12, MaxWords: 9,
		}}},
	}
	details := validateScriptSegmentShape(item.ScriptParams, item.ID)
	if len(details) != 3 {
		t.Fatalf("expected explicit bound violations, got %v", details)
	}
	if !strings.Contains(strings.Join(details, " "), "min_words cannot exceed max_words") {
		t.Fatalf("missing min/max violation: %v", details)
	}
	if !strings.Contains(strings.Join(details, " "), "max_words cannot be below target_words") {
		t.Fatalf("missing target/max violation: %v", details)
	}
}

func TestValidateScriptSegmentShape_VerbatimRequiresStableCompleteSegments(t *testing.T) {
	base := scriptpkg.ScriptSpec{
		SourceTextVerbatim: true,
		Segments: []scriptpkg.ScriptSegment{{
			ID: "scene-one", Topic: "first", SourceText: "Exact source text.",
		}},
	}
	if details := validateScriptSegmentShape(base, "verbatim"); len(details) != 0 {
		t.Fatalf("valid verbatim segments rejected: %v", details)
	}

	base.Segments[0].ID = ""
	base.Segments[0].SourceText = " "
	details := validateScriptSegmentShape(base, "verbatim")
	joined := strings.Join(details, " ")
	if !strings.Contains(joined, "id is required when source_text_verbatim is enabled") ||
		!strings.Contains(joined, "source_text is required when source_text_verbatim is enabled") {
		t.Fatalf("missing verbatim segment requirements: %v", details)
	}

	base.Segments = nil
	details = validateScriptSegmentShape(base, "verbatim")
	if !strings.Contains(strings.Join(details, " "), "requires script_params.segments") {
		t.Fatalf("missing segment-list requirement: %v", details)
	}
}

func TestValidateSegmentTexts_BoundsAndTotal(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 20,
		Segments: []scriptpkg.ScriptSegment{
			{Topic: "one", TargetWords: 10, MinWords: 8},
			{Topic: "two", TargetWords: 10, MinWords: 8},
		},
	}
	settings := segmentValidationSettings{segmentTolerancePercent: 15, totalTolerancePercent: 10}

	valid := validateSegmentTexts(plan, []string{textOfNWords(10), textOfNWords(10)}, settings)
	if !valid.Valid || len(valid.InvalidIndexes) != 0 {
		t.Fatalf("valid segments rejected: %+v", valid)
	}
	nearMiss := validateSegmentTexts(plan, []string{textOfNWords(7), textOfNWords(11)}, settings)
	if nearMiss.Valid {
		t.Fatalf("an explicit per-scene minimum must be enforced without a shortfall tolerance: %+v", nearMiss)
	}
	invalid := validateSegmentTexts(plan, []string{textOfNWords(5), textOfNWords(13)}, settings)
	if invalid.Valid || len(invalid.InvalidIndexes) != 1 || invalid.InvalidIndexes[0] != 0 {
		t.Fatalf("expected only segment 0 to fail: %+v", invalid)
	}
	total := validateSegmentTexts(plan, []string{textOfNWords(8), textOfNWords(8)}, settings)
	if total.Valid || len(total.InvalidIndexes) != 1 {
		t.Fatalf("expected total failure to select one mutable segment: %+v", total)
	}
	if total.ActualTotal != 16 || total.TotalMin != 18 || total.TotalMax != 0 {
		t.Fatalf("unexpected total report: %+v", total)
	}
}

func TestDefaultSegmentValidationAllowsFortyPercentUndershoot(t *testing.T) {
	engine := &Engine{}
	settings := engine.segmentSettings()
	if settings.segmentTolerancePercent != 40 || settings.totalTolerancePercent != 40 {
		t.Fatalf("default tolerances = segment %.1f%% / total %.1f%%, want 40%% / 40%%", settings.segmentTolerancePercent, settings.totalTolerancePercent)
	}
	if settings.maxRegenerationAttempts != 3 {
		t.Fatalf("default regeneration attempts = %d, want 3", settings.maxRegenerationAttempts)
	}
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 1000,
		Segments: []scriptpkg.ScriptSegment{
			{Topic: "one", TargetWords: 200},
			{Topic: "two", TargetWords: 200},
			{Topic: "three", TargetWords: 200},
			{Topic: "four", TargetWords: 200},
			{Topic: "five", TargetWords: 200},
		},
	}
	texts := []string{textOfNWords(120), textOfNWords(120), textOfNWords(120), textOfNWords(120), textOfNWords(120)}
	report := validateSegmentTexts(plan, texts, settings)
	if !report.Valid || report.TotalMin != 600 || report.ActualTotal != 600 {
		t.Fatalf("40%% undershoot should pass both segment and total gates: %+v", report)
	}
}

// TestValidateSegmentTexts_ExplicitMinimumIsHard is the ticket regression:
// min_words 15–24 / 55–85 are hard bounds, so 497 words against target 600 /
// min 510 must be rejected (the old 40% floor accepted it at 360).
func TestValidateSegmentTexts_ExplicitMinimumIsHard(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 600,
		Segments:    []scriptpkg.ScriptSegment{{Topic: "one", TargetWords: 600, MinWords: 510}},
	}
	settings := segmentValidationSettings{segmentTolerancePercent: 40, totalTolerancePercent: 40}
	for _, words := range []int{600, 550, 510} {
		if got := validateSegmentTexts(plan, []string{textOfNWords(words)}, settings); !got.Valid {
			t.Fatalf("%d words must pass target 600 / explicit min 510: %+v", words, got)
		}
	}
	for _, words := range []int{509, 497, 450, 360, 359, 0} {
		if got := validateSegmentTexts(plan, []string{textOfNWords(words)}, settings); got.Valid {
			t.Fatalf("%d words must fail the exact 510-word minimum: %+v", words, got)
		}
	}
}

// TestValidateSegmentTexts_BareTargetKeepsTolerance certifies the other half:
// the 40% tolerance still applies when no explicit min_words was declared.
func TestValidateSegmentTexts_BareTargetKeepsTolerance(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 600,
		Segments:    []scriptpkg.ScriptSegment{{ID: "long", Topic: "long", TargetWords: 600}},
	}
	settings := segmentValidationSettings{segmentTolerancePercent: 40, totalTolerancePercent: 40}
	for _, words := range []int{600, 497, 450, 360} {
		if got := validateSegmentTexts(plan, []string{textOfNWords(words)}, settings); !got.Valid {
			t.Fatalf("%d words must pass the 360-word tolerated floor of target 600: %+v", words, got)
		}
	}
	if got := validateSegmentTexts(plan, []string{textOfNWords(359)}, settings); got.Valid {
		t.Fatalf("359 words is below the tolerated floor of 360: %+v", got)
	}
}

// TestValidateGeneratedSegments_ExplicitMinimumIsHard pins that the aggregate
// gate used by both the batch and assembled paths reaches the same verdict as
// the per-segment gate for the same text and budget.
func TestValidateGeneratedSegments_ExplicitMinimumIsHard(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 600,
		Segments:    []scriptpkg.ScriptSegment{{ID: "long", Kind: "narration", Topic: "long", TargetWords: 600, MinWords: 510}},
	}
	settings := segmentValidationSettings{segmentTolerancePercent: 40, totalTolerancePercent: 40}
	if err := validateGeneratedSegments(plan, []string{textOfNWords(497)}, settings); err == nil {
		t.Fatal("aggregate gate must reject 497 words below the explicit minimum 510")
	}
	if err := validateGeneratedSegments(plan, []string{textOfNWords(510)}, settings); err != nil {
		t.Fatalf("aggregate gate must accept the exact explicit minimum: %v", err)
	}
	if err := validateGeneratedSegments(plan, []string{textOfNWords(359)}, settings); err == nil {
		t.Fatal("aggregate gate must reject 359 words")
	}
}

func TestValidateSegmentTexts_DoesNotInventMaximum(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 10,
		Segments:    []scriptpkg.ScriptSegment{{Topic: "one", TargetWords: 10, MinWords: 8}},
	}
	settings := segmentValidationSettings{segmentTolerancePercent: 15, totalTolerancePercent: 10}
	got := validateSegmentTexts(plan, []string{textOfNWords(300)}, settings)
	if !got.Valid {
		t.Fatalf("target_words without max_words must not cap narration: %+v", got)
	}

	plan.Segments[0].MaxWords = 250
	got = validateSegmentTexts(plan, []string{textOfNWords(300)}, settings)
	if got.Valid || !strings.Contains(strings.Join(got.Reasons, " "), "explicit maximum=250") {
		t.Fatalf("explicit max_words must still be enforced: %+v", got)
	}
}

func TestEngineGenerate_SelectiveSegmentRegenerationFreezesValidText(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(textOfNWords(10)),
		proseResult(textOfNWords(10)),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 2)
	plan := segmentPlan(20)

	result, err := engine.Generate(context.Background(), plan)
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	want := textOfNWords(10) + "\n\n" + textOfNWords(10)
	if result.Output.Text != want {
		t.Fatalf("frozen/merged text = %q, want %q", result.Output.Text, want)
	}
	prompts := gen.promptSnapshot()
	if len(prompts) != 2 {
		t.Fatalf("provider calls = %d, want 2", len(prompts))
	}
	// Segment generation fans out across workers, so prompt ARRIVAL order is
	// nondeterministic. What is pinned is ownership: each segment request must
	// carry exactly its own topic (see the sibling evidence-routing test, which
	// matches on topic rather than index for the same reason).
	seen := map[string]bool{}
	for _, prompt := range prompts {
		switch {
		case strings.Contains(prompt, "Topic: one"):
			seen["one"] = true
		case strings.Contains(prompt, "Topic: two"):
			seen["two"] = true
		default:
			t.Fatalf("segment prompt lost canonical topic ownership: %q", prompt)
		}
	}
	if !seen["one"] || !seen["two"] {
		t.Fatalf("segment prompts lost canonical topic ownership: %q", prompts)
	}
}

func TestEngineGenerate_PerSegmentRequestsCarryOnlyOwnedEditorialEvidence(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult("paul one two three"),
		proseResult("andrew one two three"),
	}}
	plan := &scriptpkg.ResolvedGenerationPlan{
		Title:       "evidence routing",
		Language:    "en",
		Mode:        "clip_to_script",
		TargetWords: 8,
		Segments: []scriptpkg.ScriptSegment{
			{ID: "paul", Topic: "Paul Giamatti", SourceText: "PAUL_EDITORIAL_82931", ClipIDs: []string{"clipA"}, TargetWords: 4},
			{ID: "andrew", Topic: "Andrew Garfield", SourceText: "ANDREW_EDITORIAL_18372", ClipIDs: []string{"clipB"}, TargetWords: 4},
		},
		ClipEvidence: &scriptpkg.ClipEvidence{
			AcceptedClipIDs: []string{"clipA", "clipB"},
			SegmentEvidence: []scriptpkg.SegmentClipEvidence{
				{SegmentID: "paul", Topic: "Paul Giamatti", SourceText: "PAUL_EDITORIAL_82931", ClipIDs: []string{"clipA"}, Clips: map[string]scriptpkg.ClipDetail{
					"clipA": {Description: "PAUL_CLIP_A_FACT_74211", Transcript: "PAUL_CLIP_A_TRANSCRIPT_74211"},
				}},
				{SegmentID: "andrew", Topic: "Andrew Garfield", SourceText: "ANDREW_EDITORIAL_18372", ClipIDs: []string{"clipB"}, Clips: map[string]scriptpkg.ClipDetail{
					"clipB": {Description: "ANDREW_CLIP_B_FACT_18372", Transcript: "ANDREW_CLIP_B_TRANSCRIPT_18372"},
				}},
			},
		},
	}

	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 0)
	if _, err := engine.Generate(context.Background(), plan); err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	prompts := gen.promptSnapshot()
	if len(prompts) != 2 {
		t.Fatalf("provider calls = %d, want one per segment", len(prompts))
	}
	for i, prompt := range prompts {
		var own, other, ownClip, otherClip string
		switch {
		case strings.Contains(prompt, "Topic: Paul Giamatti"):
			own, other, ownClip, otherClip = "PAUL_EDITORIAL_82931", "ANDREW_EDITORIAL_18372", "PAUL_CLIP_A_FACT_74211", "ANDREW_CLIP_B_FACT_18372"
		case strings.Contains(prompt, "Topic: Andrew Garfield"):
			own, other, ownClip, otherClip = "ANDREW_EDITORIAL_18372", "PAUL_EDITORIAL_82931", "ANDREW_CLIP_B_FACT_18372", "PAUL_CLIP_A_FACT_74211"
		default:
			t.Errorf("request[%d] has no recognized segment topic: %s", i, prompt)
			continue
		}
		if !strings.Contains(prompt, own) || !strings.Contains(prompt, ownClip) {
			t.Errorf("request[%d] lost owned evidence: %s", i, prompt)
		}
		if strings.Contains(prompt, other) || strings.Contains(prompt, otherClip) {
			t.Errorf("request[%d] contains evidence owned by another segment: %s", i, prompt)
		}
	}
}

func TestEngineGenerate_SegmentRegenerationStopsAtRetryLimit(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult("short\n\nshort"),
		proseResult("still-short\n\nstill-short"),
		proseResult(textOfNWords(20)),
		proseResult(textOfNWords(1)),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 1)

	_, err := engine.Generate(context.Background(), segmentPlan(20))
	if err == nil || !errors.Is(err, scriptpkg.ErrSegmentValidationFailed) {
		t.Fatalf("expected bounded segment failure, got %v", err)
	}
	// Two segments fan out across workers with one bounded repair each:
	// 2 initial requests plus at most 2 repairs. The fourth scripted result
	// keeps the second repair deterministic (validation failure instead of
	// "no scripted result") regardless of worker scheduling.
	prompts := gen.promptSnapshot()
	if len(prompts) < 2 || len(prompts) > 4 {
		t.Fatalf("provider calls = %d, want bounded initial calls plus bounded repairs", len(prompts))
	}
}

func TestEngineGenerate_RepairPromptReportsShortfallAndContinuesDraft(t *testing.T) {
	draft := textOfNWords(250)
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(draft), proseResult(textOfNWords(450)),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(40, 40, 1)
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 500,
		SourceText:  "grounded source facts for this scene",
		Segments: []scriptpkg.ScriptSegment{{
			ID: "long-scene", Topic: "A long documentary scene", SourceText: "grounded scene facts",
			TargetWords: 500, MinWords: 450, MaxWords: 750,
		}},
	}
	if _, err := engine.Generate(context.Background(), plan); err != nil {
		t.Fatalf("repaired 450-word scene should pass: %v", err)
	}
	requests := gen.requestSnapshot()
	if len(requests) != 2 {
		t.Fatalf("generation calls=%d, want initial draft and one repair", len(requests))
	}
	repair := requests[1].SegmentAssignment + "\n" + requests[1].Prompt
	for _, required := range []string{"250 words", "short by 200 words", "aim for about 600", "Existing draft to continue", draft} {
		if !strings.Contains(repair, required) {
			t.Errorf("repair prompt missing %q: %s", required, repair)
		}
	}
}

func TestEngineGenerate_DoesNotUseSegmentSourceAsFinalNarration(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult("one paragraph"), proseResult("still one paragraph"),
		proseResult("one paragraph"), proseResult("still one paragraph"),
	}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	engine.ConfigureSegmentValidation(15, 10, 1)
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 20,
		Segments: []scriptpkg.ScriptSegment{
			{ID: "one", SourceText: "caller scene one"},
			{ID: "two", SourceText: "caller scene two"},
		},
	}
	_, err := engine.Generate(context.Background(), plan)
	if err == nil || !errors.Is(err, scriptpkg.ErrSegmentValidationFailed) {
		t.Fatalf("expected segment validation failure instead of source_text fallback, got %v", err)
	}
}

func TestAssembleFrozenSegmentsDoesNotChangeOrder(t *testing.T) {
	texts := []string{"first frozen text", "second frozen text", "third frozen text"}
	if got := assembleFrozenSegments(texts); got != strings.Join(texts, "\n\n") {
		t.Fatalf("assembled text changed order: %q", got)
	}
}

func TestSourceTextFallbackParagraphHonorsBounds(t *testing.T) {
	got := sourceTextFallbackParagraph("Elon Musk spoke in Texas about electric vehicles.", segmentBudget{Target: 10, Min: 8, Max: 12})
	words := textutil.CountWords(got)
	if words < 8 || words > 12 {
		t.Fatalf("fallback words=%d, want 8-12: %q", words, got)
	}
	if !strings.Contains(got, "Elon Musk") || !strings.Contains(got, "Texas") {
		t.Fatalf("fallback lost authored entities: %q", got)
	}
}

// warmFailingGenerator is a generator whose optional WarmModel seam fails.
// It pins the best-effort contract: warm is a latency optimization, never a
// correctness gate.
type warmFailingGenerator struct {
	sequentialSegmentGenerator
	warmCalls int
}

func (g *warmFailingGenerator) WarmModel(context.Context, string) error {
	g.warmCalls++
	return errors.New("model load timeout")
}

// TestGenerateSegments_WarmFailureIsBestEffort pins that a failed warm does
// NOT fail the generation. The old contract burned whole attempts on warm
// timeouts (measured on the live ledger: 125 failed `ollama.warm` operations,
// up to 600s each, each killing a generation before any segment was
// produced). The generate call itself is the model-health gate.
func TestGenerateSegments_WarmFailureIsBestEffort(t *testing.T) {
	gen := &warmFailingGenerator{}
	gen.results = []*scriptports.GenerationResult{{Script: textOfNWords(10)}}
	engine := NewEngine(gen, nil, zap.NewNop())
	plan := &scriptpkg.ResolvedGenerationPlan{
		TargetWords: 20,
		Segments:    []scriptpkg.ScriptSegment{{Topic: "one", TargetWords: 10, MinWords: 8}},
	}

	result, err := engine.generateSegments(context.Background(), plan, scriptports.TextGenerationRequest{Model: "gemma4:e4b"})
	if err != nil {
		t.Fatalf("a warm failure must not fail the generation, got: %v", err)
	}
	if result == nil {
		t.Fatal("generation must still produce its result")
	}
	if gen.warmCalls != 1 {
		t.Fatalf("warm seam calls = %d, want 1 (attempted once, then ignored)", gen.warmCalls)
	}
	if len(gen.prompts) != 1 {
		t.Fatalf("generate calls = %d, want 1 (the segment fan-out must run)", len(gen.prompts))
	}
}

func TestSoftFloorAcceptable(t *testing.T) {
	plan := func(model string, target, minimum, segments int) *scriptpkg.ResolvedGenerationPlan {
		return &scriptpkg.ResolvedGenerationPlan{
			Model: model, TargetWords: target, MinWords: minimum,
			Segments: make([]scriptpkg.ScriptSegment, segments),
		}
	}
	budget := segmentBudget{Target: 165, Min: 110, RequestedMin: 110, Max: 195}
	wordReasons := []string{
		"segment[0] words=100 below effective minimum=110 (requested_minimum=110 target=165)",
		"total words=100 below minimum=110 target=165",
	}
	cases := []struct {
		name    string
		plan    *scriptpkg.ResolvedGenerationPlan
		budget  segmentBudget
		actual  int
		reasons []string
		want    bool
	}{
		{"small model within ten percent", plan("gemma4:e4b", 7125, 5000, 50), budget, 100, wordReasons, true},
		{"single scene 86 against 90", plan("gemma4:e4b", 150, 150, 1), segmentBudget{Target: 150, Min: 90, RequestedMin: 90, Max: 225}, 86, []string{
			"segment[0] words=86 below effective minimum=90 (requested_minimum=90 target=150)",
			"total words=86 below minimum=90 target=150",
		}, true},
		{"epilogue 86 against 90 with aggregate slack", plan("gemma4:e4b", 2275, 1600, 50), segmentBudget{Target: 150, Min: 90, RequestedMin: 90, Max: 225}, 86, []string{
			"segment[0] words=86 below effective minimum=90 (requested_minimum=90 target=150)",
			"total words=86 below minimum=90 target=150",
		}, true},
		{"shortfall beyond ten percent", plan("gemma4:e4b", 7125, 5000, 50), budget, 95, wordReasons, false},
		// The model is not part of the rule: a different local model may use
		// the same bounded tolerance. The aggregate gate judges the total.
		{"non small model", plan("gpt-4", 7125, 5000, 50), budget, 100, wordReasons, true},
		{"other validation reason", plan("gemma4:e4b", 7125, 5000, 50), budget, 100, []string{"segment[0] narration is missing required facts"}, false},
		{"explicit maximum exceeded", plan("gemma4:e4b", 7125, 5000, 50), segmentBudget{Target: 165, Min: 110, RequestedMin: 110, Max: 90}, 100, wordReasons, false},
		// The run ledger, not the plan, bounds how many scenes can use it.
		{"no aggregate slack", plan("gemma4:e4b", 5000, 5000, 50), budget, 100, wordReasons, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := softFloorAcceptable(tc.plan, tc.budget, tc.actual, tc.reasons); got != tc.want {
				t.Fatalf("softFloorAcceptable() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSegmentRepairTemperatureLadder pins the bounded warming ladder: repairs
// get progressively warmer (0.5 → 0.7 → 0.85) and stay at the warmest step
// beyond the third repair instead of growing without limit.
func TestSegmentRepairTemperatureLadder(t *testing.T) {
	cases := []struct {
		attempt int
		want    float64
	}{
		{-1, 0.5}, {0, 0.5}, {1, 0.7}, {2, 0.85}, {3, 0.85}, {99, 0.85},
	}
	for _, tc := range cases {
		if got := segmentRepairTemperature(tc.attempt); got != tc.want {
			t.Errorf("segmentRepairTemperature(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}
