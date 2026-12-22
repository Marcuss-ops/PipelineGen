package mediapreflight

import "strings"

// StableCodes is the single source of truth for deterministic preflight
// failures. The retry classifier and the durable failure classifier both
// consume it: keeping two hard-coded lists lets them drift and turns a
// preflight refusal back into a generic, retryable MEDIA_PREFLIGHT_FAILED.
//
// These codes are contract identities, not prose: a caller may branch on them
// and must see the same spelling in the error code and in the failure class.
var StableCodes = []string{
	"SUBTITLE_TRANSLATOR_UNAVAILABLE",
	"WINDOW_BUDGET_SHORTFALL",
	"ASSET_NOT_REGISTERED",
	"FONT_UNAVAILABLE",
	"BACKEND_UNAVAILABLE",
}

// StableCodeIn returns the first stable code contained in msg (case
// insensitive), or "". It is shared by deriveErrorCode and classifyRunFailure
// so the same message can never be classified differently by the two paths.
func StableCodeIn(msg string) string {
	upper := strings.ToUpper(strings.TrimSpace(msg))
	for _, code := range StableCodes {
		if strings.Contains(upper, code) {
			return code
		}
	}
	return ""
}
