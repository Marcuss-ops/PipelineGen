package script

import "fmt"

// ValidateLocalizedSourceWindow is the canonical pure rule shared by the
// wiring validator, the submit-time preflight and the post-TTS gate.
// Durations are milliseconds; clipDurationMS <= 0 means "not certified here"
// and defers the physical check to the certified media path.
func ValidateLocalizedSourceWindow(sceneID string, sourceInMS, sourceOutMS, clipDurationMS, maxDurationMS int64) error {
	if clipDurationMS <= 0 {
		return nil
	}
	if sourceInMS < 0 || sourceOutMS < 0 {
		return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q negative window [%d,%d]ms", sceneID, sourceInMS, sourceOutMS)
	}
	if sourceInMS >= clipDurationMS {
		return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q source_in_ms=%d exceeds clip_duration_ms=%d", sceneID, sourceInMS, clipDurationMS)
	}
	if sourceOutMS > clipDurationMS {
		return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q source_out_ms=%d exceeds clip_duration_ms=%d; the source ends at %dms", sceneID, sourceOutMS, clipDurationMS, clipDurationMS)
	}
	if sourceOutMS > 0 && sourceOutMS <= sourceInMS {
		return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q empty window [%d,%d]ms", sceneID, sourceInMS, sourceOutMS)
	}
	// Historical behaviour: with no explicit source_out the whole physical
	// clip is the usable window, even when the request starts at an offset.
	available := clipDurationMS
	if sourceOutMS > 0 {
		available = sourceOutMS - sourceInMS
	}
	if maxDurationMS > available {
		return fmt.Errorf("LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP: scene %q max_duration_ms=%d exceeds usable window %dms; bind stock or split the scene instead of asking the source for missing frames", sceneID, maxDurationMS, available)
	}
	return nil
}
