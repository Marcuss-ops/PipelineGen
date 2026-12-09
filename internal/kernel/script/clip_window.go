package script

// clip_window.go — the ONE rule that turns a payload's (start_ms, duration_ms)
// pair into the source window a render will copy. The preflight, the editorial
// slot validator and the final-job builder all ask this function instead of
// each interpreting duration_ms differently.
//
// Why it exists (2026-12-09): three runs passed preflight and died after 90
// renders because the declared window was SHORTER than the physical clip. The
// preflight compared only overflow (requested > catalog), the builder copied the
// whole clip (17s for a declared 14s), and the final job then refused the
// mismatch with ±50ms. The defect was not a tolerance: there was no rule that
// distinguished "the whole clip" from "an explicit trim".

import "fmt"

// ClipDurationToleranceMS covers catalog rounding (durations are stored in whole
// seconds) and one frame at 24 fps. It does not cover a one-second difference:
// that is a defect, not noise.
const ClipDurationToleranceMS = 250

// ClipPlaybackWindow is the resolved source window.
type ClipPlaybackWindow struct {
	StartMS    int64
	DurationMS int64
	// FullClip is true when the window covers the whole source: the declared
	// duration must then match the catalog (within tolerance).
	FullClip bool
}

// ResolveClipPlaybackWindow is the single rule:
//
//   - start_ms > 0 + duration_ms > 0  → explicit trim; it must fit the catalog;
//   - start_ms == 0 + duration_ms > 0 → whole clip; |duration-catalog| <= tol;
//   - duration_ms == 0                → whole clip; duration = catalog-start.
//
// The "a shorter full clip needs start_ms > 0" rule is what makes the check
// useful: without it, a wrong whole-clip window and an intentional trim cannot
// be told apart.
func ResolveClipPlaybackWindow(startMS, durationMS, catalogMS int64) (ClipPlaybackWindow, error) {
	if startMS < 0 || durationMS < 0 {
		return ClipPlaybackWindow{}, fmt.Errorf("start_ms/duration_ms non possono essere negativi")
	}
	if catalogMS <= 0 {
		return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS}, nil
	}
	if durationMS == 0 {
		if startMS >= catalogMS {
			return ClipPlaybackWindow{}, fmt.Errorf("start_ms=%d oltre la durata catalogo=%d", startMS, catalogMS)
		}
		return ClipPlaybackWindow{StartMS: startMS, DurationMS: catalogMS - startMS, FullClip: startMS == 0}, nil
	}
	end := startMS + durationMS
	if end > catalogMS+ClipDurationToleranceMS {
		return ClipPlaybackWindow{}, fmt.Errorf(
			"finestra [%d,%d]ms supera la durata catalogo=%dms", startMS, end, catalogMS)
	}
	if startMS == 0 {
		delta := durationMS - catalogMS
		if delta < -ClipDurationToleranceMS || delta > ClipDurationToleranceMS {
			return ClipPlaybackWindow{}, fmt.Errorf(
				"clip intera dichiarata %dms ma catalogo %dms (delta %+dms, tolleranza ±%dms): per un trim esplicito serve start_ms > 0",
				durationMS, catalogMS, delta, ClipDurationToleranceMS)
		}
		return ClipPlaybackWindow{StartMS: 0, DurationMS: durationMS, FullClip: true}, nil
	}
	return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS}, nil
}
