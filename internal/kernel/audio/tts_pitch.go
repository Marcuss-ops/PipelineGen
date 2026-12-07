package audio

import (
	"fmt"
	"strconv"
	"strings"
)

// NormalizeTTSPitch converts a caller-facing Edge TTS pitch offset into the
// signed-Hz form the provider accepts ("+0Hz", "-12Hz"). The empty string
// means "the voice's natural pitch" and stays empty, so a language without an
// explicit offset keeps byte-identical behaviour and cache keys.
//
// Edge accepts a signed integer number of Hz. The window is deliberately
// narrow: this is a tone adjustment on top of a chosen voice, not a formant
// shift, and a value outside ±100 Hz is a configuration error rather than an
// editorial choice.
func NormalizeTTSPitch(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasSuffix(lower, "hz") {
		return "", fmt.Errorf("expected a signed Hz offset such as \"-12Hz\"")
	}
	value := strings.TrimSpace(lower[:len(lower)-2])
	// Edge's own grammar requires an explicit sign; accept nothing looser
	// so a config typo cannot silently mean "natural".
	if !strings.HasPrefix(value, "+") && !strings.HasPrefix(value, "-") {
		return "", fmt.Errorf("expected a signed Hz offset such as \"-12Hz\"")
	}
	hz, err := strconv.Atoi(value)
	if err != nil || hz < -100 || hz > 100 {
		return "", fmt.Errorf("expected a signed Hz offset in [-100Hz, +100Hz]")
	}
	return fmt.Sprintf("%+dHz", hz), nil
}
