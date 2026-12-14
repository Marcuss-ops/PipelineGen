// Package script — narration_contract.go owns the ONE word-budget contract for
// narration scenes, shared by every place that can reject a payload or a
// scene: the HTTP ingress (`GenerationEnvelopeV2.Validate`), `velox preflight`,
// the generator's post-generation validator, the final word-budget QA and the
// asynchronous runner.
//
// Why it lives here (2026-11-23, Augias r42): the floor used to be a runner
// constant (`minimumClipSceneWords`) applied only after the job had started,
// so a payload with a ten-word narration passed the 400-free ingress and died
// at GENERATING_SCENE_TEXT after the expensive stages had been scheduled. The
// same number in two places is what allowed the drift; the ingress, the CLI and
// the runner now ask this file.
//
// 2026-11-29 (SCRIPTBUDGET-SSOT): the same drift had produced three different
// word gates — 40% in the segment validator, an exact min_words in the runner,
// and an independent ±25% in the final QA. ResolveWordBudget is now the single
// place that turns target_words/requested min_words/tolerance into the hard
// acceptance threshold every consumer uses.
//
// 2026-12-03 (WORD-BOUNDS-ARE-HARD): an explicit min_words or max_words is a
// hard contract on every lane. The percentage tolerance applies only to a bare
// target_words, so an explicit 15–24 intro cannot be accepted at 36 words and
// an explicit 55-word epilogue floor cannot be lowered to 42.
package script

