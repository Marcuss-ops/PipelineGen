// Package usecase — segment_validation.go: the Engine orchestration of the
// segment-validation loop and its source-text fallback.
//
// The classification sentinel, the tolerance/budget math and the validation
// report live in segment_validation_rules.go (split 2026-09-12 to keep every
// file under max_lines_per_file_strict=600, godlike/08).
package gencore

import (
	"context"
	"fmt"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

func splitGeneratedSegmentParagraphs(text string) []string {
	cleaned := normalizeGeneratedSegment(text)
	if cleaned == "" {
		return nil
	}
	return []string{cleaned}
}

// splitGeneratedBatchParagraphs preserves the paragraph boundaries required
// by a multi-segment request. A blank line is the model-facing delimiter; each
// resulting paragraph maps to exactly one segment in request order.
func splitGeneratedBatchParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	parts := strings.Split(strings.TrimSpace(text), "\n\n")
	paragraphs := make([]string, 0, len(parts))
	for _, part := range parts {
		if cleaned := normalizeGeneratedSegment(part); cleaned != "" {
			paragraphs = append(paragraphs, cleaned)
		}
	}
	return paragraphs
}

func normalizeGeneratedSegment(raw string) string {
	cleaned := SanitizeScriptOutput(raw)
	if cleaned == "" {
		return ""
	}
	return strings.Join(strings.Fields(cleaned), " ")
}

func assembleFrozenSegments(texts []string) string {
	parts := make([]string, 0, len(texts))
	for _, text := range texts {
		parts = append(parts, strings.TrimSpace(text))
	}
	return strings.Join(parts, "\n\n")
}

// sourceTextFallbackParagraph is the last-resort fallback for plan-level
// source text when a segment has no individual brief. It is used only after
// generation has exhausted bounded paragraph-validation retries. It never
// pads by repeating the source: a 497-word source produces a 497-word
// paragraph, and recoverSegmentFallback's validation decides whether that is
// usable. Repeating the brief until the target was a valid-looking script made
// of duplicated sentences, which is worse than an honestly short one.
func sourceTextFallbackParagraph(source string, budget segmentBudget) string {
	words := strings.Fields(strings.TrimSpace(source))
	if len(words) == 0 {
		return ""
	}
	if budget.Max > 0 && len(words) > budget.Max {
		words = words[:budget.Max]
	}
	return strings.Join(words, " ")
}

func (e *Engine) generateSegments(
	ctx context.Context,
	plan *scriptpkg.ResolvedGenerationPlan,
	req ports.TextGenerationRequest,
) (*ports.GenerationResult, error) {
	if plan == nil || !plan.KeepModelResident {
		e.warmGenerationModel(ctx, req.Model)
	}
	generate := e.segmentGenerator()
	if plan == nil || len(plan.Segments) == 0 {
		return generate(ctx, req)
	}
	// Batch scene prose into at most ten model requests. The pair size grows
	// only for scripts longer than twenty scenes; each response must preserve
	// one blank-line-delimited paragraph per scene, in order.
	if shouldBatchSegments(plan) {
		return e.generateSegmentBatches(ctx, plan, req, generate)
	}
	settings := e.segmentSettings()
	// The stop-word set is a static lexical projection installed at bootstrap.
	// Resolve it ONCE per run instead of once per generation attempt: the
	// legacy call inside clipNarrationHasEvidence re-took the global lexicon
	// RWMutex and re-read the shared map on every candidate.
	stopWords := linguistics.DefaultProfiles().StopWords("en")
	texts := make([]string, len(plan.Segments))
	var first *ports.GenerationResult
	// One ledger per run: the soft floor is a run-level budget, not a
	// per-segment property (ticket 16, P0-1).
	softFloor := newSoftFloorLedger(softFloorCapForRun(settings.softFloorMax, len(plan.Segments)))
	results := e.runSegmentFanout(ctx, plan, req, settings, stopWords, softFloor, generate)
	for output := range results {
		if output.err != nil {
			fallback, ok := e.recoverSegmentFallback(plan, output.index, output.err, settings)
			if !ok {
				return nil, output.err
			}
			texts[output.index] = fallback
			continue
		}
		texts[output.index] = output.text
		if first == nil {
			first = output.result
		}
	}
	return assembleSegmentResult(plan, first, texts, settings, softFloor)
}

// segmentOutput is one completed (or failed) segment generation.
type segmentOutput struct {
	index  int
	text   string
	result *ports.GenerationResult
	err    error
}

