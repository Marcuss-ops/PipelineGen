// Package usecase — segment_validation_rules.go: the pure rules of segment
// validation — the exhausted-fallback classification, the per-segment budget
// math and the validation report.
//
// Nothing here touches the Engine, the network or the clock: the rules are
// pure functions over a plan and its generated texts, so they are directly
// unit-testable and cannot drift from the orchestration that consumes them
// (segment_validation.go).
//
// Extracted 2026-09-12 from segment_validation.go to keep every file under
// max_lines_per_file_strict=600 (godlike/08 forward-prevention cap).
package gencore

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// segmentBudgetLogFields is the single telemetry projection for the word
// budget: target, requested minimum, effective minimum, actual words,
// deviation and the policy that produced them.
func segmentBudgetLogFields(segment scriptpkg.ScriptSegment, index, attempt int, budget segmentBudget, actual int, policy string) []zap.Field {
	if policy == "" {
		policy = "segment_words_tolerance"
	}
	return []zap.Field{
		zap.String("segment_id", segmentIdentity(segment, index)),
		zap.Int("attempt", attempt+1),
		zap.Int("target_words", budget.Target),
		zap.Int("requested_min_words", budget.RequestedMin),
		zap.Int("effective_min_words", budget.Min),
		zap.Int("actual_words", actual),
		zap.Float64("deviation_percent", scriptpkg.WordDeviationPercent(actual, budget.Target)),
		zap.Float64("tolerance_percent", scriptpkg.SegmentWordsTolerancePercent),
		zap.String("word_budget_policy", policy),
	}
}

// segmentIdentity returns the canonical identity label for a segment: its
// explicit ID when set, else a deterministic "segment-<index>" fallback. The
// label is persisted on the canonical ollama.generate operation so a fan-out
// can be grouped per segment.
func segmentIdentity(segment scriptpkg.ScriptSegment, index int) string {
	if id := strings.TrimSpace(segment.ID); id != "" {
		return id
	}
	return fmt.Sprintf("segment-%d", index)
}

// isSegmentValidationExhausted is the SINGLE classification function for the
// segment-validation fallback path. It classifies exclusively with errors.Is
// against the canonical ErrSegmentValidationFailed sentinel
// (internal/kernel/script) so a reworded message can never silently re-route
// the fallback. String matching on the error text is banned here.
func isSegmentValidationExhausted(err error) bool {
	return errors.Is(err, scriptpkg.ErrSegmentValidationFailed)
}

const (
	// Aliases of the kernel's canonical percentage: there is exactly one
	// number, so a future change cannot leave this package behind.
	defaultSegmentWordsTolerancePercent = scriptpkg.SegmentWordsTolerancePercent
	defaultTotalWordsTolerancePercent   = scriptpkg.SegmentWordsTolerancePercent
	// Small local Ollama models have noticeably variable completion lengths.
	// Three attempts (initial + two repairs) cover the observed ±20–30% band
	// without turning one short scene into an unbounded retry loop. The final
	// verdict still applies the shared tolerance floor instead of rejecting a
	// paragraph just below min_words.
	defaultMaxSegmentRegeneration = 3
)

type segmentValidationSettings struct {
	segmentTolerancePercent float64
	totalTolerancePercent   float64
	maxRegenerationAttempts int
	// softFloorMax bounds how many scenes in ONE run may use the soft floor.
	// Zero disables the soft floor entirely (the pre-ticket behaviour).
	softFloorMax int
}