import (
	"math"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// MinimumClipSceneWords is the minimum number of words an authored narration
// scene must carry. Clips cutaways (NoVoiceover) and short authored intro
// lines are deliberately exempt: their only text surface is the footage or the
// producer's fixed copy.
const MinimumClipSceneWords = 12

// SegmentWordsTolerancePercent is the ONE percentage by which generated
// narration may undershoot a bare target_words before it is rejected. It is
// applied ONLY when the caller declared no explicit min_words: an explicit
// word bound is a hard contract, and the tolerance must never widen it
// (a 55-word minimum is 55 words, not 60% of the 70-word aim).
const SegmentWordsTolerancePercent = 40.0

// WordBudget is the canonical resolution of one narration word contract.
// TargetWords is the writing aim, RequestedMin the min_words declared by the
// caller (or the tolerance floor when omitted), HardMin the threshold that
// actually rejects text, and Max the explicit max_words (zero = uncapped).
// RequestedMin is guidance; HardMin is the only threshold a generated-text
// verdict may fail on.
type WordBudget struct {
	Target           int     `json:"target_words"`
	RequestedMin     int     `json:"requested_min_words"`
	HardMin          int     `json:"hard_min_words"`
	Max              int     `json:"max_words,omitempty"`
	TolerancePercent float64 `json:"tolerance_percent"`
}

// ToleranceFloorWords returns the lowest word count accepted for a declared
// budget (target_words or min_words). A non-positive budget has no floor and
// returns 0; a non-positive tolerance falls back to the canonical percentage.
func ToleranceFloorWords(declared int, tolerancePercent float64) int {
	if declared <= 0 {
		return 0
	}
	if tolerancePercent <= 0 {
		tolerancePercent = SegmentWordsTolerancePercent
	}
	if tolerancePercent >= 100 {
		return 0
	}
	return int(math.Floor(float64(declared) * (1 - tolerancePercent/100)))
}

// ToleranceCeilingWords returns the highest word count accepted for a declared
// budget. Only the final QA uses a symmetric ceiling; per-scene generation is
// capped exclusively by an explicit max_words.
func ToleranceCeilingWords(declared int, tolerancePercent float64) int {
	if declared <= 0 {
		return 0
	}
	if tolerancePercent <= 0 {
		tolerancePercent = SegmentWordsTolerancePercent
	}
	return int(math.Ceil(float64(declared) * (1 + tolerancePercent/100)))
}

// ResolveWordBudget is the ONE place that turns declared word fields into the
// thresholds consumers compare against. An explicit min_words or max_words is a
// hard bound: it is never widened by the percentage tolerance (the old formula
// produced 70 target + 55 min → 42 floor, and a 18 target + 15 min → 10 floor,
// which is how a 46-word epilogue and a 36-word clip intro were accepted).
// The tolerance floor applies only when the caller declared a bare
// target_words; with neither a target nor a min there is no budget. Max is
// carried through unchanged: only an explicit max_words may create a ceiling.
func ResolveWordBudget(targetWords, requestedMinWords, maxWords int, tolerancePercent float64) WordBudget {
	if tolerancePercent <= 0 {
		tolerancePercent = SegmentWordsTolerancePercent
	}
	if tolerancePercent > 100 {
		tolerancePercent = 100
	}
	target := targetWords
	if target <= 0 {
		target = requestedMinWords
	}
	hardMin := 0
	switch {
	case requestedMinWords > 0:
		// Explicit min_words: a hard floor, never relaxed by percentage.
		hardMin = requestedMinWords
	case target > 0:
		hardMin = ToleranceFloorWords(target, tolerancePercent)
	}
	requested := requestedMinWords
	if requested <= 0 {
		requested = hardMin
	}
	return WordBudget{
		Target:           target,
		RequestedMin:     requested,
		HardMin:          hardMin,
		Max:              maxWords,
		TolerancePercent: tolerancePercent,
	}
}

// BoundedLengthDeficitPercent and BoundedLengthDeficitWords define the ONE
// tolerated shortfall of a declared narration minimum: ten percent, never less
// than three words. Above it the deficit is editorial; below it, the scene is
// complete and a rerun would ask the model for a coin flip. This rule lives in
// the kernel so the segment gate and the scene gate cannot diverge.
const (
	BoundedLengthDeficitPercent = 10
	BoundedLengthDeficitWords   = 3
)

// LengthDeficitWithinTolerance reports whether actual misses requestedMin by no
// more than the bounded shortfall. Empty text is never tolerated: a missing
// scene is not a rounding error.
func LengthDeficitWithinTolerance(requestedMin, actual int) bool {
	if requestedMin <= 0 || actual <= 0 || actual >= requestedMin {
		return false
	}
	deficit := requestedMin - actual
	limit := int(math.Ceil(float64(requestedMin) * BoundedLengthDeficitPercent / 100))
	if limit < BoundedLengthDeficitWords {
		limit = BoundedLengthDeficitWords
	}
	return deficit <= limit
}

// NarrationWordFloor returns the minimum word count a scene's narration must
// have, given its segment contract. Zero means "no floor": the segment is a
// fixed-media cutaway or an authored intro whose copy is intentionally short.
func NarrationWordFloor(segment ScriptSegment) int {
	if segment.NoVoiceover {
		return 0
	}
	// An authored intro carries the producer's fixed short copy; its only
	// text surface is the footage, so it owns no narration floor even when
	// the payload repeats a generic target on it.
	if strings.EqualFold(strings.TrimSpace(segment.Kind), "intro") {
		return 0
	}
	if segment.MinWords > 0 {
		return segment.MinWords
	}
	return MinimumClipSceneWords
}

// NarrationFloorForScene returns the floor that applies to one scene, matched
// to its segment by id. A scene with no matching segment keeps the canonical
// floor, so an unexpected scene id can never bypass the contract.
func NarrationFloorForScene(segments []ScriptSegment, sceneID string) int {
	id := strings.TrimSpace(sceneID)
	for _, segment := range segments {
		if strings.TrimSpace(segment.ID) != id {
			continue
		}
		return NarrationWordFloor(segment)
	}
	return MinimumClipSceneWords
}

// NarrationWordBudget resolves the canonical budget for a *generated* scene.
// ok is false for the contract's exempt segments: authored intro copy and
// no_voiceover cutaways own no narration budget. The structural anti-empty
// floor (MinimumClipSceneWords) is applied here, never relaxed below itself.
func NarrationWordBudget(segment ScriptSegment, tolerancePercent float64) (WordBudget, bool) {
	if NarrationWordFloor(segment) == 0 {
		return WordBudget{}, false
	}
	budget := ResolveWordBudget(segment.TargetWords, segment.MinWords, segment.MaxWords, tolerancePercent)
	if budget.HardMin < MinimumClipSceneWords {
		budget.HardMin = MinimumClipSceneWords
	}
	// Repair guidance must never aim below the threshold the verdict enforces.
	if budget.RequestedMin < budget.HardMin {
		budget.RequestedMin = budget.HardMin
	}
	return budget, true
}

// NarrationAcceptanceFloor is the threshold the verdict on generated scene text
// applies. Authored verbatim copy and any explicit min_words use the exact
// floor; a bare target_words keeps the canonical tolerance floor (600 target
// with no declared minimum accepts 360 words). Repair attempts keep aiming at
// the requested minimum.
func NarrationAcceptanceFloor(segment ScriptSegment) int {
	budget, ok := NarrationWordBudget(segment, SegmentWordsTolerancePercent)
	if !ok {
		return 0
	}
	return budget.HardMin
}

// NarrationAcceptanceFloorForScene mirrors NarrationFloorForScene for the
// tolerated floor. A scene with no matching segment keeps the canonical floor.
func NarrationAcceptanceFloorForScene(segments []ScriptSegment, sceneID string) int {
	id := strings.TrimSpace(sceneID)
	for _, segment := range segments {
		if strings.TrimSpace(segment.ID) != id {
			continue
		}
		return NarrationAcceptanceFloor(segment)
	}
	return MinimumClipSceneWords
}

// NarrationBudgetForScene resolves the full budget for one scene, matched to
// its segment by id. The bool is false when the scene's contract is exempt.
func NarrationBudgetForScene(segments []ScriptSegment, sceneID string, tolerancePercent float64) (WordBudget, bool) {
	id := strings.TrimSpace(sceneID)
	for _, segment := range segments {
		if strings.TrimSpace(segment.ID) != id {
			continue
		}
		return NarrationWordBudget(segment, tolerancePercent)
	}
	budget, _ := NarrationWordBudget(ScriptSegment{MinWords: MinimumClipSceneWords}, tolerancePercent)
	return budget, true
}

// MissingRequiredFacts reports the declared anchors absent from candidate.
// Comparison is case-insensitive and whitespace-normalized so "17 dicembre"
// matches "17  Dicembre". An anchor is a literal editorial fact (a hearing
// date, an attribution source), never a paraphrase, so there is no fuzzy
// matching: the gate either finds the fact or asks the generator to add it
// before TTS and rendering spend any work on the scene.
func MissingRequiredFacts(candidate string, facts []string) []string {
	normalized := strings.Join(strings.Fields(strings.ToLower(candidate)), " ")
	var missing []string
	for _, fact := range facts {
		anchor := strings.Join(strings.Fields(strings.ToLower(fact)), " ")
		if anchor == "" {
			continue
		}
		if !strings.Contains(normalized, anchor) {
			missing = append(missing, strings.TrimSpace(fact))
		}
	}
	return missing
}

// WordCount returns the narration word count used by every word-budget gate:
// the kernel,
// the generation validator, the runner and the final QA. It delegates to
// pkg/textutil so the generator and the runtime cannot disagree about what a
// word is (one algorithm, one owner).
func WordCount(text string) int {
	return textutil.CountWords(text)
}

// WordDeviationPercent is (words-target)/target*100, the single deviation
// metric logged by the generator, the QA gate and the runner. Zero when no
// target is configured.
func WordDeviationPercent(words, target int) float64 {
	if target <= 0 {
		return 0
	}
	return float64(words-target) / float64(target) * 100.0
}

// ValidateAuthoredNarration reports the verbatim narration segments whose
// authored copy is shorter than the floor. Only verbatim runs are checked:
// without `source_text_verbatim` the scene text is generated from the topic and
// the word budget is enforced later by the prose validator.
func ValidateAuthoredNarration(spec ScriptSpec) []string {
	if !spec.SourceTextVerbatim {
		return nil
	}
	var problems []string
	for _, segment := range spec.Segments {
		text := strings.TrimSpace(segment.SourceText)
		if text == "" {
			// No authored copy: the segment is generated or uses the clip's
			// own transcript, so the static floor does not apply.
			continue
		}
		floor := NarrationWordFloor(segment)
		if floor == 0 {
			continue
		}
		words := WordCount(text)
		if words >= floor {
			continue
		}
		ref := strings.TrimSpace(segment.ID)
		if ref == "" {
			ref = "segment"
		}
		problems = append(problems, ref+": narration has "+itoa(words)+" words, minimum is "+itoa(floor)+" (SCRIPT_SCENE_TEXT_INVALID)")
	}
	return problems
}

// itoa keeps the file dependency-free: strconv is fine, but a one-argument
// wrapper avoids importing it in three call sites of the same message.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