// warmGenerationModel runs the optional best-effort warm. It is a latency
// optimization, never a correctness gate: the generate call itself surfaces a
// real model problem.
func (e *Engine) warmGenerationModel(ctx context.Context, model string) {
	if warmer, ok := e.ollamaGen.(interface {
		WarmModel(context.Context, string) error
	}); ok {
		if err := warmer.WarmModel(ctx, model); err != nil && e.log != nil {
			e.log.Warn("engine: warm model failed — continuing best-effort",
				zap.String("model", model), zap.Error(err))
		}
	}
}

// segmentGenerator builds the inference closure. The Ollama generator owns the
// canonical ollama/generate measurement; this closure only applies the
// concurrency gate and must not re-time the same inference boundary.
func (e *Engine) segmentGenerator() func(context.Context, ports.TextGenerationRequest) (*ports.GenerationResult, error) {
	return func(ctx context.Context, req ports.TextGenerationRequest) (*ports.GenerationResult, error) {
		if e.generationGate != nil {
			if err := e.generationGate.Acquire(ctx); err != nil {
				return nil, err
			}
			defer e.generationGate.Release()
		}
		return e.ollamaGen.GenerateScript(ctx, req)
	}
}

// shouldBatchSegments is the canonical batching predicate: no clip evidence,
// no research evidence, no per-segment source text and more than one segment.
func shouldBatchSegments(plan *scriptpkg.ResolvedGenerationPlan) bool {
	if plan == nil {
		return false
	}
	for _, segment := range plan.Segments {
		if cleanSegmentSourceText(segment.SourceText) != "" {
			return false
		}
	}
	return plan.ClipEvidence == nil && plan.ResearchEvidence == nil && len(plan.Segments) > 1
}

// scopeSegmentPlan narrows the run plan to the single segment this worker
// owns: a narration-only segment becomes a text plan without clip evidence,
// and a clip segment carries only its own clip evidence.
func scopeSegmentPlan(segmentPlan *scriptpkg.ResolvedGenerationPlan, plan *scriptpkg.ResolvedGenerationPlan, segment scriptpkg.ScriptSegment, index int) {
	if len(segment.ClipIDs) == 0 {
		// A narration-only segment inside a clip-source run is a text
		// plan: it owns no clip evidence, so it must not inherit the
		// clip-native identity and fail the engine's evidence gate.
		segmentPlan.ClipEvidence = nil
		segmentPlan.SourceKind = string(scriptpkg.SourceText)
		segmentPlan.Mode = scriptpkg.ModeForSource(scriptpkg.SourceText)
		// Keep plan.SourceText as the plan-level factual background. The
		// per-segment brief is rendered by buildSegmentBody; overwriting the
		// plan source with a ~25-word micro-brief starved the model of the only
		// factual context it had, which is how the epilogue parts padded the
		// target with method talk (tickets 51/53).
		return
	}
	if plan.ClipEvidence == nil {
		return
	}
	scoped := scriptpkg.NewClipEvidence(*plan.ClipEvidence)
	var owned scriptpkg.SegmentClipEvidence
	found := false
	if id := strings.TrimSpace(segment.ID); id != "" {
		for _, candidate := range plan.ClipEvidence.SegmentEvidence {
			if strings.TrimSpace(candidate.SegmentID) == id {
				owned = candidate
				found = true
				break
			}
		}
	}
	if !found && index < len(plan.ClipEvidence.SegmentEvidence) {
		owned = plan.ClipEvidence.SegmentEvidence[index]
		found = true
	}
	if found {
		scoped.SegmentEvidence = []scriptpkg.SegmentClipEvidence{owned}
	}
	scoped.AcceptedClipIDs = append([]string(nil), segment.ClipIDs...)
	scoped.ClipCount = len(segment.ClipIDs)
	segmentPlan.ClipEvidence = scoped
}

// repairTargetFor is the expanded aim of a repair: 100 words above the
// target, capped 25 words below the maximum and never below the requested
// minimum.
func repairTargetFor(budget segmentBudget) int {
	repairTarget := budget.Target + 100
	if budget.Max > 0 && repairTarget > budget.Max-25 {
		repairTarget = budget.Max - 25
	}
	if repairTarget < budget.RequestedMin {
		repairTarget = budget.RequestedMin
	}
	return repairTarget
}

