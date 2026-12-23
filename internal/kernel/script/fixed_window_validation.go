package script

import "fmt"

// FixedSectionWindowWarnings reports protective sections whose declared
// playback window does not fit the shortest clip. Since 2026-12-23 these are
// WARNINGS, not submission errors: the runtime resolves the window against
// the certified source duration and clamps it (ResolveClipPlaybackWindow,
// ApplyFixedPlaybackWindow). A 2.8 s microclip is a valid intro; rejecting the
// whole job because the caller wrote a 10 s window is the wrong trade.
func FixedSectionWindowWarnings(section *FixedSection, durations map[string]int64) []string {
	if section == nil || len(durations) == 0 {
		return nil
	}
	policy := section.NormalizedPlayback()
	if policy.SourceOutMS <= 0 {
		return nil
	}
	var notes []string
	for _, clipID := range section.NormalizedClipIDs() {
		duration, known := durations[clipID]
		if !known || duration <= 0 {
			continue
		}
		if policy.SourceInMS >= duration {
			notes = append(notes, fmt.Sprintf(
				"clip %s: playback.source_in_ms %dms supera la durata %dms; userò l'intera clip come finestra normalizzata",
				clipID, policy.SourceInMS, duration))
			continue
		}
		if policy.SourceOutMS > duration {
			notes = append(notes, fmt.Sprintf(
				"clip %s: playback window [%d,%d]ms supera la durata %dms; la finestra verrà limitata a %dms",
				clipID, policy.SourceInMS, policy.SourceOutMS, duration, duration-policy.SourceInMS))
		}
	}
	return notes
}

// FixedSectionWindowErrors is retained for callers that still expect the old
// name, but it no longer blocks a job on clip length. Kept as a thin wrapper
// so no external package breaks while the capability wiring moves to warnings.
func FixedSectionWindowErrors(section *FixedSection, durations map[string]int64) []string {
	return FixedSectionWindowWarnings(section, durations)
}
