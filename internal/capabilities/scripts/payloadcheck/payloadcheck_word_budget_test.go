package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func wordBudgetEnvelope(model string, segments ...scriptpkg.ScriptSegment) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID:           "contorno",
		Model:        model,
		ScriptParams: scriptpkg.ScriptSpec{Segments: segments},
	}}}
}

// TestSemanticWarningsFlagsTightSmallModelBudgets pins the two shapes that
// failed the 2026-12-04 v4–v7 Contorno runs: 70/65/80 leaves a five-word
// margin and 165/120/195 sits one word under the observed Gemma output band.
func TestSemanticWarningsFlagsTightSmallModelBudgets(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 70, MinWords: 65, MaxWords: 80},
		scriptpkg.ScriptSegment{ID: "approfondimento-01-1", TargetWords: 165, MinWords: 120, MaxWords: 195},
	)
	warnings := SemanticWarnings(env)
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want two SEGMENT_BOUNDS_TOO_TIGHT findings", warnings)
	}
	for _, warning := range warnings {
		if !strings.Contains(warning, "SEGMENT_BOUNDS_TOO_TIGHT") {
			t.Fatalf("unexpected warning: %s", warning)
		}
	}
}

// A wide budget that the model has already satisfied in production must stay
// warning-free, so the guardrail cannot push callers back to the failing shape.
func TestSemanticWarningsAcceptsWideSmallModelBudgets(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 90, MinWords: 50, MaxWords: 110},
		scriptpkg.ScriptSegment{ID: "approfondimento-01-1", TargetWords: 165, MinWords: 110, MaxWords: 195},
	)
	for _, warning := range SemanticWarnings(env) {
		if strings.Contains(warning, "SEGMENT_BOUNDS_TOO_TIGHT") {
			t.Fatalf("wide budget warned: %s", warning)
		}
	}
}

func TestSemanticErrorsRejectsImpossibleWordBounds(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "min-above-target", TargetWords: 70, MinWords: 80, MaxWords: 90},
		scriptpkg.ScriptSegment{ID: "max-below-min", TargetWords: 120, MinWords: 90, MaxWords: 80},
	)
	errs := SemanticErrors(env)
	if len(errs) != 2 {
		t.Fatalf("errors = %v, want two SEGMENT_BOUNDS_IMPOSSIBLE findings", errs)
	}
	for _, err := range errs {
		if !strings.Contains(err, "SEGMENT_BOUNDS_IMPOSSIBLE") {
			t.Fatalf("unexpected error: %s", err)
		}
	}
}

// TestSubmissionErrorsBlocksTightSmallModelBudgets pins the submit-time gate:
// a five-word window and a paragraph over the small-model ceiling are errors,
// not advisories, so /api/script/preflight can refuse them before the run.
func TestSubmissionErrorsBlocksTightSmallModelBudgets(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 70, MinWords: 65, MaxWords: 80},
		scriptpkg.ScriptSegment{ID: "lungo", TargetWords: 240},
	)
	errs := SubmissionErrors(env)
	if len(errs) != 2 {
		t.Fatalf("errors = %v, want SEGMENT_BOUNDS_TOO_TIGHT and SEGMENT_TARGET_TOO_LARGE", errs)
	}
	for _, want := range []string{"SEGMENT_BOUNDS_TOO_TIGHT", "SEGMENT_TARGET_TOO_LARGE"} {
		found := false
		for _, err := range errs {
			if strings.Contains(err, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("errors = %v, want %s", errs, want)
		}
	}
}

// A budget the model has already satisfied in production stays admissible:
// the gate is a floor on risk, not a ban on explicit minimums.
func TestSubmissionErrorsAcceptsWideSmallModelBudgets(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 90, MinWords: 50, MaxWords: 110},
		scriptpkg.ScriptSegment{ID: "approfondimento-01-1", TargetWords: 165, MinWords: 110, MaxWords: 195},
	)
	if errs := SubmissionErrors(env); len(errs) != 0 {
		t.Fatalf("wide budgets rejected: %v", errs)
	}
}

// Authored intro copy and no-voiceover cutaways own no narration budget, so
// the submit gate must not reject them even when their target/min shape would
// be fragile for generated narration.
func TestSubmissionErrorsExemptsAuthoredIntroAndNoVoiceover(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "intro", Kind: "intro", TargetWords: 120, MinWords: 110},
		scriptpkg.ScriptSegment{ID: "cutaway", TargetWords: 200, MinWords: 180, NoVoiceover: true},
	)
	if errs := SubmissionErrors(env); len(errs) != 0 {
		t.Fatalf("exempt segments rejected: %v", errs)
	}
}

func TestSubmissionWarningsDropsBlockedBudget(t *testing.T) {
	env := wordBudgetEnvelope("gemma4:e4b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 70, MinWords: 65, MaxWords: 80},
	)
	for _, warning := range SubmissionWarnings(env) {
		if strings.Contains(warning, "SEGMENT_BOUNDS_TOO_TIGHT") {
			t.Fatalf("a blocked budget must be reported once, as an error, got warning: %s", warning)
		}
	}
}

func TestSemanticWarningsIgnoresNonSmallModel(t *testing.T) {
	env := wordBudgetEnvelope("qwen2.5:32b",
		scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 70, MinWords: 65, MaxWords: 80},
	)
	for _, warning := range SemanticWarnings(env) {
		if strings.Contains(warning, "SEGMENT_BOUNDS_TOO_TIGHT") {
			t.Fatalf("non-small model warned: %s", warning)
		}
	}
}