func (e *Engine) segmentSettings() segmentValidationSettings {
	settings := segmentValidationSettings{
		segmentTolerancePercent: e.segmentWordsTolerancePercent,
		totalTolerancePercent:   e.totalWordsTolerancePercent,
		maxRegenerationAttempts: e.maxSegmentRegenerationAttempts,
	}
	if settings.segmentTolerancePercent <= 0 {
		settings.segmentTolerancePercent = defaultSegmentWordsTolerancePercent
	}
	if settings.totalTolerancePercent <= 0 {
		settings.totalTolerancePercent = defaultTotalWordsTolerancePercent
	}
	if settings.maxRegenerationAttempts == 0 {
		settings.maxRegenerationAttempts = defaultMaxSegmentRegeneration
	} else if settings.maxRegenerationAttempts < 0 {
		settings.maxRegenerationAttempts = 0
	}
	settings.softFloorMax = defaultSegmentSoftFloorMax
	if e.segmentSoftFloorSet {
		settings.softFloorMax = e.segmentSoftFloorMax
		if settings.softFloorMax < 0 {
			settings.softFloorMax = 0
		}
	}
	return settings
}

// defaultSegmentSoftFloorMax is the canonical number of scenes per run that
// may be accepted below their explicit minimum. It is small on purpose: two
// raccordi of one to three words are editorial noise, ninety are a broken
// contract.
const defaultSegmentSoftFloorMax = 2

// ConfigureSegmentSoftFloorMax sets how many scenes in one run may use the
// bounded soft floor. Zero disables it; negative is clamped to zero.
func (e *Engine) ConfigureSegmentSoftFloorMax(max int) {
	if e == nil {
		return
	}
	if max < 0 {
		max = 0
	}
	e.segmentSoftFloorMax = max
	e.segmentSoftFloorSet = true
}

// ConfigureSegmentValidation sets the bounded segment QA policy. Zero values
// select the canonical defaults; negative retry counts are clamped to zero.
func (e *Engine) ConfigureSegmentValidation(segmentTolerancePercent, totalTolerancePercent float64, maxRegenerationAttempts int) {
	if e == nil {
		return
	}
	e.segmentWordsTolerancePercent = segmentTolerancePercent
	e.totalWordsTolerancePercent = totalTolerancePercent
	e.maxSegmentRegenerationAttempts = maxRegenerationAttempts
}

type segmentBudget struct {
	Target       int
	Min          int
	RequestedMin int
	Max          int
}

// softFloorDeficitPercent is the only tolerated shortfall after every bounded
// repair failed. It is deliberately narrower than the 40% bare-target
// tolerance: an explicit min_words remains authoritative, and this accepts a
// small miss (for example 100 words against 110) instead of discarding an
// otherwise complete long-form script.
const softFloorDeficitPercent = 10

// softFloorDeficitWords is the absolute floor of the tolerance: ceil(20*10%)
// is 2, but a three-word deficit on a 20-word raccordo does not change the
// scene. Above this, the deficit is editorial, not rounding.
const softFloorDeficitWords = 3

// softFloorAcceptable decides ONLY whether this scene's deficit is small.
// How many scenes in the run may use it is the ledger's decision: without that
// per-run cap, ninety scenes at 90% of their minimum would all pass and the
// explicit contract would stop existing.
func softFloorAcceptable(plan *scriptpkg.ResolvedGenerationPlan, budget segmentBudget, actual int, reasons []string) bool {
	if plan == nil || actual <= 0 || budget.RequestedMin <= 0 || actual >= budget.Min {
		return false
	}
	if budget.Max > 0 && actual > budget.Max {
		return false
	}
	deficit := budget.RequestedMin - actual
	limit := int(math.Ceil(float64(budget.RequestedMin) * softFloorDeficitPercent / 100))
	if limit < softFloorDeficitWords {
		limit = softFloorDeficitWords
	}
	if deficit <= 0 || deficit > limit {
		return false
	}
	if len(reasons) == 0 {
		return false
	}
	for _, reason := range reasons {
		if strings.Contains(reason, "below effective minimum") {
			continue
		}
		if strings.Contains(reason, "total words=") && strings.Contains(reason, "below minimum=") {
			continue
		}
		// Missing facts, a duplicated incipit or copied text are not length
		// deficits and get no tolerance at all.
		return false
	}
	return true
}

