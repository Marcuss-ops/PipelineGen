package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func envelopeWithEffect(effect scriptpkg.VideoClipEffectSpec) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID:     "epilogo-01",
		Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{Effects: []scriptpkg.VideoClipEffectSpec{effect}}},
	}}}
}

// TestSemanticWarningsFlagsInvisibleScanlines is the v4 regression: amount 0.08
// and wavelength 0.12 were legal and invisible, and nothing said so before the
// 35-minute render.
func TestSemanticWarningsFlagsInvisibleScanlines(t *testing.T) {
	warnings := SemanticWarnings(envelopeWithEffect(scriptpkg.VideoClipEffectSpec{
		Type: "scanlines", Amount: 0.08, Wavelength: 0.12,
	}))
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "EFFECT_NEARLY_INVISIBLE") {
		t.Fatalf("warnings = %v, want EFFECT_NEARLY_INVISIBLE", warnings)
	}
	if !strings.Contains(joined, "epilogo-01:") {
		t.Fatalf("warnings = %v, want the item ref", warnings)
	}
}

func TestSemanticWarningsAcceptsVisibleScanlinesAndPreset(t *testing.T) {
	if warnings := SemanticWarnings(envelopeWithEffect(scriptpkg.VideoClipEffectSpec{
		Type: "scanlines", Amount: 0.18, Wavelength: 0.025,
	})); len(warnings) != 0 {
		t.Fatalf("visible scanlines warned: %v", warnings)
	}
	if warnings := SemanticWarnings(envelopeWithEffect(scriptpkg.VideoClipEffectSpec{
		Type: "scanlines", Preset: "crt_visible",
	})); len(warnings) != 0 {
		t.Fatalf("preset warned: %v", warnings)
	}
}