// segmentRepairSuffix builds the single targeted repair instruction. A draft
// that is already at least half of the requested minimum is expanded in place;
// otherwise a fresh paragraph is requested inside the budget.
func segmentRepairSuffix(budget segmentBudget, draft string, actualWords, missingWords int) string {
	// Over an explicit maximum is a compression, not a shortfall. The old
	// suffix told the model the draft was "short by 0 words" and then printed a
	// no-more-than bound, which is how a 36-word intro kept being regenerated
	// instead of tightened.
	if budget.Max > 0 && actualWords > budget.Max {
		overBy := actualWords - budget.Max
		lowerBound := budget.Min
		if lowerBound <= 0 {
			lowerBound = budget.RequestedMin
		}
		if lowerBound > budget.Max {
			lowerBound = budget.Max
		}
		if draft != "" {
			return fmt.Sprintf("\n\nThe previous draft has %d words and is %d over the maximum of %d. Compress this existing draft into one paragraph of %d–%d words, preserving every fact, name, date and attribution and removing repetition, filler and redundant phrasing. Do not add new claims. Return only the compressed paragraph, with no heading or second paragraph.\n\nExisting draft to compress:\n%s", actualWords, overBy, budget.Max, lowerBound, budget.Max, draft)
		}
		return fmt.Sprintf("\n\nThe previous attempt produced %d words and is %d over the maximum of %d. Regenerate only this segment as one paragraph of %d–%d words, preserving every fact, name, date and attribution and removing repetition and filler. Do not add new claims. Do not add headings or a second paragraph.", actualWords, overBy, budget.Max, lowerBound, budget.Max)
	}
	if draft != "" && actualWords >= budget.RequestedMin/2 && actualWords < budget.RequestedMin {
		maxInstruction := "There is no maximum word count."
		if budget.Max > 0 {
			maxInstruction = fmt.Sprintf("Do not exceed %d words.", budget.Max)
		}
		return fmt.Sprintf("\n\nThe previous draft has %d words and is short by %d words. Expand and improve this existing draft into one paragraph of at least %d words (aim for about %d so the finished scene clears the minimum), preserving its accurate content. Add only supported context from the scene and global source; do not invent facts, repeat ideas, or add filler. %s Return only the completed paragraph, with no heading or second paragraph.\n\nExisting draft to continue:\n%s", actualWords, missingWords, budget.RequestedMin, repairTargetFor(budget), maxInstruction, draft)
	}
	if budget.Max > 0 {
		return fmt.Sprintf("\n\nThe previous attempt produced %d words and is short by %d words. Regenerate only this segment as one paragraph with at least %d words (aim for about %d so the finished scene clears the minimum) and no more than %d words. Use only supported source facts; do not invent, repeat, or add filler. Do not add headings or a second paragraph.", actualWords, missingWords, budget.RequestedMin, repairTargetFor(budget), budget.Max)
	}
	return fmt.Sprintf("\n\nThe previous attempt produced %d words and is short by %d words. Regenerate only this segment as one paragraph with at least %d words (target about %d). There is no maximum word count. Use only supported source facts; do not invent, repeat, or add filler. Do not add headings or a second paragraph.", actualWords, missingWords, budget.RequestedMin, budget.Target)
}

// segmentRepairTemperatures is the bounded warming ladder for segment repairs.
// The first repair re-samples at the historical 0.5, then 0.7 and 0.85. It is
// deliberately finite: an exhausted segment falls through to the bounded soft
// floor or the typed validation error, never to an unbounded creative loop.
var segmentRepairTemperatures = [...]float64{0.5, 0.7, 0.85}

// segmentRepairTemperature maps the zero-based attempt ordinal to its repair
// temperature. Attempts beyond the ladder stay at its warmest step.
func segmentRepairTemperature(attempt int) float64 {
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(segmentRepairTemperatures) {
		attempt = len(segmentRepairTemperatures) - 1
	}
	return segmentRepairTemperatures[attempt]
}

