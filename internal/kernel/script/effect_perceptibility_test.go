package script

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEffectPerceptibilityWarningsInvisibleScanlines(t *testing.T) {
	warnings := EffectPerceptibilityWarnings(VideoClipEffectSpec{Type: "scanlines", Amount: 0.08, Wavelength: 0.12})
	require.Len(t, warnings, 2)
	require.True(t, strings.HasPrefix(warnings[0], "EFFECT_NEARLY_INVISIBLE:"))
	require.Contains(t, warnings[0], "wavelength=0.120")
	require.Contains(t, warnings[1], "amount=0.080")
}

func TestEffectPerceptibilityWarningsVisibleAndOtherTypes(t *testing.T) {
	require.Empty(t, EffectPerceptibilityWarnings(VideoClipEffectSpec{Type: "scanlines", Amount: 0.18, Wavelength: 0.025}))
	require.Empty(t, EffectPerceptibilityWarnings(VideoClipEffectSpec{Type: "noise", Amount: 0.01, Wavelength: 0.2}))
}

func TestExpandEffectPresetTurnsLookIntoNumbers(t *testing.T) {
	for _, tc := range []struct {
		preset     string
		amount     float64
		wavelength float64
	}{
		{"crt_subtle", 0.12, 0.020},
		{"crt_visible", 0.18, 0.025},
		{"crt_strong", 0.24, 0.030},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			e, err := ExpandEffectPreset(VideoClipEffectSpec{Type: "scanlines", Preset: tc.preset})
			require.NoError(t, err)
			require.Equal(t, tc.amount, e.Amount)
			require.Equal(t, tc.wavelength, e.Wavelength)
			require.Empty(t, EffectPerceptibilityWarnings(e), "every shipped preset must be visible")
		})
	}
}

func TestExpandEffectPresetRejectsConflictsAndUnknownValues(t *testing.T) {
	_, err := ExpandEffectPreset(VideoClipEffectSpec{Type: "scanlines", Preset: "crt_visible", Amount: 0.2})
	require.ErrorContains(t, err, "EFFECT_PRESET_CONFLICT")

	_, err = ExpandEffectPreset(VideoClipEffectSpec{Type: "scanlines", Preset: "crt_visible", Wavelength: 0.03})
	require.ErrorContains(t, err, "EFFECT_PRESET_CONFLICT")

	_, err = ExpandEffectPreset(VideoClipEffectSpec{Type: "scanlines", Preset: "crt_cinema"})
	require.ErrorContains(t, err, "EFFECT_PRESET_UNKNOWN")

	_, err = ExpandEffectPreset(VideoClipEffectSpec{Type: "noise", Preset: "crt_visible"})
	require.ErrorContains(t, err, "EFFECT_PRESET_UNSUPPORTED")
}

func TestValidateVideoClipEffectsAcceptsPresetAndRejectsConflict(t *testing.T) {
	require.NoError(t, ValidateVideoClipEffects([]VideoClipEffectSpec{{Type: "scanlines", Preset: "crt_visible"}}, nil))

	err := ValidateVideoClipEffects([]VideoClipEffectSpec{{Type: "scanlines", Preset: "crt_visible", Amount: 0.2}}, nil)
	require.ErrorContains(t, err, "EFFECT_PRESET_CONFLICT")

	err = ValidateVideoClipEffects([]VideoClipEffectSpec{{Type: "glitch", Amount: 0.2, Preset: "crt_visible"}}, nil)
	require.ErrorContains(t, err, "preset")
}
