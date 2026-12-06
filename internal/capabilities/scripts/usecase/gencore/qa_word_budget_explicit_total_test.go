package gencore

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func totalContractPlan(maxTotal, minTotal int) *scriptpkg.ResolvedGenerationPlan {
	ids := []string{"epilogo-riflessione-01", "epilogo-riflessione-02", "epilogo-riflessione-03",
		"epilogo-riflessione-04", "epilogo-riflessione-05", "epilogo-finale"}
	segments := make([]scriptpkg.ScriptSegment, 0, len(ids))
	for _, id := range ids {
		segments = append(segments, scriptpkg.ScriptSegment{ID: id, TargetWords: 120, MinWords: 90, MaxWords: 130})
	}
	return &scriptpkg.ResolvedGenerationPlan{
		ID: "produzioni-20261206", Segments: segments,
		MinTotalWords: minTotal, MaxTotalWords: maxTotal,
	}
}

// sixParagraphs builds one paragraph per epilogue block so the per-block
// detail path (splitBudgetParagraphs) can be exercised.
func sixParagraphs(perBlock int) string {
	blocks := make([]string, 6)
	for i := range blocks {
		blocks[i] = words(perBlock)
	}
	return strings.Join(blocks, "\n\n")
}

func words(n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = "parola"
	}
	return strings.Join(parts, " ")
}

// Ticket 06: the per-block maxima (6 x 130 = 780) are not the epilogue
// contract; the published 1,787-word epilogue satisfied every block bound.
func TestExplicitTotalBudgetRejectsOversizedEpilogue(t *testing.T) {
	plan := totalContractPlan(800, 500)

	report := CheckScriptWordBudgetWithTolerances(words(1787), plan, 40, 40)
	if report.Aggregate.Pass {
		t.Fatal("1,787 words must fail an explicit 500-800 total contract")
	}
	if report.Aggregate.MaxWords != 800 || report.Aggregate.MinWords != 500 {
		t.Fatalf("report bounds = [%d,%d], want the declared [500,800]", report.Aggregate.MinWords, report.Aggregate.MaxWords)
	}

	if report := CheckScriptWordBudgetWithTolerances(words(700), plan, 40, 40); !report.Aggregate.Pass {
		t.Fatal("700 words is inside 500-800 and must pass")
	}
	if report := CheckScriptWordBudgetWithTolerances(words(800), plan, 40, 40); !report.Aggregate.Pass {
		t.Fatal("800 words is the inclusive upper bound and must pass")
	}
	if report := CheckScriptWordBudgetWithTolerances(words(499), plan, 40, 40); report.Aggregate.Pass {
		t.Fatal("499 words is below the explicit minimum and must fail")
	}
}

// An explicit total is a contract: unlike the observational default policy it
// must fail the run before the render.
func TestExplicitTotalBudgetFailsClosedUnderWarnPolicy(t *testing.T) {
	t.Setenv(EnvWordBudgetPolicy, "")
	plan := totalContractPlan(800, 500)
	err := (&Engine{}).enforceWordBudget(plan, sixParagraphs(298)) // 1,788 words in six blocks
	if err == nil {
		t.Fatal("an explicit total violation must fail even under the warn policy")
	}
	if !strings.Contains(err.Error(), "1788") || !strings.Contains(err.Error(), "epilogo-riflessione-01") {
		t.Fatalf("error must name the actual total and the blocks, got: %v", err)
	}
}

// Ticket 06 criterion 2: a 132-word block against max 130 is repaired by the
// deterministic sentence trim instead of failing the run.
func TestTrimSegmentTextToMaxRepairsSmallOvershoot(t *testing.T) {
	text := strings.Repeat("Questa e una frase completa con alcune parole. ", 22) // 132 words
	trimmed, changed := trimSegmentTextToMax(text, 130, nil)
	if !changed {
		t.Fatal("a 132-word draft must be trimmed to 130")
	}
	got := scriptpkg.WordCount(trimmed)
	if got > 130 {
		t.Fatalf("trimmed draft has %d words, want <= 130", got)
	}
	if !strings.HasSuffix(trimmed, ".") {
		t.Fatalf("trim must end on a complete sentence, got %q", trimmed)
	}
}