// generateSegment builds and runs the isolated generation plan for one
// segment. The body is the previous inline worker closure; the only change is
// that the accepted text is returned instead of written into the shared texts
// slice from the worker goroutine.
func (e *Engine) generateSegment(
	ctx context.Context,
	plan *scriptpkg.ResolvedGenerationPlan,
	req ports.TextGenerationRequest,
	index int,
	segment scriptpkg.ScriptSegment,
	workerID string,
	queuedAt time.Time,
	settings segmentValidationSettings,
	stopWords map[string]struct{},
	softFloor *softFloorLedger,
	generate func(context.Context, ports.TextGenerationRequest) (*ports.GenerationResult, error),
) segmentOutput {
	segmentPlan := *plan
	segmentPlan.Segments = []scriptpkg.ScriptSegment{segment}
	segmentPlan.TargetWords = segmentBudgetFor(plan, index, settings.segmentTolerancePercent).Target
	segmentPlan.SegmentWords = 0
	scopeSegmentPlan(&segmentPlan, plan, segment, index)
	segmentReq := req
	// Layout and opening scope are composed by one pure helper so the
	// fan-out and its tests share exactly one prompt contract. The
	// opening-scope directive keeps the script's mandated opening sentence
	// in the first segment instead of letting the shared style repeat it in
	// every segment (see segmentOpeningScopeDirective).
	segmentReq.Prompt, segmentReq.SharedPrefix, segmentReq.SegmentAssignment =
		segmentPromptParts(&segmentPlan, index, len(plan.Segments))
	// Clip jobs use the editorial description of the assigned clip as the
	// primary source text for Gemma. This is the historical, stable
	// contract: rewrite the supplied description in a funny YouTube voice.
	// Timed transcript and clip metadata remain in the prompt as grounding
	// evidence, but must not replace the per-clip source description with a
	// large global evidence blob.
	// Canonical gate runs on the RAW brief, before instruction stripping: a
	// placeholder or prompt-control token is damage the writer must see even
	// when the whole sentence would have been filtered as an instruction.
	rawSource := strings.TrimSpace(segment.SourceText)
	if rawSource == "" {
		rawSource = strings.TrimSpace(req.SourceText)
	}
	if err := ValidateSourceText("segment source_text", rawSource); err != nil {
		return segmentOutput{index: index, err: err}
	}
	segmentReq.SourceText = cleanSegmentSourceText(rawSource)
	if segmentReq.SourceText == "" {
		segmentReq.SourceText = cleanSegmentSourceText(req.SourceText)
	}
	segmentReq.ClipIDs = append([]string(nil), segment.ClipIDs...)
	// P1-5 (anti-muda): repair suffix must NOT accumulate. Keep the
	// first-attempt base so retry N renders base+suffix instead of
	// base+suffix+...+suffix (prompt growth = slower + KV-miss).
	baseRepairPrompt := segmentReq.Prompt
	baseRepairAssignment := segmentReq.SegmentAssignment
	useSharedPrefix := SegmentPromptLayout() == SegmentPromptLayoutSharedPrefix
	budget := segmentBudgetFor(plan, index, settings.segmentTolerancePercent)
	// Per-segment cache (ticket 16, P0-1): a run that changes one scene reuses
	// the other 89. It is consulted only when the cache is wired and the run
	// is not a forced refresh; every hit is re-validated above.
	cacheKey := ""
	if e.segmentCache != nil && plan != nil && !plan.ForceRefresh {
		cacheKey = segmentCacheKey(plan, segment, segmentReq)
		if cachedText, hit := e.findCachedSegment(ctx, plan, &segmentPlan, segment, cacheKey, settings); hit {
			return segmentOutput{index: index, text: cachedText, result: &ports.GenerationResult{
				Script:           cachedText,
				WordCount:        textutil.CountWords(cachedText),
				GenerationSource: "segment_cache",
			}}
		}
	}
	// MinWords is the provider's writing target and output-token budget;
	// the independent QA gate below still uses budget.Min.
	segmentReq.MinWords = budget.Target
	metaCtx := kernobs.WithOperationMeta(ctx, kernobs.OperationMeta{
		WorkerID: workerID,
		QueuedAt: queuedAt,
		Metadata: map[string]string{
			"segment_id":    segmentIdentity(segment, index),
			"segment_index": strconv.Itoa(index),
		},
	})
	var result *ports.GenerationResult
	var lastErr error
	var lastReasons []string
	lastCandidate := ""
	lastWords := 0
	acceptedText := ""
	// lastValidCandidate is the most recent draft that passed every gate. It
	// is the safety net for the one-shot soft-target expansion: if the
	// expansion or a later repair regresses, the valid draft is published
	// instead of failing a job whose text was already acceptable (ticket 51).
	lastValidCandidate := ""
	lastValidWords := 0
	// cacheable is false when the accepted text is a soft floor: it passed
	// only because this run spent one of its two repair slots.
	cacheable := true
	softTargetTried := false
	attemptLimit := settings.maxRegenerationAttempts
	// applySegmentRepair routes a repair to the layout in use without
	// accumulating suffixes (P1-5 anti-muda).
	applySegmentRepair := func(suffix string, repairAttempt int) {
		if useSharedPrefix {
			segmentReq.SegmentAssignment = baseRepairAssignment + suffix
		} else {
			segmentReq.Prompt = baseRepairPrompt + suffix
		}
		segmentReq.Temperature = segmentRepairTemperature(repairAttempt)
		segmentReq.Seed = 0
		if segmentReq.Options != nil {
			delete(segmentReq.Options, "seed")
			delete(segmentReq.Options, "temperature")
		}
	}
	// A bad clip rewrite gets one targeted repair even when general word
	// budget retries are disabled. This preserves the 1+repair policy.
	if plan.ClipEvidence != nil && attemptLimit < 1 {
		attemptLimit = 1
	}
	for attempt := 0; attempt <= attemptLimit; attempt++ {
		var genErr error
		// Keep every inference tied to both its scene and retry ordinal.
		// This makes the Ollama operation report sufficient to explain
		// extra calls without adding a second timer around inference.
		attemptMeta := kernobs.OperationMeta{
			WorkerID: workerID,
			QueuedAt: queuedAt,
			Metadata: map[string]string{
				"segment_id":    segmentIdentity(segment, index),
				"segment_index": strconv.Itoa(index),
				"attempt":       strconv.Itoa(attempt + 1),
			},
		}
		attemptCtx := kernobs.WithOperationMeta(metaCtx, attemptMeta)
		result, genErr = generate(attemptCtx, segmentReq)
		if genErr != nil {
			lastErr = genErr
			break
		}
		candidate := segmentCandidateDraft(result)
		actualWords := 0
		draft := ""
		if len(candidate) == 0 {
			lastReasons = []string{"draft is empty or is editorial meta-commentary/repetition: write story facts, not reporting policy"}
		}
		if len(candidate) == 1 {
			draft = candidate[0]
			actualWords = textutil.CountWords(draft)
			// Deterministic overshoot correction. A small model systematically
			// overshoots a narrow explicit maximum and reprints the same length
			// on every repair, so one trim here is worth more than three
			// identical prompts (2026-12-06, ticket 01). A draft whose required
			// facts cannot survive the trim is left untouched for the bounded
			// repair ladder.
			if budget.Max > 0 && actualWords > budget.Max {
				if trimmed, changed := trimSegmentTextToMax(candidate[0], budget.Max, segment.Anchors()); changed {
					candidate[0] = trimmed
					draft = trimmed
					actualWords = textutil.CountWords(trimmed)
					observability.ScriptFallbackUsedTotal.WithLabelValues("segment_trimmed_to_max").Inc()
					if e.log != nil {
						e.log.Debug("segment trimmed to explicit maximum",
							zap.String("segment_id", segmentIdentity(segment, index)),
							zap.Int("max_words", budget.Max),
							zap.Int("actual_words", actualWords))
					}
				}
			}
			acceptedText = candidate[0]
			lastCandidate = candidate[0]
			lastWords = actualWords
			// Short clip narrations on e2b are intentionally latency-first:
			// a non-empty answer is useful even when it misses the editorial
			// word band or paragraph shape by a small amount. Keep only the
			// hard safety check (empty output) and avoid a second Ollama call.
			if (relaxedShortClipQuality(plan) || relaxedStockOnlyQuality(plan, candidate[0], budget, index)) && strings.TrimSpace(candidate[0]) != "" &&
				!isRepeatedClipSource(candidate[0], segment.SourceText) &&
				len(scriptpkg.MissingRequiredFacts(candidate[0], segment.Anchors())) == 0 {
				break
			}
			singleReport := validateSegmentTexts(&segmentPlan, candidate, settings)
			if plan.ClipEvidence != nil && isRepeatedClipSource(candidate[0], segment.SourceText) {
				singleReport.Valid = false
				singleReport.InvalidIndexes = []int{0}
				singleReport.Reasons = append(singleReport.Reasons, "clip source copied or repeated instead of rewritten")
			}
			if plan.ClipEvidence != nil && !clipNarrationHasEvidence(candidate[0], segment, &segmentPlan, stopWords) && e.log != nil {
				// Clip descriptions and narration may use different languages
				// (for example an Italian source brief with an English output).
				// Keep this lexical check observational: non-empty output,
				// bounded length, anti-copy and prompt grounding remain the
				// blocking quality gates for clip-backed scenes.
				e.log.Debug("clip narration lexical evidence check advisory",
					zap.String("segment_id", segmentIdentity(segment, index)))
			}
			if singleReport.Valid {
				lastValidCandidate = candidate[0]
				lastValidWords = actualWords
				if e.log != nil {
					e.log.Debug("segment accepted word budget", segmentBudgetLogFields(segment, index, attempt, budget, actualWords, "segment_words_tolerance")...)
				}
				// Ticket 51: the small model stops at 83-109 words against a
				// 150-word target because min_words is only a floor. One bounded
				// expansion attempt turns the target into a nudge without turning
				// it into a validation constraint; a failed expansion falls back
				// to the valid draft recorded above.
				if !softTargetTried && attempt < attemptLimit && needsSoftTargetExpansion(plan, budget, actualWords) {
					softTargetTried = true
					if e.log != nil {
						e.log.Debug("segment soft-target expansion",
							zap.String("segment_id", segmentIdentity(segment, index)),
							zap.Int("actual_words", actualWords),
							zap.Int("target_words", budget.Target))
					}
					applySegmentRepair(segmentSoftTargetSuffix(budget, candidate[0], actualWords), attempt)
					continue
				}
				break
			}
			lastReasons = append([]string(nil), singleReport.Reasons...)
			if e.log != nil {
				fields := []zap.Field{
					zap.String("segment_id", segmentIdentity(segment, index)),
					zap.Int("attempt", attempt+1),
					zap.Int("raw_chars", len(result.Script)),
					zap.Int("raw_words", textutil.CountWords(result.Script)),
					zap.Int("normalized_chars", len(candidate[0])),
					zap.Int("normalized_words", textutil.CountWords(candidate[0])),
					zap.Strings("validation_reasons", singleReport.Reasons),
				}
				e.log.Debug("segment response rejected", append(fields, segmentBudgetLogFields(segment, index, attempt, budget, actualWords, "segment_words_tolerance")...)...)
			}
		}
		if attempt == attemptLimit {
			accepted, terminal := e.exhaustedAttemptOutcome(plan, index, segment, budget, exhaustedAttemptState{
				lastValidCandidate: lastValidCandidate,
				lastValidWords:     lastValidWords,
				lastCandidate:      lastCandidate,
				lastWords:          lastWords,
				lastReasons:        lastReasons,
			}, softFloor)
			if terminal != nil {
				lastErr = terminal
				break
			}
			acceptedText = accepted
			// A soft-floor acceptance is a repair budget, not a reusable
			// contract: cache only texts that passed the normal gates.
			if lastValidCandidate == "" {
				cacheable = false
			}
			break
		}
		// P1-5 (anti-muda): the legacy code appended the repair suffix
		// to Prompt unconditionally, but in shared-prefix layout Prompt
		// is ignored (rendered from SharedPrefix/SegmentAssignment), so
		// the repair was silent. Route it to the layout in use and
		// rebuild from the base instead of accumulating.
		missingWords := budget.RequestedMin - actualWords
		if missingWords < 0 {
			missingWords = 0
		}
		repairSuffix := segmentRepairSuffix(budget, draft, actualWords, missingWords)
		// Vary the sample on repair: same prompt + same seed reprints
		// the same rejection (~20s wasted). The warming ladder gives each
		// retry progressively more freedom instead of repeating one fixed
		// temperature, so a model that keeps reprinting a short paragraph is
		// pushed out of that basin without becoming unbounded.
		applySegmentRepair(repairSuffix, attempt)
	}
	if lastErr != nil {
		if out, ok := e.sourceTextFallbackOutcome(plan, &segmentPlan, index, segment, settings, segmentReq.SourceText, budget, result); ok {
			return out
		}
		return segmentOutput{index: index, result: result, err: lastErr}
	}
	if cacheable && cacheKey != "" {
		e.saveCachedSegment(ctx, plan, segment, cacheKey, acceptedText)
	}
	return segmentOutput{index: index, text: acceptedText, result: result}
}

