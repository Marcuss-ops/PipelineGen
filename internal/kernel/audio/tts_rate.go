package audio

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DefaultTTSRate is the canonical speaking rate for narration when the caller
// omits output.tts_rate. Natural speed is the product default: a slower rate
// must be requested explicitly, never applied silently.
const DefaultTTSRate = "+0%"

// TTS rate provenance values recorded in job metadata.
const (
	TTSRateSourceDefault  = "default"
	TTSRateSourceExplicit = "explicit"
)

// NormalizeTTSRate converts every caller-facing tts_rate spelling into the
// signed-percentage form Edge TTS expects ("+10%", "-20%") and reports whether
// it came from the caller or the canonical default.
//
// Accepted inputs:
//
//	""             -> DefaultTTSRate (source=default)
//	"+10%", "10%" -> "+10%"        (source=explicit)
//	"1.1x", "1.1" -> "+10%"        (source=explicit)
//	"0.8x", "0.8" -> "-20%"        (source=explicit)
//
// The percentage must stay in Edge's supported [-50%, +100%] window; the
// multiplier spelling is the same window expressed as [0.5x, 2.0x]. The
// canonical output is what reaches the TTS provider AND the cache
// fingerprint, so "1.1x" and "+10%" share one cache entry.
func NormalizeTTSRate(raw string) (rate string, source string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultTTSRate, TTSRateSourceDefault, nil
	}
	if strings.HasSuffix(trimmed, "%") {
		value := strings.TrimSuffix(strings.TrimPrefix(trimmed, "+"), "%")
		n, parseErr := strconv.Atoi(value)
		if parseErr != nil || n < -50 || n > 100 {
			return "", "", fmt.Errorf("expected -50%%..+100%% or a multiplier 0.5x..2.0x")
		}
		return fmt.Sprintf("%+d%%", n), TTSRateSourceExplicit, nil
	}

	multiplier := trimmed
	if strings.HasSuffix(strings.ToLower(multiplier), "x") {
		multiplier = multiplier[:len(multiplier)-1]
	}
	factor, parseErr := strconv.ParseFloat(multiplier, 64)
	if parseErr != nil || math.IsNaN(factor) || math.IsInf(factor, 0) || factor <= 0 {
		return "", "", fmt.Errorf("expected -50%%..+100%% or a multiplier 0.5x..2.0x")
	}
	pct := int(math.Round((factor - 1.0) * 100))
	if pct < -50 || pct > 100 {
		return "", "", fmt.Errorf("multiplier %.4gx is outside 0.5x..2.0x", factor)
	}
	return fmt.Sprintf("%+d%%", pct), TTSRateSourceExplicit, nil
}
