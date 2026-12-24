package gencore

import (
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// segmentCandidateDraft normalizes one model response into the single
// editorial paragraph this request owns.
//
// This request owns exactly one editorial segment. Models may still insert an
// internal blank line, so those fragments are collapsed into one deterministic
// paragraph; the fragments cannot contain another segment because the request
// carries only this segment's evidence.
//
// Ticket 53: a draft that talks about the narration instead of the facts is not
// publishable, but failing the whole job over a sentence is worse, so meta
// sentences are dropped before validation and the word budget then decides
// whether a repair is needed. Returns nil when nothing publishable survives.
func segmentCandidateDraft(result *ports.GenerationResult) []string {
	candidate := splitGeneratedSegmentParagraphs(result.Script)
	if len(candidate) > 1 {
		candidate = []string{strings.Join(candidate, " ")}
	}
	if len(candidate) == 1 {
		candidate[0] = stripGeneratedMetaCommentary(candidate[0])
		if strings.TrimSpace(candidate[0]) == "" {
			return nil
		}
		// QT-02 / QT-05: se il draft resta pieno di policy o si ripete, non è
		// pubblicabile: il chiamante lo tratta come bozza non valida e riprova.
		if tooMuchMeta(candidate[0]) || tooMuchRepetition(candidate[0]) {
			return nil
		}
	}
	return candidate
}

// exhaustedAttemptState is the per-segment history the last attempt decides on.
type exhaustedAttemptState struct {
	lastValidCandidate string
	lastValidWords     int
	lastCandidate      string
	lastWords          int
	lastReasons        []string
}

// exhaustedAttemptOutcome decides the last-attempt result: keep the last valid
// draft, accept a bounded soft floor, or return the terminal validation error.
func (e *Engine) exhaustedAttemptOutcome(plan *scriptpkg.ResolvedGenerationPlan, index int, segment scriptpkg.ScriptSegment, budget segmentBudget, state exhaustedAttemptState, ledger *softFloorLedger) (string, error) {
	if state.lastValidCandidate != "" {
		if e.log != nil {
			e.log.Warn("segment kept the last valid draft after a failed soft-target expansion",
				zap.String("segment_id", segmentIdentity(segment, index)),
				zap.Int("actual_words", state.lastValidWords),
				zap.Int("target_words", budget.Target))
		}
		return state.lastValidCandidate, nil
	}
	if softFloorAcceptable(plan, budget, state.lastWords, state.lastReasons) && ledger.tryConsume(index) {
		if e.log != nil {
			e.log.Warn("segment accepted bounded word soft floor",
				zap.String("segment_id", segmentIdentity(segment, index)),
				zap.Int("actual_words", state.lastWords),
				zap.Int("effective_min_words", budget.Min),
				zap.Int("requested_min_words", budget.RequestedMin),
				zap.Int("deficit_words", budget.RequestedMin-state.lastWords),
				zap.String("word_budget_policy", "soft_floor"),
				zap.Int("soft_floor_used", ledger.Used()),
				zap.Int("soft_floor_max", ledger.Max()),
				zap.String("model", plan.Model))
		}
		return state.lastCandidate, nil
	}
	reasons := "none"
	if len(state.lastReasons) > 0 {
		reasons = strings.Join(state.lastReasons, "; ")
	}
	return "", fmt.Errorf("%w: segment[%d] did not produce one valid paragraph (target=%d words, minimum=%d, requested_minimum=%d, maximum=%d; reasons=%s)", scriptpkg.ErrSegmentValidationFailed, index, budget.Target, budget.Min, budget.RequestedMin, budget.Max, reasons)
}

// sourceTextFallbackOutcome recovers a non-clip segment with the editorial
// source text when generation was exhausted. Per-segment source_text is
// editorial context, not finished narration: repeating it to hit the target
// would publish the brief instead of the script, so plan-level source text is
// used only when this segment has no own brief.
func (e *Engine) sourceTextFallbackOutcome(plan *scriptpkg.ResolvedGenerationPlan, segmentPlan *scriptpkg.ResolvedGenerationPlan, index int, segment scriptpkg.ScriptSegment, settings segmentValidationSettings, requestSourceText string, budget segmentBudget, result *ports.GenerationResult) (segmentOutput, bool) {
	if plan.ClipEvidence != nil {
		return segmentOutput{}, false
	}
	fallbackSource := ""
	if strings.TrimSpace(segment.SourceText) == "" {
		fallbackSource = strings.TrimSpace(requestSourceText)
	}
	if fallbackSource == "" {
		return segmentOutput{}, false
	}
	fallback := sourceTextFallbackParagraph(fallbackSource, budget)
	if fallback == "" || !validateSegmentTexts(segmentPlan, []string{fallback}, settings).Valid {
		return segmentOutput{}, false
	}
	fallbackResult := result
	if fallbackResult == nil {
		fallbackResult = &ports.GenerationResult{}
	}
	fallbackCopy := *fallbackResult
	fallbackCopy.Script = fallback
	fallbackCopy.WordCount = textutil.CountWords(fallback)
	fallbackCopy.GenerationSource = "source_text_fallback"
	observability.ScriptFallbackUsedTotal.WithLabelValues("segment_validation_source_text").Inc()
	if e.log != nil {
		e.log.Warn("segment validation exhausted; used source-text fallback paragraph",
			zap.String("segment_id", segmentIdentity(segment, index)))
	}
	return segmentOutput{index: index, result: &fallbackCopy, text: fallback}, true
}