func segmentBudgetFor(plan *scriptpkg.ResolvedGenerationPlan, index int, tolerancePercent float64) segmentBudget {
	if tolerancePercent <= 0 {
		tolerancePercent = defaultSegmentWordsTolerancePercent
	}
	segment := plan.Segments[index]
	target := segment.TargetWords
	if target <= 0 {
		target = plan.SegmentWords
	}
	if target <= 0 {
		target = plan.TargetWords
	}
	if target <= 0 {
		target = 80
	}
	// The kernel owns the only word-budget formula: the hard minimum is the
	// lower of an explicit min_words and the percentage floor of the target, so
	// min_words never disables tolerance. A 600-word scene with
	// "min_words": 510 failed at 497 words while the same scene without
	// min_words accepted 360. A target is a writing aim, not a hidden ceiling:
	// only an explicitly supplied max_words may cap the segment.
	budget := scriptpkg.ResolveWordBudget(target, segment.MinWords, segment.MaxWords, tolerancePercent)
	return segmentBudget{Target: budget.Target, Min: budget.HardMin, RequestedMin: budget.RequestedMin, Max: budget.Max}
}

// repeatedIncipitWords is the opening window compared between adjacent
// scenes. Six words is long enough to identify a restated sentence opener
// ("Nel 1989, la Commissione ...") and short enough to stay insensitive to a
// legitimate change of subject.
const repeatedIncipitWords = 6

// repeatedIncipitMinSegments is the plan size below which adjacency is not
// meaningful. Unit fixtures with two or three scenes often reuse a paragraph
// verbatim on purpose; a real long-form script never has a reason to.
const repeatedIncipitMinSegments = 5

// repeatedIncipitIndexes returns the indexes of scenes whose opening repeats
// the previous scene's opening. The LATER scene is the one flagged, so the
// already-valid earlier text stays frozen and the repair surface is minimal.
// Fully identical adjacent texts are deliberately not classified here: they
// are a different defect (duplication) with its own budget/evidence gates.
func repeatedIncipitIndexes(texts []string) []int {
	var out []int
	previousKey, previousText := "", ""
	for i, text := range texts {
		key := incipitKey(text)
		normalized := strings.Join(strings.Fields(strings.ToLower(text)), " ")
		if i > 0 && key != "" && key == previousKey && normalized != previousText {
			out = append(out, i)
		}
		previousKey, previousText = key, normalized
	}
	return out
}

// incipitKey normalizes the first repeatedIncipitWords words of a scene so
// punctuation and case cannot hide a repeated opening.
func incipitKey(text string) string {
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) < repeatedIncipitWords {
		return ""
	}
	words := make([]string, 0, repeatedIncipitWords)
	for _, field := range fields[:repeatedIncipitWords] {
		if cleaned := strings.Trim(field, `.,;:!?()[]{}"'“”‘’«»‹›—–-`); cleaned != "" {
			words = append(words, cleaned)
		}
	}
	if len(words) < repeatedIncipitWords {
		return ""
	}
	return strings.Join(words, " ")
}

// softTargetExpansionPercent is the fraction of the target below which a
// VALID draft gets one soft-target expansion (ticket 51). The Saviano
// epilogue produced 83-109 words against a 150-word target: every part cleared
// min_words, so no repair ever fired and the target stayed a dead letter. 75%
// catches that tail (<=112 words) while leaving drafts near the target alone.
const softTargetExpansionPercent = 75

