package script

// LongformEpilogueMinWords and LongformEpilogueMaxWords are the reference
// bounds for a 3 hour episode. Actual per-item epilogue bounds scale with the
// declared duration through EditorialBudgetForRange.
const (
	LongformEpilogueMinWords = 900
	LongformEpilogueMaxWords = 1350

	EditorialMinDurationMS = int64(30 * 60_000)
	EditorialMaxDurationMS = int64(45 * 60_000)

	editorialClipAudioMinPercent    = int64(50)
	editorialClipAudioMaxPercent    = int64(64)
	editorialClipPlacementEveryMS   = int64(2 * 60_000)
	editorialEpilogueMinPercent     = int64(20)
	editorialEpilogueMaxPercent     = int64(35)
	editorialEpilogueMinCapMS       = int64(10 * 60_000)
	editorialEpilogueMaxCapMS       = int64(15 * 60_000)
	editorialEpilogueWordsPerMinute = int64(90)
)

// EditorialBudgetBounds derives the measured editorial checks from the
// requested 30-to-45-minute run duration so shorter episodes do not inherit
// oversized clip-audio and epilogue floors from a fixed longform template.
type EditorialBudgetBounds struct {
	MinDurationMS     int64
	MaxDurationMS     int64
	MinClipAudioMS    int64
	MaxClipAudioMS    int64
	MinClipPlacements int
	MinEpilogueMS     int64
	MaxEpilogueMS     int64
	MinEpilogueWords  int
	MaxEpilogueWords  int
}

// EditorialBudgetForRange returns the budget for a requested duration range.
// Non-positive endpoints use the supported envelope so an incomplete payload
// still reports useful policy values alongside its duration-contract error.
func EditorialBudgetForRange(minDurationMS, maxDurationMS int64) EditorialBudgetBounds {
	if minDurationMS <= 0 {
		minDurationMS = EditorialMinDurationMS
	}
	if maxDurationMS <= 0 {
		maxDurationMS = EditorialMaxDurationMS
	}
	minEpilogueMS := min(editorialEpilogueMinCapMS, minDurationMS*editorialEpilogueMinPercent/100)
	maxEpilogueMS := min(editorialEpilogueMaxCapMS, maxDurationMS*editorialEpilogueMaxPercent/100)
	if maxEpilogueMS < minEpilogueMS {
		maxEpilogueMS = minEpilogueMS
	}
	minWords := (minEpilogueMS*editorialEpilogueWordsPerMinute + 60_000 - 1) / 60_000
	maxWords := maxEpilogueMS * editorialEpilogueWordsPerMinute / 60_000
	return EditorialBudgetBounds{
		MinDurationMS:     minDurationMS,
		MaxDurationMS:     maxDurationMS,
		MinClipAudioMS:    minDurationMS * editorialClipAudioMinPercent / 100,
		MaxClipAudioMS:    maxDurationMS * editorialClipAudioMaxPercent / 100,
		MinClipPlacements: int((minDurationMS + editorialClipPlacementEveryMS - 1) / editorialClipPlacementEveryMS),
		MinEpilogueMS:     minEpilogueMS,
		MaxEpilogueMS:     maxEpilogueMS,
		MinEpilogueWords:  int(minWords),
		MaxEpilogueWords:  int(maxWords),
	}
}
