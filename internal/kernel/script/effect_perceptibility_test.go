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
	require.Empty(t, EffectPerceptibilityWarnings(VideoClipEffectSpec{Type: "noise", Amount: 0.35, Size: 2}))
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

// TestEffectPerceptibilityWarningsCoverEveryType pins the 2026-12-13 fix: every
// type in the closed catalog has a visibility floor, so a legal-but-invisible
// combination cannot pass the preflight in silence (ticket 02).
func TestEffectPerceptibilityWarningsCoverEveryType(t *testing.T) {
	for typ := range clipEffectSpecs {
		if typ == "scanlines" {
			continue // covered by its own band test: preset + explicit values
		}
		_, ok := effectVisibilityFloors[typ]
		require.Truef(t, ok, "effect type %q has no visibility floor: add one to effectVisibilityFloors", typ)
	}
}

// TestEffectPerceptibilityWarningsBelowFloorIsInvisible pins the exact payloads
// that shipped a Rossella render with no visible effect: every one of them was
// legal, so only this gate can catch them.
func TestEffectPerceptibilityWarningsBelowFloorIsInvisible(t *testing.T) {
	cases := []struct {
		name   string
		effect VideoClipEffectSpec
		want   []string
	}{
		{
			name:   "chromatic below 2 px (R25: amount 0.18)",
			effect: VideoClipEffectSpec{Type: "chromatic_aberration", Amount: 0.18},
			want:   []string{"chromatic_aberration amount=0.180", "floor 2.000"},
		},
		{
			name:   "glitch below 0.35 (R24: amount 0.22)",
			effect: VideoClipEffectSpec{Type: "glitch", Amount: 0.22},
			want:   []string{"glitch amount=0.220", "floor 0.350"},
		},
		{
			// R26 shipped radius 18 (above the 12 px floor, so it passes) with
			// intensity 0.28, which is the part that made the bloom invisible.
			name:   "bloom intensity below floor (R26: radius 18 / intensity 0.28)",
			effect: VideoClipEffectSpec{Type: "bloom", Radius: 18, Intensity: 0.28},
			want:   []string{"bloom intensity=0.280", "floor 0.350"},
		},
		{
			name:   "bloom radius below floor",
			effect: VideoClipEffectSpec{Type: "bloom", Radius: 6, Intensity: 0.9},
			want:   []string{"bloom radius=6.000", "floor 12.000"},
		},
		{
			name:   "mosaic single pixel",
			effect: VideoClipEffectSpec{Type: "mosaic", BlockSize: 1},
			want:   []string{"mosaic block_size=1.000", "floor 2.000"},
		},
		{
			name:   "blur under one pixel",
			effect: VideoClipEffectSpec{Type: "gaussian_blur", Radius: 0.4},
			want:   []string{"gaussian_blur radius=0.400", "floor 1.000"},
		},
		{
			name:   "glow too small",
			effect: VideoClipEffectSpec{Type: "glow", Radius: 4, Intensity: 0.1},
			want:   []string{"glow radius=4.000", "glow intensity=0.100"},
		},
		{
			name:   "noise below the floor",
			effect: VideoClipEffectSpec{Type: "noise", Amount: 0.01, Size: 2},
			want:   []string{"noise amount=0.010", "floor 0.020"},
		},
		{
			name:   "vignette barely there",
			effect: VideoClipEffectSpec{Type: "vignette", Amount: 0.02},
			want:   []string{"vignette amount=0.020", "floor 0.050"},
		},
		{
			name:   "sharpen too soft",
			effect: VideoClipEffectSpec{Type: "sharpen", Amount: 0.1},
			want:   []string{"sharpen amount=0.100", "floor 0.200"},
		},
		{
			name:   "black and white barely desaturated",
			effect: VideoClipEffectSpec{Type: "black_and_white", Amount: 0.05},
			want:   []string{"black_and_white amount=0.050", "floor 0.100"},
		},
		{
			name:   "lens distortion with no visible bend",
			effect: VideoClipEffectSpec{Type: "lens_distortion", Curvature: 0.005},
			want:   []string{"lens_distortion curvature=0.005", "floor 0.020"},
		},

		{
			name:   "twirl of two degrees",
			effect: VideoClipEffectSpec{Type: "twirl", Angle: 2},
			want:   []string{"twirl angle=2.000", "floor 5.000"},
		},
		{
			name:   "bulge almost flat",
			effect: VideoClipEffectSpec{Type: "bulge", Amount: -0.01},
			want:   []string{"bulge amount=0.010", "floor 0.050"},
		},
		{
			name:   "ripple below the floor",
			effect: VideoClipEffectSpec{Type: "ripple", Radius: 0.5, Amount: 0.01},
			want:   []string{"ripple amount=0.010", "floor 0.050"},
		},
		{
			name:   "halftone dots of one pixel",
			effect: VideoClipEffectSpec{Type: "halftone", Size: 1, Amount: 0.5},
			want:   []string{"halftone size=1.000", "floor 2.000"},
		},
		{
			name:   "radial blur barely smeared",
			effect: VideoClipEffectSpec{Type: "radial_blur", Amount: 0.1},
			want:   []string{"radial_blur amount=0.100", "floor 0.200"},
		},
		{
			name:   "retro tv at almost zero",
			effect: VideoClipEffectSpec{Type: "retro_tv", Amount: 0.05},
			want:   []string{"retro_tv amount=0.050", "floor 0.150"},
		},
		{
			name:   "film halation too dim",
			effect: VideoClipEffectSpec{Type: "film_halation", Intensity: 0.1},
			want:   []string{"film_halation intensity=0.100", "floor 0.300"},
		},
		{
			name:   "anamorphic streak too dim",
			effect: VideoClipEffectSpec{Type: "anamorphic_streak", Intensity: 0.2},
			want:   []string{"anamorphic_streak intensity=0.200", "floor 0.300"},
		},
		{
			name:   "echo too faint",
			effect: VideoClipEffectSpec{Type: "echo", Amount: 0.02},
			want:   []string{"echo amount=0.020", "floor 0.050"},
		},
		{
			name:   "banded grain too weak",
			effect: VideoClipEffectSpec{Type: "banded_grain", Intensity: 0.1},
			want:   []string{"banded_grain intensity=0.100", "floor 0.200"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			joined := strings.Join(EffectPerceptibilityWarnings(tc.effect), "\n")
			require.NotEmpty(t, joined, "expected a warning")
			require.True(t, strings.HasPrefix(joined, "EFFECT_NEARLY_INVISIBLE:"), "prefix: %s", joined)
			for _, want := range tc.want {
				require.Contains(t, joined, want)
			}
		})
	}
}

