// Package scripts — qa_word_budget.go (PR-CS-1, FASE 5, DoD #6).
//
// CheckWordBudget is the canonical post-strip word-count gate applied to
// model output. It is the SECOND canonical QA pass after
// SanitizeScriptOutput (FASE 4).
//
// godlike/06 SSOT: this file is the SINGLE canonical owner of the budget
// gate. Any caller that needs to evaluate "did the model hit its target ±
// tolerance" MUST route through CheckWordBudget.
//
// There are two distinct targets and they must never be confused:
//   - effectiveSegmentTargetWords(segment, plan): the budget of ONE scene,
//     used while generating/validating that scene;
//   - effectiveScriptTargetWords(plan): the aggregate budget of the whole
//     script, the sum of the per-scene targets (fallback plan.TargetWords).
//
// The historical helper effectiveTargetForBudgetWords returned the first
// segment's target for the WHOLE output. On the five-scene Ilary/Totti run
// (5 × 700 = 3.500 words) that compared 4.361 words with 700 and logged a
// false +523% instead of the real +24,6% (CODEX-02). The two helpers below
// replace it so the aggregate and per-scene checks can never share an
// ambiguous name again.
//
// Behaviour contract (SCRIPTBUDGET-SSOT):
//   - target ≤ 0 → no gate (Pass=true, deviation=0).
//   - target > 0 → PASS when actual ∈ [target*(1-tolerance), target*(1+tolerance)],
//     with the canonical 40% tolerance resolved by internal/kernel/script.
//   - DeviationPercent = (actual - target) / target * 100 (0 when target=0).
//
// The old independent ±25% window is gone: the same kernel formula now drives
// the segment validator, this QA and the runner, so correcting one gate can
// never leave another one rejecting the same text.
//
// Policy (PIPELINEGEN_WORD_BUDGET_POLICY, legacy VELOX_ alias):
//   - "warn" (default): the gate is observational; it logs and never blocks
//     persistence. Segment generation still performs its own bounded repair
//     (one regeneration) through validateSegmentTexts.
//   - "strict": a failed aggregate or explicit-scene gate fails the run with
//     scriptpkg.ErrWordBudgetExceeded. This is the fail-closed option for
//     operators who would rather reject an over-budget script than ship it.
package gencore

