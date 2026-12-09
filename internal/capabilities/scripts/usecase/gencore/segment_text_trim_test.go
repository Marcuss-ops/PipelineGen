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

// ticket 01: the e2b/e4b draft is systematically longer than a narrow explicit
// maximum. The trim is deterministic: it never exceeds max_words and it never
// drops a required fact.
func TestTrimSegmentTextToMaxCutsWordBoundary(t *testing.T) {
	trimmed, changed := trimSegmentTextToMax(textOfNWords(62), 35, nil)
	if !changed {
		t.Fatal("62-word draft was not trimmed")
	}
	if got := len(strings.Fields(trimmed)); got != 35 {
		t.Fatalf("trimmed words = %d, want 35", got)
	}
	if !strings.HasSuffix(trimmed, ".") {
		t.Fatalf("trimmed draft does not end a sentence: %q", trimmed)
	}
}

func TestTrimSegmentTextToMaxDropsTrailingSentences(t *testing.T) {
	text := "uno due tre quattro. cinque sei sette otto. nove dieci undici dodici."
	trimmed, changed := trimSegmentTextToMax(text, 8, nil)
	if !changed {
		t.Fatal("over-budget draft was not trimmed")
	}
	if trimmed != "uno due tre quattro. cinque sei sette otto." {
		t.Fatalf("trimmed = %q", trimmed)
	}
}

func TestTrimSegmentTextToMaxRefusesToDropAnchor(t *testing.T) {
	text := strings.Repeat("parola ", 30) + "il 17 dicembre la commissione ha concluso."
	trimmed, changed := trimSegmentTextToMax(text, 20, []string{"17 dicembre"})
	if changed {
		t.Fatalf("trim dropped a required fact: %q", trimmed)
	}
	if trimmed != strings.TrimSpace(text) {
		t.Fatal("refused trim must return the original text")
	}
}

// Acceptance 1 and 4: a min 15 / max 35 contesto on gemma4:e2b is accepted on
// the FIRST response instead of burning three identical repairs.
func TestGenerateSegmentAcceptsOvershootViaDeterministicTrim(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{
		Model:       "gemma4:e2b",
		TargetWords: 25,
		MinWords:    15,
		Segments: []scriptpkg.ScriptSegment{{
			ID: "contesto-01", Kind: "contesto", Topic: "Il contesto della vicenda",
			SourceText:  "La vicenda giudiziaria del 17 dicembre 1989.",
			TargetWords: 25, MinWords: 15, MaxWords: 35,
		}},
	}
	draft := "il 17 dicembre " + textOfNWords(62)
	gen := &sequentialSegmentGenerator{results: []*scriptports.GenerationResult{proseResult(draft)}}
	engine := &Engine{ollamaGen: gen, log: zap.NewNop()}
	out := engine.generateSegment(
		context.Background(), plan, scriptports.TextGenerationRequest{Model: plan.Model},
		0, plan.Segments[0], "worker-test", time.Now(),
		segmentValidationSettings{segmentTolerancePercent: 15, totalTolerancePercent: 10, maxRegenerationAttempts: 3},
		nil, newSoftFloorLedger(2), gen.GenerateScript,
	)
	if out.err != nil {
		t.Fatalf("over-max draft failed instead of being trimmed: %v", out.err)
	}
	words := len(strings.Fields(out.text))
	if words > 35 {
		t.Fatalf("accepted words = %d, want at most 35", words)
	}
	if !strings.Contains(out.text, "17 dicembre") {
		t.Fatalf("required fact lost in trim: %q", out.text)
	}
	if calls := len(gen.promptSnapshot()); calls != 1 {
		t.Fatalf("generation calls = %d, want 1 (no identical repairs)", calls)
	}
}