// TestEffectPerceptibilityWarningsVisibleValuesStaySilent is the other half:
// the certified bands of every type must never warn.
func TestEffectPerceptibilityWarningsVisibleValuesStaySilent(t *testing.T) {
	visible := []VideoClipEffectSpec{
		{Type: "glitch", Amount: 0.45},
		{Type: "chromatic_aberration", Amount: 6},
		{Type: "chromatic_aberration", Amount: -4},
		{Type: "bloom", Radius: 40, Intensity: 1.1, Threshold: 0.7},
		{Type: "glow", Radius: 24, Intensity: 0.6},
		{Type: "noise", Amount: 0.25, Size: 2},
		{Type: "vignette", Amount: 0.22, Radius: 0.75, Softness: 0.5},
		{Type: "gaussian_blur", Radius: 14},
		{Type: "mosaic", BlockSize: 28},
		{Type: "sharpen", Amount: 1.5},
		{Type: "halftone", Size: 8, Angle: 15, Amount: 0.8},
		{Type: "black_and_white", Amount: 1.0},
		{Type: "banded_grain", Intensity: 0.3, Speed: 1},
		{Type: "retro_tv", Amount: 0.6, Intensity: 0.45, Radius: 3, Size: 1, Speed: 18},
		{Type: "film_halation", Intensity: 1.0},
		{Type: "anamorphic_streak", Intensity: 1.2, Radius: 200},
		{Type: "radial_blur", Amount: 4, Size: 16},
		{Type: "bulge", Amount: 0.35, Radius: 0.6},
		{Type: "echo", Amount: 0.3},
		{Type: "twirl", Angle: 60, Radius: 0.55},
		{Type: "ripple", Radius: 0.6, Amount: 0.3, Speed: 1},
		{Type: "lens_distortion", Curvature: -0.35, Scale: 1.08},
		// scale 1.0 is the renderer default (no bend); the flat wire cannot tell
		// it from an omitted key, so it stays silent instead of guessing.
		{Type: "lens_distortion", Scale: 1.0},
		{Type: "scanlines", Amount: 0.18, Wavelength: 0.025},
		// Unknown types stay silent: validation owns the unsupported-type error.
		{Type: "not_a_real_effect"},
	}
	for _, effect := range visible {
		require.Emptyf(t, EffectPerceptibilityWarnings(effect), "visible %+v must not warn", effect)
	}
}

