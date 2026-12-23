package script

import (
	"net/http"
	"strings"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Regression for the 2026-12-09 delivery that shipped 5:30 videos against a
// ~30 minute request: the payload declared min_duration_ms and 6 x ~180-word
// segments, and /api/script/preflight answered ok because nothing compared the
// declared runtime with the words the voice would actually speak.
func TestScriptPreflightRejectsDurationBudgetShortfall(t *testing.T) {
	body := `{
  "version": 3,
  "final_job": true,
  "items": [{
    "id": "item-1",
    "language": "it",
    "title": "Durata",
    "source": {"type": "text", "topic": "durata", "source_text": "testo"},
    "script_params": {
      "min_duration_ms": 1620000,
      "max_duration_ms": 1800000,
      "segments": [{"id": "s1", "kind": "narration", "topic": "durata", "target_words": 180}]
    },
    "output": {"render": {"enabled": true}}
  }]
}`
	rec := postFinalJobPreflight(t, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "DURATION_BUDGET_SHORTFALL") {
		t.Fatalf("body = %s, want DURATION_BUDGET_SHORTFALL", rec.Body.String())
	}
}

// A payload whose text can fill the declared runtime must stay admissible: the
// gate rejects a shortfall, not the declaration itself.
func TestScriptPreflightAcceptsDurationBudgetThatFits(t *testing.T) {
	body := `{
  "version": 3,
  "items": [{
    "id": "item-1",
    "language": "it",
    "title": "Durata",
    "source": {"type": "text", "topic": "durata", "source_text": "testo"},
    "script_params": {
      "min_duration_ms": 60000,
      "max_duration_ms": 90000,
      "segments": [{"id": "s1", "kind": "narration", "topic": "durata", "target_words": 180}]
    },
    "output": {"render": {"enabled": true}}
  }]
}`
	rec := postFinalJobPreflight(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "DURATION_BUDGET_SHORTFALL") {
		t.Fatalf("body = %s, want no shortfall for 180 words at 60s", rec.Body.String())
	}
}

func TestCollectDurationBudgetDoesNotCreditPostVisualRuntime(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "item-1", Language: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 30 * 60_000, MaxDurationMS: 45 * 60_000,
			Segments: []scriptpkg.ScriptSegment{{ID: "body", Kind: "narration", TargetWords: 2400}},
		},
		MediaPlan: mediadomain.MediaPlanSpec{PostSegments: []mediadomain.PostSegmentVisualPlan{{
			SegmentID:      "epilogo-finale",
			VisualSlotPlan: mediadomain.VisualSlotPlan{TargetDurationMs: 15 * 60_000},
		}}},
	}}}
	var report preflightReport
	collectDurationBudget(env, &report)
	if len(report.Errors) == 0 {
		t.Fatalf("a 2400-word narration cannot fill a 30-minute contract; post visuals are fixed media, not narration")
	}
	if !strings.Contains(strings.Join(report.Errors, " "), "DURATION_BUDGET_SHORTFALL") {
		t.Fatalf("errors = %v, want DURATION_BUDGET_SHORTFALL", report.Errors)
	}
}

func TestCollectDurationBudgetRejectsUnknownSegments(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "item-1", Language: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS:      10 * 60_000,
			SourceTextVerbatim: true,
			Segments:           []scriptpkg.ScriptSegment{{ID: "body", Kind: "verbatim", SourceText: ""}},
		},
	}}}
	var report preflightReport
	collectDurationBudget(env, &report)
	if len(report.Errors) == 0 || !strings.Contains(strings.Join(report.Errors, " "), "DURATION_BUDGET_UNPROVEN") {
		t.Fatalf("errors = %v, want DURATION_BUDGET_UNPROVEN as a hard error", report.Errors)
	}
}