import (
	"fmt"
	"os"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

// Word-budget policy values. "warn" is the historical, non-blocking default;
// "strict" fails closed with scriptpkg.ErrWordBudgetExceeded.
const (
	WordBudgetPolicyWarn   = "warn"
	WordBudgetPolicyStrict = "strict"

	// EnvWordBudgetPolicy is the canonical operator knob.
	EnvWordBudgetPolicy = "PIPELINEGEN_WORD_BUDGET_POLICY"
	// legacyWordBudgetPolicy is accepted for deployments that still carry
	// the VELOX_ prefix.
	legacyWordBudgetPolicy = "VELOX_WORD_BUDGET_POLICY"
)

// ReportBudget is the typed outcome of a CheckWordBudget call.
// All four fields are filled regardless of pass/fail so callers
// can drive dashboards / metrics without re-running the gate.
type ReportBudget struct {
	// TargetWords is the budget the engine attempted (after the
	// fallback chain resolved to a positive int). Zero means
	// "no budget configured" — gate short-circuits to PASS.
	TargetWords int `json:"target_words"`

	// ActualWords is the post-strip word count of the output
	// text (pkg/textutil.CountWords). Not affected by the
	// segment-count or layout — it is the raw prose word count.
	ActualWords int `json:"actual_words"`

	// Pass is true when the output fits within the configured
	// tolerance window (canonical ±40% by default) OR when
	// TargetWords is 0 (no gate is configured). False only when
	// the gate IS configured and the output strays OUTSIDE the
	// tolerance window.
	Pass bool `json:"pass"`

	// DeviationPercent is (ActualWords - TargetWords) / Target
	// Words * 100. Positive = over-budget, negative = under.
	// Zero when TargetWords == 0 so consumers don't see a
	// divide-by-zero sentinel.
	DeviationPercent float64 `json:"deviation_percent"`

	// MinWords/MaxWords are the explicit total bounds when the plan declared
	// min_total_words/max_total_words. Zero means that side is unbounded.
	MinWords int `json:"min_words,omitempty"`
	MaxWords int `json:"max_words,omitempty"`
}

// ReportScriptBudget is the aggregate + per-scene outcome for a generated
// script. Scenes is populated only when the text splits into exactly one
// paragraph per plan segment AND the scene has an explicit budget
// (segment.TargetWords, or plan.SegmentWords for a single-scene plan).
// SceneSplit reports whether the paragraph mapping was usable, so a caller
// can distinguish "every scene passed" from "only the aggregate was checked".
type ReportScriptBudget struct {
	Aggregate  ReportBudget   `json:"aggregate"`
	Scenes     []ReportBudget `json:"scenes,omitempty"`
	SceneSplit bool           `json:"scene_split"`
	Pass       bool           `json:"pass"`
}

// CheckWordBudget is the canonical post-strip budget gate with the canonical
// tolerance. Pure function: no logger, no metrics, no I/O. The caller is
// responsible for logging the report.
func CheckWordBudget(text string, targetWords int) ReportBudget {
	return CheckWordBudgetWithTolerance(text, targetWords, scriptpkg.SegmentWordsTolerancePercent)
}

// CheckWordBudgetWithTolerance is CheckWordBudget with an explicitly configured
// tolerance. The bounds come from the kernel's single formula, so this gate can
// never drift from the generator or the runner again.
func CheckWordBudgetWithTolerance(text string, targetWords int, tolerancePercent float64) ReportBudget {
	words := textutil.CountWords(text)

	// Step 1: no budget configured → no gate.
	if targetWords <= 0 {
		return ReportBudget{
			TargetWords:      0,
			ActualWords:      words,
			Pass:             true,
			DeviationPercent: 0,
		}
	}

	minOK := scriptpkg.ToleranceFloorWords(targetWords, tolerancePercent)
	maxOK := scriptpkg.ToleranceCeilingWords(targetWords, tolerancePercent)

	// Step 2: gate (inclusive).
	pass := words >= minOK && words <= maxOK

	// Step 3: deviation metric. Safe — targetWords > 0 here.
	deviation := float64(words-targetWords) / float64(targetWords) * 100.0

	return ReportBudget{
		TargetWords:      targetWords,
		ActualWords:      words,
		Pass:             pass,
		DeviationPercent: deviation,
	}
}

// CheckScriptWordBudget evaluates the aggregate script budget and, when the
// text can be mapped one-paragraph-per-segment, every explicit scene budget.
// It is purely observational: policy enforcement lives in the Engine so the
// pure gate remains trivially testable.
func CheckScriptWordBudget(text string, plan *scriptpkg.ResolvedGenerationPlan) ReportScriptBudget {
	return CheckScriptWordBudgetWithTolerances(text, plan,
		scriptpkg.SegmentWordsTolerancePercent, scriptpkg.SegmentWordsTolerancePercent)
}

// CheckScriptWordBudgetWithTolerances applies the engine's configured segment
// and aggregate tolerances so an explicit configuration reaches this gate too.
func CheckScriptWordBudgetWithTolerances(text string, plan *scriptpkg.ResolvedGenerationPlan, segmentTolerancePercent, totalTolerancePercent float64) ReportScriptBudget {
	aggregate := CheckWordBudgetWithTolerance(text, effectiveScriptTargetWords(plan), totalTolerancePercent)
	if plan != nil && (plan.MinTotalWords > 0 || plan.MaxTotalWords > 0) {
		aggregate = checkExplicitTotalBudget(text, plan)
	}
	report := ReportScriptBudget{
		Aggregate: aggregate,
		Pass:      aggregate.Pass,
	}
	if plan == nil || len(plan.Segments) == 0 {
		return report
	}
	paragraphs := splitBudgetParagraphs(text)
	if len(paragraphs) != len(plan.Segments) {
		return report
	}
	report.SceneSplit = true
	for i, segment := range plan.Segments {
		target := sceneBudgetTarget(segment, plan)
		if target <= 0 {
			continue
		}
		sceneReport := CheckWordBudgetWithTolerance(paragraphs[i], target, segmentTolerancePercent)
		report.Scenes = append(report.Scenes, sceneReport)
		if !sceneReport.Pass {
			report.Pass = false
		}
	}
	return report
}

// checkExplicitTotalBudget evaluates min_total_words/max_total_words as a hard
// window. The tolerance formula is deliberately NOT applied: a declared total
// is an editorial contract ("epilogue 500-800 words"), and 40% of 800 would
// still accept the 1,787-word epilogue the contract exists to stop.
func checkExplicitTotalBudget(text string, plan *scriptpkg.ResolvedGenerationPlan) ReportBudget {
	words := textutil.CountWords(text)
	minWords, maxWords := plan.MinTotalWords, plan.MaxTotalWords
	target := effectiveScriptTargetWords(plan)
	if target <= 0 {
		target = maxWords
	}
	if target <= 0 {
		target = minWords
	}
	pass := (minWords <= 0 || words >= minWords) && (maxWords <= 0 || words <= maxWords)
	deviation := 0.0
	if target > 0 {
		deviation = float64(words-target) / float64(target) * 100.0
	}
	return ReportBudget{
		TargetWords: target, ActualWords: words, Pass: pass,
		DeviationPercent: deviation, MinWords: minWords, MaxWords: maxWords,
	}
}

// planHasExplicitTotalBounds reports whether the plan declared a total word
// contract. Such a contract always fails closed, independent of the
// observational default policy.
func planHasExplicitTotalBounds(plan *scriptpkg.ResolvedGenerationPlan) bool {
	return plan != nil && (plan.MinTotalWords > 0 || plan.MaxTotalWords > 0)
}

// effectiveSegmentTargetWords resolves the budget of ONE segment using the
// canonical fallback chain: segment.TargetWords → plan.SegmentWords →
// plan.TargetWords → 80. It is the per-scene companion of
// effectiveScriptTargetWords; never use it to gate the whole output.
func effectiveSegmentTargetWords(segment scriptpkg.ScriptSegment, plan *scriptpkg.ResolvedGenerationPlan) int {
	if segment.TargetWords > 0 {
		return segment.TargetWords
	}
	if plan != nil {
		if plan.SegmentWords > 0 {
			return plan.SegmentWords
		}
		if plan.TargetWords > 0 {
			return plan.TargetWords
		}
	}
	return 80
}

// effectiveScriptTargetWords resolves the budget of the WHOLE script: the sum
// of the explicit per-segment TargetWords. When no segment declares a target,
// it falls back to plan.TargetWords, then SegmentWords×segments, then the
// canonical 80-word default per segment. Zero is returned only for a plan with
// no segments and no target at all (no gate configured).
func effectiveScriptTargetWords(plan *scriptpkg.ResolvedGenerationPlan) int {
	if plan == nil {
		return 0
	}
	if len(plan.Segments) == 1 {
		// A single-segment script has no distinction between the scene budget
		// and the script budget: use the segment chain so SegmentWords wins
		// over a looser plan.TargetWords.
		return effectiveSegmentTargetWords(plan.Segments[0], plan)
	}
	total := 0
	for _, segment := range plan.Segments {
		if segment.TargetWords > 0 {
			total += segment.TargetWords
		}
	}
	if total > 0 {
		return total
	}
	if plan.TargetWords > 0 {
		return plan.TargetWords
	}
	if len(plan.Segments) > 0 {
		if plan.SegmentWords > 0 {
			return plan.SegmentWords * len(plan.Segments)
		}
		return 80 * len(plan.Segments)
	}
	return 0
}

// sceneBudgetTarget returns the explicit per-scene target used for the
// per-scene report. A multi-segment plan whose only budget is plan.TargetWords
// is deliberately skipped: that number describes the whole script and would
// flag every scene as wildly under budget. The aggregate check still covers it.
func sceneBudgetTarget(segment scriptpkg.ScriptSegment, plan *scriptpkg.ResolvedGenerationPlan) int {
	if segment.TargetWords > 0 {
		return segment.TargetWords
	}
	if len(plan.Segments) == 1 {
		return effectiveSegmentTargetWords(segment, plan)
	}
	if plan.SegmentWords > 0 {
		return plan.SegmentWords
	}
	return 0
}

// splitBudgetParagraphs maps assembled plain text back to scene paragraphs.
// The canonical assembler joins sanitized scene paragraphs with a blank line,
// so the mapping is exact only when the counts match; the caller checks that.
func splitBudgetParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	parts := strings.Split(text, "\n\n")
	paragraphs := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			paragraphs = append(paragraphs, part)
		}
	}
	return paragraphs
}