// needsSoftTargetExpansion reports whether an accepted draft deserves ONE
// expansion attempt. It is deliberately limited to the small local Gemma
// models whose completion-length tail produced the defect, and it never fires
// when the draft is below the hard minimum (that is a repair, not an
// expansion), above an explicit maximum, or already close to the target.
func needsSoftTargetExpansion(plan *scriptpkg.ResolvedGenerationPlan, budget segmentBudget, actual int) bool {
	if plan == nil || actual <= 0 || budget.Target <= 0 {
		return false
	}
	model := strings.ToLower(strings.TrimSpace(plan.Model))
	if !strings.Contains(model, "e2b") && !strings.Contains(model, "e4b") {
		return false
	}
	if budget.Min > 0 && actual < budget.Min {
		return false
	}
	if budget.Max > 0 && actual >= budget.Max {
		return false
	}
	return int64(actual)*100 < int64(budget.Target)*softTargetExpansionPercent
}

// segmentSoftTargetSuffix is the single expansion instruction. It asks for
// enrichment of the existing draft, never for a new paragraph, and it points
// at the factual background so the extra words come from evidence rather than
// from method talk (ticket 53).
func segmentSoftTargetSuffix(budget segmentBudget, draft string, actual int) string {
	maxInstruction := ""
	if budget.Max > 0 {
		maxInstruction = fmt.Sprintf(" Do not exceed %d words.", budget.Max)
	}
	return fmt.Sprintf("\n\nThe previous draft has %d words and passes its minimum, but the editorial target for this scene is %d words. Enrich this existing draft into one paragraph of about %d words, keeping every fact and attribution already present and adding only supported context from the scene and the factual background. Do not invent facts, repeat ideas or add filler.%s Return only the completed paragraph, with no heading or second paragraph.\n\nExisting draft to enrich:\n%s", actual, budget.Target, budget.Target, maxInstruction, draft)
}

// segmentTotalBounds computes the aggregate word budget of a plan. Streaming
// generation validates one scene at a time, so a single-segment plan uses that
// segment's explicit bounds as the complete budget; targets alone never cap
// output, and a single omitted max keeps the script uncapped.
func segmentTotalBounds(plan *scriptpkg.ResolvedGenerationPlan, settings segmentValidationSettings) (totalTarget, totalMin, totalMax int) {
	totalTarget = plan.TargetWords
	if totalTarget <= 0 {
		for i := range plan.Segments {
			totalTarget += segmentBudgetFor(plan, i, settings.segmentTolerancePercent).Target
		}
	}
	totalMin = scriptpkg.ToleranceFloorWords(totalTarget, settings.totalTolerancePercent)
	// An explicit total contract is authoritative: it is the only bound that
	// can express "the epilogue, as a whole, must be 500-800 words".
	if plan.MinTotalWords > 0 {
		totalMin = plan.MinTotalWords
	}
	if plan.MaxTotalWords > 0 {
		return totalTarget, totalMin, plan.MaxTotalWords
	}
	// No implicit aggregate ceiling; segment max_words are explicit only.
	if len(plan.Segments) == 1 {
		budget := segmentBudgetFor(plan, 0, settings.segmentTolerancePercent)
		return budget.Target, budget.Min, budget.Max
	}
	// When every segment has an explicit maximum, their sum is an explicit
	// aggregate ceiling too.
	explicitTotalMax := 0
	for i := range plan.Segments {
		budget := segmentBudgetFor(plan, i, settings.segmentTolerancePercent)
		if budget.Max <= 0 {
			return totalTarget, totalMin, 0
		}
		explicitTotalMax += budget.Max
	}
	return totalTarget, totalMin, explicitTotalMax
}