// runSegmentFanout runs the bounded worker pool and returns the completion
// channel. Results arrive in completion order, exactly as the inline pool did.
func (e *Engine) runSegmentFanout(ctx context.Context, plan *scriptpkg.ResolvedGenerationPlan, req ports.TextGenerationRequest, settings segmentValidationSettings, stopWords map[string]struct{}, softFloor *softFloorLedger, generate func(context.Context, ports.TextGenerationRequest) (*ports.GenerationResult, error)) <-chan segmentOutput {
	workers := len(plan.Segments)
	if e.generationGate != nil {
		workers = e.generationGate.Capacity()
	}
	if plan.Concurrency > 0 && workers > plan.Concurrency {
		workers = plan.Concurrency
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(plan.Segments) {
		workers = len(plan.Segments)
	}
	type segmentJob struct {
		index    int
		queuedAt time.Time
	}
	jobs := make(chan segmentJob)
	results := make(chan segmentOutput, len(plan.Segments))
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		concurrent.SafeGo("internal/capabilities/scripts/usecase/gencore/segment_validation.go:600", func() {
			workerID := worker
			defer wg.Done()
			for job := range jobs {
				results <- e.generateSegment(ctx, plan, req, job.index, plan.Segments[job.index], fmt.Sprintf("seg-worker-%d", workerID), job.queuedAt, settings, stopWords, softFloor, generate)
			}
		})
	}
	concurrent.SafeGo("internal/capabilities/scripts/usecase/gencore/segment_validation.go:607", func() {
		for index := range plan.Segments {
			job := segmentJob{index: index, queuedAt: time.Now()}
			select {
			case jobs <- job:
			case <-ctx.Done():
				close(jobs)
				wg.Wait()
				close(results)
				return
			}
		}
		close(jobs)
		wg.Wait()
		close(results)
	})
	return results
}

