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

// ResolveClipPlaybackWindow is the single rule that turns the declared
// window into the bytes the renderer will copy. It CLAMPS to the certified
// catalog duration instead of refusing the payload: a microclip used as an
// intro is still a valid editorial choice, and the job must not be rejected
// because a declared 10 s window met a 3 s clip. Negative values remain a
// structural error; every length mismatch is normalized and reportable.
func ResolveClipPlaybackWindow(startMS, durationMS, catalogMS int64) (ClipPlaybackWindow, error) {
	if startMS < 0 || durationMS < 0 {
		return ClipPlaybackWindow{}, fmt.Errorf("start_ms/duration_ms non possono essere negativi")
	}
	if catalogMS <= 0 {
		return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS}, nil
	}
	if startMS >= catalogMS {
		// The declared start cannot be honored; the only safe normalization
		// is the whole certified source, not a zero-length render.
		return ClipPlaybackWindow{StartMS: 0, DurationMS: catalogMS, FullClip: true}, nil
	}
	if durationMS == 0 {
		return ClipPlaybackWindow{StartMS: startMS, DurationMS: catalogMS - startMS, FullClip: startMS == 0}, nil
	}
	end := startMS + durationMS
	if end > catalogMS {
		durationMS = catalogMS - startMS
	}
	fullClip := startMS == 0 && durationMS >= catalogMS-ClipDurationToleranceMS
	return ClipPlaybackWindow{StartMS: startMS, DurationMS: durationMS, FullClip: fullClip}, nil
}
