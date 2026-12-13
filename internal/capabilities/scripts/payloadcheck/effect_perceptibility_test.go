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

// TestSemanticWarningsFlagsSubPixelEffects is the 2026-12-13 regression: the
// R24/R25/R26 payloads declared effects that were legal and invisible, and the
// preflight said nothing because only scanlines had a floor.
func TestSemanticWarningsFlagsSubPixelEffects(t *testing.T) {
	cases := []struct {
		name   string
		effect scriptpkg.VideoClipEffectSpec
		want   string
	}{
		{"chromatic", scriptpkg.VideoClipEffectSpec{Type: "chromatic_aberration", Amount: 0.18}, "chromatic_aberration amount=0.180"},
		{"glitch", scriptpkg.VideoClipEffectSpec{Type: "glitch", Amount: 0.22}, "glitch amount=0.220"},
		{"bloom", scriptpkg.VideoClipEffectSpec{Type: "bloom", Radius: 18, Intensity: 0.28}, "bloom intensity=0.280"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			joined := strings.Join(SemanticWarnings(envelopeWithEffect(tc.effect)), "\n")
			if !strings.Contains(joined, "EFFECT_NEARLY_INVISIBLE") || !strings.Contains(joined, tc.want) {
				t.Fatalf("warnings = %q, want %s", joined, tc.want)
			}
			if !strings.Contains(joined, "epilogo-01:") {
				t.Fatalf("warnings = %q, want the item ref", joined)
			}
		})
	}
}

// TestSemanticWarningsFlagsHazyGrid covers the grid half of the floor check: a
// grid whose opacity draws a haze nobody can name.
func TestSemanticWarningsFlagsHazyGrid(t *testing.T) {
	envelope := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "corpo-01",
		Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{
			Grid: &scriptpkg.VideoClipGridSpec{Style: "lines", SpacingPX: 96, LineWidthPX: 1, Color: "#FFFFFF", Opacity: 0.01},
		}},
	}}}
	joined := strings.Join(SemanticWarnings(envelope), "\n")
	if !strings.Contains(joined, "EFFECT_NEARLY_INVISIBLE: grid opacity=0.010") {
		t.Fatalf("warnings = %q, want a grid opacity warning", joined)
	}

	visible := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "corpo-01",
		Output: scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{
			Grid: &scriptpkg.VideoClipGridSpec{Style: "lines", SpacingPX: 96, LineWidthPX: 1, Color: "#FFFFFF", Opacity: 0.12},
		}},
	}}}
	if warnings := SemanticWarnings(visible); len(warnings) != 0 {
		t.Fatalf("visible grid warned: %v", warnings)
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