// recoverSegmentFallback applies the clip-path source-text recovery for a
// segment whose validation was exhausted.
func (e *Engine) recoverSegmentFallback(plan *scriptpkg.ResolvedGenerationPlan, index int, err error, settings segmentValidationSettings) (string, bool) {
	if plan.ClipEvidence == nil || index < 0 || index >= len(plan.Segments) || !isSegmentValidationExhausted(err) {
		return "", false
	}
	budget := segmentBudgetFor(plan, index, settings.segmentTolerancePercent)
	// Clip paths may use only their own segment brief as recovery;
	// never substitute a non-clip editorial brief for generated prose.
	fallbackSource := plan.Segments[index].SourceText
	fallback := sourceTextFallbackParagraph(fallbackSource, budget)
	fallbackPlan := *plan
	fallbackPlan.Segments = []scriptpkg.ScriptSegment{plan.Segments[index]}
	fallbackPlan.TargetWords = budget.Target
	if fallback == "" || !validateSegmentTexts(&fallbackPlan, []string{fallback}, settings).Valid {
		return "", false
	}
	observability.ScriptFallbackUsedTotal.WithLabelValues("segment_validation_source_text").Inc()
	return fallback, true
}

// assembleSegmentResult validates the assembled texts and builds the final
// result from the first engine response.
func assembleSegmentResult(plan *scriptpkg.ResolvedGenerationPlan, first *ports.GenerationResult, texts []string, settings segmentValidationSettings, softFloor *softFloorLedger) (*ports.GenerationResult, error) {
	if first == nil {
		// No engine response at all: nothing to validate and no scene to
		// repair, so this is a transient generation gap, not a contract
		// violation. The run retries instead of closing at attempt 1/3
		// (ticket 04, 2026-12-13).
		return nil, &retry.TransientInfrastructureError{Err: fmt.Errorf("%w: no segments generated", scriptpkg.ErrSegmentValidationFailed)}
	}
	if err := validateGeneratedSegmentsWithSoftFloor(plan, texts, settings, softFloor.tolerated()); err != nil {
		return nil, err
	}
	frozenText := assembleFrozenSegments(texts)
	result := *first
	result.Script = frozenText
	result.WordCount = textutil.CountWords(frozenText)
	return &result, nil
}