// validateClipOnlySegmentTexts applies the relaxed clip-introduction contract.
// Clip introductions are narration too: an explicit min_words and max_words are
// hard bounds. The old 2x-target ceiling inflated max_words 24 to 36 (the
// context-14 regression) and the branch never enforced a declared minimum.
func validateClipOnlySegmentTexts(plan *scriptpkg.ResolvedGenerationPlan, texts []string, settings segmentValidationSettings, report *segmentValidationReport) {
	for i, text := range texts {
		budget := segmentBudgetFor(plan, i, settings.segmentTolerancePercent)
		actual := textutil.CountWords(text)
		if strings.TrimSpace(text) == "" {
			report.Valid = false
			report.InvalidIndexes = append(report.InvalidIndexes, i)
			report.Reasons = append(report.Reasons, fmt.Sprintf("segment[%d] produced empty clip introduction", i))
			continue
		}
		if missingFacts := scriptpkg.MissingRequiredFacts(text, plan.Segments[i].RequiredFacts); len(missingFacts) > 0 {
			report.Valid = false
			report.InvalidIndexes = append(report.InvalidIndexes, i)
			report.Reasons = append(report.Reasons,
				fmt.Sprintf("segment[%d] clip introduction is missing required facts %q", i, missingFacts))
			continue
		}
		if actual < budget.Min || (budget.Max > 0 && actual > budget.Max) {
			report.Valid = false
			report.InvalidIndexes = append(report.InvalidIndexes, i)
			reason := fmt.Sprintf("segment[%d] clip introduction words=%d below effective minimum=%d requested_minimum=%d target=%d",
				i, actual, budget.Min, budget.RequestedMin, budget.Target)
			if budget.Max > 0 && actual > budget.Max {
				reason = fmt.Sprintf("segment[%d] clip introduction words=%d exceeds explicit maximum=%d target=%d",
					i, actual, budget.Max, budget.Target)
			}
			report.Reasons = append(report.Reasons, reason)
		}
	}
}

type segmentValidationReport struct {
	Valid          bool
	InvalidIndexes []int
	ActualTotal    int
	TotalTarget    int
	TotalMin       int
	TotalMax       int
	Reasons        []string
}

func validateSegmentTexts(plan *scriptpkg.ResolvedGenerationPlan, texts []string, settings segmentValidationSettings) segmentValidationReport {
	return validateSegmentTextsWithSoftFloor(plan, texts, settings, nil)
}