// WordBudgetPolicy returns the configured policy. Unknown or empty values
// resolve to the safe historical default ("warn") instead of silently
// switching production to fail-closed.
func WordBudgetPolicy() string {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(EnvWordBudgetPolicy)))
	if raw == "" {
		raw = strings.ToLower(strings.TrimSpace(os.Getenv(legacyWordBudgetPolicy)))
	}
	switch raw {
	case WordBudgetPolicyStrict, "enforce", "fail", "fail_closed":
		return WordBudgetPolicyStrict
	default:
		return WordBudgetPolicyWarn
	}
}

// enforceWordBudget logs the aggregate/scene reports and, under the strict
// policy, turns a failed gate into a typed error so the run fails closed
// instead of shipping an over-budget script.
func (e *Engine) enforceWordBudget(plan *scriptpkg.ResolvedGenerationPlan, text string) error {
	settings := segmentValidationSettings{
		segmentTolerancePercent: defaultSegmentWordsTolerancePercent,
		totalTolerancePercent:   defaultTotalWordsTolerancePercent,
	}
	if e != nil {
		settings = e.segmentSettings()
	}
	report := CheckScriptWordBudgetWithTolerances(text, plan, settings.segmentTolerancePercent, settings.totalTolerancePercent)
	if e != nil && e.log != nil {
		fields := []zap.Field{
			zap.Int("target_words", report.Aggregate.TargetWords),
			zap.Int("actual_words", report.Aggregate.ActualWords),
			zap.Int("effective_min_words", scriptpkg.ToleranceFloorWords(report.Aggregate.TargetWords, settings.totalTolerancePercent)),
			zap.Float64("deviation_percent", report.Aggregate.DeviationPercent),
			zap.Float64("tolerance_percent", settings.totalTolerancePercent),
			zap.String("word_budget_policy", "segment_words_tolerance"),
			zap.Bool("scene_split", report.SceneSplit),
			zap.Int("scene_reports", len(report.Scenes)),
		}
		for i, scene := range report.Scenes {
			if scene.Pass {
				continue
			}
			fields = append(fields,
				zap.Int("scene_index", i),
				zap.Int("scene_target_words", scene.TargetWords),
				zap.Int("scene_effective_min_words", scriptpkg.ToleranceFloorWords(scene.TargetWords, settings.segmentTolerancePercent)),
				zap.Int("scene_actual_words", scene.ActualWords),
				zap.Float64("scene_deviation_percent", scene.DeviationPercent),
			)
			break
		}
		if report.Pass {
			e.log.Info("engine: word-budget gate PASS", fields...)
		} else {
			e.log.Warn("engine: word-budget gate FAIL", fields...)
		}
	}
	explicitTotal := planHasExplicitTotalBounds(plan)
	if report.Pass || (WordBudgetPolicy() != WordBudgetPolicyStrict && !explicitTotal) {
		return nil
	}
	itemID := ""
	if plan != nil {
		itemID = plan.ID
	}
	details := []string{"aggregate or explicit scene word budget is outside the configured tolerance window"}
	if explicitTotal {
		details = []string{fmt.Sprintf("total words=%d outside explicit contract [%d,%d]",
			report.Aggregate.ActualWords, report.Aggregate.MinWords, report.Aggregate.MaxWords)}
	}
	return &scriptpkg.WordBudgetError{
		ItemID:           itemID,
		TargetWords:      report.Aggregate.TargetWords,
		ActualWords:      report.Aggregate.ActualWords,
		DeviationPercent: report.Aggregate.DeviationPercent,
		Details:          append(details, blockWordDetails(plan, text)...),
	}
}

// blockWordDetails names each block's count so a rejected total is actionable
// from the job error alone (the 2026-12-06 epilogue needed a manual jq on
// script.json to find which blocks caused 1,787 words).
func blockWordDetails(plan *scriptpkg.ResolvedGenerationPlan, text string) []string {
	if plan == nil || len(plan.Segments) == 0 {
		return nil
	}
	paragraphs := splitBudgetParagraphs(text)
	if len(paragraphs) != len(plan.Segments) {
		return nil
	}
	details := make([]string, 0, len(plan.Segments))
	for i, segment := range plan.Segments {
		id := segment.ID
		if id == "" {
			id = fmt.Sprintf("segment-%d", i)
		}
		details = append(details, fmt.Sprintf("%s=%d words", id, textutil.CountWords(paragraphs[i])))
	}
	return details
}
