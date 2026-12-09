package gencore

import (
	"context"
	"strings"
	"testing"
	"time"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

// Ticket 51 regressions: a VALID draft below 75% of the editorial target gets
// exactly one expansion attempt, and a failed expansion falls back to the
// draft that already passed validation instead of failing the job.

func softTargetPlan() *scriptpkg.ResolvedGenerationPlan {
	return &scriptpkg.ResolvedGenerationPlan{
		Model:       "gemma4:e4b",
		TargetWords: 150,
		Segments: []scriptpkg.ScriptSegment{{
			ID: "epilogo-finale-03", Kind: "outro", Topic: "La morte di De Gennaro",
			SourceText:  "De Gennaro è morto il 21 novembre 2026 nella tenuta in Maremma.",
			TargetWords: 150, MinWords: 80, MaxWords: 200,
		}},
	}
}

func runSoftTargetSegment(t *testing.T, gen *sequentialSegmentGenerator, attempts int) segmentOutput {
	t.Helper()
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	plan := softTargetPlan()
	segment := plan.Segments[0]
	return engine.generateSegment(
		context.Background(), plan, scriptports.TextGenerationRequest{Model: plan.Model},
		0, segment, "worker-test", time.Now(),
		segmentValidationSettings{segmentTolerancePercent: 15, totalTolerancePercent: 10, maxRegenerationAttempts: attempts},
		nil, newSoftFloorLedger(2), gen.GenerateScript,
	)
}

func TestNeedsSoftTargetExpansion(t *testing.T) {
	plan := softTargetPlan()
	budget := segmentBudget{Target: 150, Min: 80, RequestedMin: 80, Max: 200}
	if !needsSoftTargetExpansion(plan, budget, 90) {
		t.Fatal("90 words on a 150-word target must expand")
	}
	if needsSoftTargetExpansion(plan, budget, 120) {
		t.Fatal("120 words on a 150-word target must not expand")
	}
	if needsSoftTargetExpansion(plan, budget, 70) {
		t.Fatal("below-minimum drafts are a repair, never a soft-target expansion")
	}
	if needsSoftTargetExpansion(plan, segmentBudget{Target: 150, Min: 80, RequestedMin: 80, Max: 90}, 90) {
		t.Fatal("a draft at an explicit maximum must not expand")
	}
	plan.Model = "gpt-4"
	if needsSoftTargetExpansion(plan, budget, 90) {
		t.Fatal("the expansion is scoped to the small local Gemma models")
	}
}

func TestGenerateSegmentExpandsValidShortDraftOnce(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(textOfNWords(90)),
		proseResult(textOfNWords(145)),
	}}
	out := runSoftTargetSegment(t, gen, 2)
	if out.err != nil {
		t.Fatalf("expansion returned error: %v", out.err)
	}
	if got := len(strings.Fields(out.text)); got != 145 {
		t.Fatalf("published words = %d, want the enriched 145-word draft", got)
	}
	requests := gen.requestSnapshot()
	if len(requests) != 2 {
		t.Fatalf("generation calls = %d, want initial draft plus one expansion", len(requests))
	}
	repair := requests[1].SegmentAssignment + "\n" + requests[1].Prompt
	for _, want := range []string{"90 words", "editorial target for this scene is 150 words", "Existing draft to enrich"} {
		if !strings.Contains(repair, want) {
			t.Fatalf("expansion prompt missing %q: %s", want, repair)
		}
	}
}

func TestGenerateSegmentFallsBackToValidDraftWhenExpansionFails(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(textOfNWords(90)),
		proseResult(textOfNWords(20)),
	}}
	out := runSoftTargetSegment(t, gen, 1)
	if out.err != nil {
		t.Fatalf("a failed expansion must keep the valid draft, got error: %v", out.err)
	}
	if got := len(strings.Fields(out.text)); got != 90 {
		t.Fatalf("published words = %d, want the valid 90-word draft", got)
	}
}

func TestGenerateSegmentDoesNotExpandDraftNearTarget(t *testing.T) {
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(textOfNWords(120)),
	}}
	out := runSoftTargetSegment(t, gen, 2)
	if out.err != nil {
		t.Fatalf("near-target draft returned error: %v", out.err)
	}
	if got := len(strings.Fields(out.text)); got != 120 {
		t.Fatalf("published words = %d, want the untouched 120-word draft", got)
	}
	if calls := len(gen.promptSnapshot()); calls != 1 {
		t.Fatalf("generation calls = %d, want 1 (no expansion near target)", calls)
	}
}

func TestGenerateSegmentStripsMetaCommentaryBeforeValidation(t *testing.T) {
	draft := textOfNWords(90) + " La narrazione deve restare ancorata ai fatti documentati."
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{
		proseResult(draft),
		proseResult(textOfNWords(120)),
	}}
	out := runSoftTargetSegment(t, gen, 1)
	if out.err != nil {
		t.Fatalf("segment returned error: %v", out.err)
	}
	if strings.Contains(out.text, "La narrazione deve") {
		t.Fatalf("meta-commentary was published: %q", out.text)
	}
}
