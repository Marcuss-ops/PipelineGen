package script

import "fmt"

// FixedSectionWindowErrors reports the playback windows of a protected fixed
// section (items[].intro / items[].outro) that none of its clips can satisfy.
//
// The section carries ONE FixedPlaybackPolicy and the timeline compiler applies
// it to every clip of the section, so the window must fit the SHORTEST clip.
// The preflight already resolves each clip and measures its duration; without
// this comparison a 9 s window over a 6.486 s hook passed every gate and died
// later in COMPILING_AUDIO with "source window [0,9000]ms exceeds original audio
// duration 6486ms" (2026-12-06, ticket 16).
//
// durations is keyed by clip id and carries measured milliseconds. A clip with
// no measured duration is skipped: the asset gate already reports it as
// unverifiable, and this check must never invent a duration to fail on.
func FixedSectionWindowErrors(section *FixedSection, durations map[string]int64) []string {
	if section == nil || len(durations) == 0 {
		return nil
	}
	policy := section.NormalizedPlayback()
	if policy.SourceOutMS <= 0 {
		// The normalizer only leaves the window empty when both endpoints are
		// zero, and it then applies the canonical default duration.
		return nil
	}
	var problems []string
	for _, clipID := range section.NormalizedClipIDs() {
		duration, known := durations[clipID]
		if !known || duration <= 0 {
			continue
		}
		if policy.SourceInMS >= duration {
			problems = append(problems, fmt.Sprintf(
				"clip %s: playback.source_in_ms %dms is at or past the clip duration %dms", clipID, policy.SourceInMS, duration))
			continue
		}
		if policy.SourceOutMS > duration {
			problems = append(problems, fmt.Sprintf(
				"clip %s: playback window [%d,%d]ms exceeds the clip duration %dms (the section applies one window to every clip, so the shortest clip decides)",
				clipID, policy.SourceInMS, policy.SourceOutMS, duration))
		}
	}
	return problems
}