func TestGridPerceptibilityWarnings(t *testing.T) {
	require.Empty(t, GridPerceptibilityWarnings(nil))
	require.Empty(t, GridPerceptibilityWarnings(&VideoClipGridSpec{Opacity: 0.12, SpacingPX: 96}))

	warnings := GridPerceptibilityWarnings(&VideoClipGridSpec{Opacity: 0.01, SpacingPX: 96})
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], "EFFECT_NEARLY_INVISIBLE: grid opacity=0.010")
	require.Contains(t, warnings[0], "floor 0.03")
}

func TestEffectProfileLightRejectsHeavyDocumentaryStack(t *testing.T) {
	err := ValidateVideoClipEffectProfile("light", []VideoClipEffectSpec{
		{Type: "glitch", Amount: 0.35, Seed: 7},
		{Type: "chromatic_aberration", Amount: 2.4},
		{Type: "gaussian_blur", Radius: 1},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "EFFECT_TOO_HEAVY")
	require.NoError(t, ValidateVideoClipEffectProfile("light", []VideoClipEffectSpec{
		{Type: "vignette", Amount: 0.10, Radius: 0.90, Softness: 0.70},
	}))
	require.NoError(t, ValidateVideoClipEffectProfile("strong", []VideoClipEffectSpec{
		{Type: "glitch", Amount: 0.35, Seed: 7},
	}))
	require.ErrorContains(t, ValidateVideoClipEffectProfile("clean", []VideoClipEffectSpec{
		{Type: "vignette", Amount: 0.10, Radius: 0.90, Softness: 0.70},
	}), "clean")
}

func TestEffectProfileWarningsCoverHeavyStackWithoutBlocking(t *testing.T) {
	warnings := EffectProfileWarnings("light", []VideoClipEffectSpec{
		{Type: "glitch", Amount: 0.35, Seed: 7},
		{Type: "chromatic_aberration", Amount: 2.4},
		{Type: "gaussian_blur", Radius: 1},
	})
	joined := strings.Join(warnings, "\n")
	require.Contains(t, joined, "EFFECT_TOO_HEAVY")
	require.Contains(t, joined, "glitch amount=0.350")
	require.Contains(t, joined, "chromatic_aberration amount=2.400")
	require.Empty(t, EffectProfileWarnings("strong", []VideoClipEffectSpec{{Type: "glitch", Amount: 0.35}}))
	require.Empty(t, EffectProfileWarnings("", []VideoClipEffectSpec{{Type: "glitch", Amount: 0.35}}), "archived payloads without a profile are not warned")
}