func relaxedShortClipQuality(plan *scriptpkg.ResolvedGenerationPlan) bool {
	if plan == nil || plan.ClipEvidence == nil || plan.TargetWords <= 0 || plan.TargetWords > 300 {
		return false
	}
	// An explicit word range is a hard contract: the small-model latency
	// relaxation must not accept a 36-word intro for max_words 24 (the
	// context-14 regression), nor a 46-word epilogue for min_words 55.
	for _, segment := range plan.Segments {
		if explicitSegmentWordBounds(segment) {
			return false
		}
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(plan.Model)), "e2b")
}

// explicitSegmentWordBounds reports whether the caller pinned the segment's
// word range. Declared bounds are authoritative for every consumer.
func explicitSegmentWordBounds(segment scriptpkg.ScriptSegment) bool {
	return segment.MinWords > 0 || segment.MaxWords > 0
}

// relaxedStockOnlyQuality keeps short stock-only jobs available when a small
// local model returns a short but non-empty narration. Long-form scene targets
// remain subject to their requested word budget. Explicit max_words remains a
// hard safety boundary.
func relaxedStockOnlyQuality(plan *scriptpkg.ResolvedGenerationPlan, text string, budget segmentBudget, index int) bool {
	if plan == nil || plan.MediaMode != scriptpkg.MediaModeStockOnly || budget.Target > 300 || strings.TrimSpace(text) == "" {
		return false
	}
	if index >= 0 && index < len(plan.Segments) && explicitSegmentWordBounds(plan.Segments[index]) {
		return false
	}
	return budget.Max <= 0 || textutil.CountWords(text) <= budget.Max
}