// validateSegmentTextsWithSoftFloor re-applies the gates at assembly time. The
// tolerated set names the segments the run-level ledger already accepted below
// their minimum: their word deficit is not re-litigated, while every other
// gate (facts, maximum, incipit, totals) still applies.
func validateSegmentTextsWithSoftFloor(plan *scriptpkg.ResolvedGenerationPlan, texts []string, settings segmentValidationSettings, tolerated map[int]struct{}) segmentValidationReport {
	report := segmentValidationReport{Valid: true}
	if plan == nil || len(plan.Segments) == 0 {
		return report
	}
	if len(texts) != len(plan.Segments) {
		report.Valid = false
		report.InvalidIndexes = make([]int, len(plan.Segments))
		for i := range plan.Segments {
			report.InvalidIndexes[i] = i
		}
		report.Reasons = append(report.Reasons, fmt.Sprintf("expected %d segment paragraphs, got %d", len(plan.Segments), len(texts)))
		return report
	}
	// Clip introductions have a natural length and must never be padded with
	// repeated source text just to satisfy a documentary word budget. Apply
	// that relaxed contract only when every generated segment is clip-bound;
	// a fixed intro clip can also precede ordinary long-form narration and must
	// not disable word-count validation for those scenes.
	clipOnlySegments := plan.ClipEvidence != nil
	for _, segment := range plan.Segments {
		if len(segment.ClipIDs) == 0 {
			clipOnlySegments = false
			break
		}
	}
	if clipOnlySegments {
		validateClipOnlySegmentTexts(plan, texts, settings, &report)
		return report
	}

	invalid := make(map[int]struct{})
	for i, text := range texts {
		budget := segmentBudgetFor(plan, i, settings.segmentTolerancePercent)
		actual := textutil.CountWords(text)
		if missingFacts := scriptpkg.MissingRequiredFacts(text, plan.Segments[i].RequiredFacts); len(missingFacts) > 0 {
			invalid[i] = struct{}{}
			report.Reasons = append(report.Reasons,
				fmt.Sprintf("segment[%d] narration is missing required facts %q", i, missingFacts))
		}
		belowMin := actual < budget.Min
		if _, toleratedDeficit := tolerated[i]; toleratedDeficit {
			belowMin = false
		}
		if belowMin || (budget.Max > 0 && actual > budget.Max) {
			invalid[i] = struct{}{}
			reason := fmt.Sprintf("segment[%d] words=%d below effective minimum=%d (requested_minimum=%d target=%d)", i, actual, budget.Min, budget.RequestedMin, budget.Target)
			if budget.Max > 0 && actual > budget.Max {
				reason = fmt.Sprintf("segment[%d] words=%d exceeds explicit maximum=%d target=%d", i, actual, budget.Max, budget.Target)
			}
			report.Reasons = append(report.Reasons, reason)
		}
	}

	// A long-form script that keeps opening its scenes with the same
	// sentence is not grounded narration: the model had no distinct fact per
	// scene and restated the previous incipit (tickets 20/21). The opening is
	// the editorial promise of a scene, so a repeated one is a validation
	// failure, not a stylistic quirk. Short fixtures (fewer than five scenes)
	// are excluded: adjacency is only meaningful in a real multi-scene script.
	if len(plan.Segments) >= repeatedIncipitMinSegments {
		for _, i := range repeatedIncipitIndexes(texts) {
			invalid[i] = struct{}{}
			report.Reasons = append(report.Reasons,
				fmt.Sprintf("segment[%d] opens with the same %d words as segment[%d]; adjacent scenes must advance the story instead of restating the previous incipit", i, repeatedIncipitWords, i-1))
		}
	}

	totalTarget, totalMin, totalMax := segmentTotalBounds(plan, settings)
	actualTotal := 0
	for _, text := range texts {
		actualTotal += textutil.CountWords(text)
	}
	report.ActualTotal = actualTotal
	report.TotalTarget = totalTarget
	report.TotalMin = totalMin
	report.TotalMax = totalMax
	// A single-scene plan has no aggregate distribution to judge: its total is
	// the segment that already passed or failed its own gate. Re-applying the
	// minimum here rejected a single raccordo accepted by the soft floor, while
	// a multi-scene script must still satisfy the aggregate contract.
	if len(plan.Segments) > 1 && (actualTotal < totalMin || (totalMax > 0 && actualTotal > totalMax)) {
		report.Valid = false
		reason := fmt.Sprintf("total words=%d below minimum=%d target=%d", actualTotal, totalMin, totalTarget)
		if totalMax > 0 && actualTotal > totalMax {
			reason = fmt.Sprintf("total words=%d exceeds explicit maximum=%d target=%d", actualTotal, totalMax, totalTarget)
		}
		report.Reasons = append(report.Reasons, reason)
		// A total-only failure has no single objectively invalid segment.
		// Keep already-valid text frozen and make only currently mutable
		// segments eligible for the next regeneration. If every segment
		// passed its own gate, choose the segment furthest from its target
		// as the smallest possible mutable surface.
		if len(invalid) == 0 {
			best := 0
			bestDistance := -1
			for i, text := range texts {
				budget := segmentBudgetFor(plan, i, settings.segmentTolerancePercent)
				distance := absInt(textutil.CountWords(text) - budget.Target)
				if distance > bestDistance {
					best, bestDistance = i, distance
				}
			}
			invalid[best] = struct{}{}
		}
	}
	for i := range invalid {
		report.InvalidIndexes = append(report.InvalidIndexes, i)
	}
	// Keep provider prompts deterministic regardless of map iteration order.
	sort.Ints(report.InvalidIndexes)
	ordered := report.InvalidIndexes[:0]
	for i := range plan.Segments {
		if _, ok := invalid[i]; ok {
			ordered = append(ordered, i)
		}
	}
	report.InvalidIndexes = ordered
	report.Valid = len(report.InvalidIndexes) == 0 && report.Valid
	return report
}
