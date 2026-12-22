package localization

import "strings"

// IsSubtitleSimple is the restrictive VS-10 classifier: only a clip-only
// render with burned subtitles and no general graph features may take the
// specialized Chronon path. A false positive here would change pixels, so
// anything unknown stays on the general path.
func IsSubtitleSimple(plan LocalizedClipPlan) bool {
	if plan.DisableSubtitleBurn || strings.TrimSpace(plan.SubtitleSHA256) == "" {
		return false
	}
	if len(plan.Effects) > 0 || plan.Grid != nil || len(plan.Overlays) > 0 {
		return false
	}
	if mode := strings.TrimSpace(plan.BackgroundMode); mode != "" && mode != "none" {
		return false
	}
	if plan.WatermarkSpec != nil {
		return false
	}
	if strings.TrimSpace(plan.OutputProfileHash) == "" {
		return false
	}
	return true
}