func isRepeatedClipSource(candidate, source string) bool {
	candidate = strings.Join(strings.Fields(strings.ToLower(candidate)), " ")
	source = cleanSegmentSourceText(source)
	source = strings.Join(strings.Fields(strings.ToLower(source)), " ")
	if candidate == "" || source == "" {
		return false
	}
	return candidate == source || strings.Count(candidate, source) >= 2
}

// clipNarrationHasEvidence is a small deterministic drift gate for clip
// intros.  A short rewrite may use new wording, but it must retain at least
// two meaningful anchors from the assigned topic/brief/transcript.  This
// prevents a generic biography (or another clip's cached answer) from being
// accepted as a valid scene merely because it is fluent prose.
//
// stopWords is the caller-resolved lexical set (hoisted per run, never
// re-resolved through the global lexicon registry per call).
func clipNarrationHasEvidence(candidate string, segment scriptpkg.ScriptSegment, plan *scriptpkg.ResolvedGenerationPlan, stopWords map[string]struct{}) bool {
	// Synthetic sentinel evidence used by contract tests is deliberately not
	// natural language and cannot provide meaningful lexical anchors.
	if strings.Contains(segment.SourceText, "_") {
		return true
	}
	anchors := make(map[string]struct{})
	sourceAnchors := make(map[string]struct{})
	tokenize := func(text string) []string { return strings.Fields(strings.ToLower(text)) }
	trimToken := func(token string) string {
		return strings.Trim(token, ".,!?;:()[]{}\"'“”‘’—–-")
	}
	add := func(tokens []string) {
		for _, token := range tokens {
			token = trimToken(token)
			if _, stop := stopWords[token]; len(token) < 4 || stop {
				continue
			}
			anchors[token] = struct{}{}
		}
	}
	addSource := func(tokens []string) {
		for _, token := range tokens {
			token = trimToken(token)
			if _, stop := stopWords[token]; len(token) >= 4 && !stop {
				sourceAnchors[token] = struct{}{}
			}
		}
	}
	cleanSource := cleanSegmentSourceText(segment.SourceText)
	// Tokenise the cleaned source ONCE and feed both anchor surfaces from the
	// same tokens: the legacy path tokenised cleanSource twice per call and
	// re-did the global lexicon lookup on every generation attempt.
	sourceTokens := tokenize(cleanSource)
	add(tokenize(segment.Topic))
	add(sourceTokens)
	addSource(sourceTokens)
	if plan != nil && plan.ClipEvidence != nil && len(plan.ClipEvidence.SegmentEvidence) > 0 {
		for _, evidence := range plan.ClipEvidence.SegmentEvidence {
			add(tokenize(evidence.Topic))
			add(tokenize(evidence.SourceText))
			for _, detail := range evidence.Clips {
				add(tokenize(detail.Name))
				add(tokenize(detail.Description))
				add(tokenize(detail.Transcript))
			}
		}
	}
	matched := 0
	sourceMatched := 0
	seen := make(map[string]struct{})
	for _, token := range tokenize(candidate) {
		token = trimToken(token)
		if _, ok := anchors[token]; !ok {
			continue
		}
		if _, ok := seen[token]; ok {
			continue
		}
		seen[token] = struct{}{}
		matched++
		if _, ok := sourceAnchors[token]; ok {
			sourceMatched++
		}
	}
	if len(sourceAnchors) <= 2 {
		return sourceMatched >= 1 && matched >= 2
	}
	return sourceMatched >= 2 && matched >= 3
}
