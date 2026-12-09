// Package script — beats.go owns the long-form beat partition.
//
// Why it exists (ticket 07, 2026-12-09): the small local models used by the
// long-form jobs hold ~220 words of narration together in one call. A 30
// minute payload asked for 850-900 words per scene and every such payload was
// refused with SEGMENT_TARGET_TOO_LARGE, whose only way out was shortening the
// video. The ceiling is a property of one model call, not of the episode: the
// same budget is reachable by asking the model for several consecutive beats
// and concatenating them, which is what script_params.auto_beats selects.
package script

// DefaultBeatWords is the small-model comfort ceiling payloadcheck enforces
// (SEGMENT_TARGET_TOO_LARGE) and the default beat size.
const DefaultBeatWords = 220

// beatRemainderSlack is how far the FINAL beat may exceed maxWords. Splitting
// 900 words into beats of exactly 220 would need five calls (180 words each);
// accepting a last beat of up to 110% keeps the call count minimal — the model
// cost driver — without asking the model for a materially bigger block.
const beatRemainderSlack = 110

// PlanBeats splits totalWords into consecutive beats of ~maxWords words.
//
//	PlanBeats(900, 220) -> [220, 220, 220, 240]
//
// The first n-1 beats carry the ceiling verbatim and the last carries the
// remainder, which may exceed it by up to 10%. A single beat is returned when
// totalWords already fits (or when even the slack cannot split it), and nil
// when there is no budget to plan. The returned plan always sums to totalWords.
func PlanBeats(totalWords, maxWords int) []int {
	if totalWords <= 0 {
		return nil
	}
	if maxWords <= 0 {
		maxWords = DefaultBeatWords
	}
	if totalWords <= maxWords {
		return []int{totalWords}
	}
	// Smallest beat count that keeps every beat within the slack.
	window := maxWords + maxWords/10
	beats := (totalWords + window - 1) / window
	if beats < 2 {
		return []int{totalWords}
	}
	plan := make([]int, 0, beats)
	for i := 1; i < beats; i++ {
		plan = append(plan, maxWords)
	}
	plan = append(plan, totalWords-maxWords*(beats-1))
	return plan
}
