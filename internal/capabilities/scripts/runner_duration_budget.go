package scriptgeneration

import "fmt"

// DurationShortfallAtRuntimeCode is the error code of a run whose certified
// audio is shorter than the payload's declared minimum duration. It is the
// runtime counterpart of payloadcheck's DURATION_BUDGET_SHORTFALL: the
// preflight estimates from text and rate, this one measures the master the
// renderer actually produced.
const DurationShortfallAtRuntimeCode = "DURATION_SHORTFALL_AT_RUNTIME"

// durationShortfallAtRuntime refuses to publish a video shorter than the
// declared minimum. The guard exists because the preflight can be bypassed
// (a payload edited after approval, a resumed run, an estimate that was too
// optimistic), and delivering 5:30 for a 27:00 request is a silent contract
// violation. A measured master is the last point where the mistake is still
// cheap: Drives and social targets have not received anything yet.
func durationShortfallAtRuntime(minDurationMS, measuredAudioMS int64) error {
	if minDurationMS <= 0 || measuredAudioMS <= 0 || measuredAudioMS >= minDurationMS {
		return nil
	}
	shortfall := minDurationMS - measuredAudioMS
	return fmt.Errorf(
		"%s: certified audio is %.1fs but min_duration_ms=%.1fs (%.1fs short). "+
			"Publication refused: add narration/verbatim text, raise target_words, "+
			"or correct min_duration_ms; do NOT deliver a shorter video",
		DurationShortfallAtRuntimeCode,
		float64(measuredAudioMS)/1000, float64(minDurationMS)/1000, float64(shortfall)/1000)
}
