package cliprender

import (
	"strings"
	"testing"
)

// TestValidateClipEffectsRejectsInvisibleEffect pins the P3 no-op guard: a
// declared effect whose defining parameter is missing renders nothing because
// the wire default is zero, so the payload is rejected instead of being
// shipped as decoration that draws no pixels.
func TestValidateClipEffectsRejectsInvisibleEffect(t *testing.T) {
	cases := []struct {
		name    string
		effect  ClipEffectSpec
		missing string
	}{
		{"glitch without amount", ClipEffectSpec{Type: "glitch"}, "amount"},
		{"scanlines without amount", ClipEffectSpec{Type: "scanlines", Wavelength: 0.05}, "amount"},
		{"scanlines without wavelength", ClipEffectSpec{Type: "scanlines", Amount: 0.1}, "wavelength"},
		{"chromatic_aberration without amount", ClipEffectSpec{Type: "chromatic_aberration"}, "amount"},
		{"halftone without size", ClipEffectSpec{Type: "halftone", Amount: 0.7}, "size"},
		{"halftone without angle", ClipEffectSpec{Type: "halftone", Size: 8, Amount: 0.7}, "angle"},
		{"halftone without amount", ClipEffectSpec{Type: "halftone", Size: 8, Angle: 45}, "amount"},
		{"mosaic without block_size", ClipEffectSpec{Type: "mosaic"}, "block_size"},
		{"vignette without amount", ClipEffectSpec{Type: "vignette", Radius: 0.5}, "amount"},
		{"gaussian_blur without radius", ClipEffectSpec{Type: "gaussian_blur"}, "radius"},
		{"noise without amount", ClipEffectSpec{Type: "noise", Size: 1}, "amount"},
		{"noise without size", ClipEffectSpec{Type: "noise", Amount: 0.1}, "size"},
		{"sharpen without amount", ClipEffectSpec{Type: "sharpen"}, "amount"},
		{"banded_grain without intensity", ClipEffectSpec{Type: "banded_grain"}, "intensity"},
		{"glow without radius", ClipEffectSpec{Type: "glow", Intensity: 1}, "radius"},
		{"glow without intensity", ClipEffectSpec{Type: "glow", Radius: 20}, "intensity"},
		{"bloom without radius", ClipEffectSpec{Type: "bloom", Threshold: 0.6, Intensity: 1}, "radius"},
		{"bloom without intensity", ClipEffectSpec{Type: "bloom", Radius: 20}, "intensity"},
		{"lens_distortion without curvature", ClipEffectSpec{Type: "lens_distortion", Scale: 1.1}, "curvature"},
		{"black_and_white without amount", ClipEffectSpec{Type: "black_and_white"}, "amount"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateClipEffects([]ClipEffectSpec{tc.effect}, nil)
			if err == nil {
				t.Fatalf("expected %s to be rejected as a no-op", tc.effect.Type)
			}
			if !strings.Contains(err.Error(), "effects[0]."+tc.missing) {
				t.Fatalf("error should name %s, got %v", tc.missing, err)
			}
			if !strings.Contains(err.Error(), tc.effect.Type) {
				t.Fatalf("error should name the effect type, got %v", err)
			}
		})
	}
}

// TestValidateClipEffectsAcceptsVisibleEffect is the other half of the
// contract: supplying the defining parameter (or one member of a required-any
// group) keeps the historical bounds checks, so the guard never rejects a look
// the renderer can actually draw.
func TestValidateClipEffectsAcceptsVisibleEffect(t *testing.T) {
	effects := []ClipEffectSpec{
		{Type: "glitch", Amount: 0.4},
		{Type: "scanlines", Amount: 0.1, Wavelength: 0.05},
		{Type: "mosaic", BlockSize: 12},
		{Type: "chromatic_aberration", Amount: 6},
		{Type: "halftone", Size: 8, Angle: 45, Amount: 0.7},
		{Type: "vignette", Amount: 0.6, Radius: 0.4, Softness: 0.5},
		{Type: "gaussian_blur", Radius: 4},
		{Type: "noise", Amount: 0.1, Size: 1},
		{Type: "glow", Radius: 20, Intensity: 1.2},
		{Type: "bloom", Radius: 20, Intensity: 1},
		{Type: "lens_distortion", Curvature: 0.2, Scale: 1.1},
	}
	// The catalog has more visible types than MaxClipEffects allows in one
	// payload, so validate them in two batches.
	if err := ValidateClipEffects(effects, nil); err != nil {
		t.Fatalf("visible effects should validate, got %v", err)
	}
	if err := ValidateClipEffects([]ClipEffectSpec{
		{Type: "sharpen", Amount: 0.8},
		{Type: "banded_grain", Intensity: 0.5},
		{Type: "black_and_white", Amount: 1},
	}, nil); err != nil {
		t.Fatalf("visible effects should validate, got %v", err)
	}
}

// TestValidateClipEffectsBlackAndWhiteBounds pins the archival treatment
// contract: 1.0 is full desaturation, 0.5 keeps half the colour, and anything
// outside the unit range is a payload bug rather than a look. An explicit 0 is
// indistinguishable from an omitted key on the flat transport, so it is
// rejected by the no-op guard above: declaring the treatment and asking for no
// treatment is the payload bug that guard exists for.
func TestValidateClipEffectsBlackAndWhiteBounds(t *testing.T) {
	for _, amount := range []float64{0.5, 1} {
		if err := ValidateClipEffects([]ClipEffectSpec{{Type: "black_and_white", Amount: amount}}, nil); err != nil {
			t.Fatalf("amount %v should validate, got %v", amount, err)
		}
	}
	if err := ValidateClipEffects([]ClipEffectSpec{{Type: "black_and_white", Amount: 0}}, nil); err == nil || !strings.Contains(err.Error(), "needs amount to be visible") {
		t.Fatalf("amount 0 must be rejected as a declared no-op, got %v", err)
	}
	for _, amount := range []float64{-0.1, 1.5} {
		err := ValidateClipEffects([]ClipEffectSpec{{Type: "black_and_white", Amount: amount}}, nil)
		if err == nil || !strings.Contains(err.Error(), "amount must be in [0,1]") {
			t.Fatalf("amount %v: got %v", amount, err)
		}
	}
}

// TestValidateClipGridRejectsInvisibleOrOverlappingLook pins the grid half of
// the same no-op guard: opacity 0 is the zero value of an omitted field, and a
// dot wider than half a cell turns the grid into a single smudge. Both were
// accepted before, so a grid could ship that drew nothing or drew mush.
func TestValidateClipGridRejectsInvisibleOrOverlappingLook(t *testing.T) {
	valid := &ClipGridSpec{
		Style:       "lines",
		SpacingPX:   72,
		LineWidthPX: 1,
		Color:       "#D8D3C8",
		Opacity:     0.14,
	}
	if err := ValidateClipEffects(nil, valid); err != nil {
		t.Fatalf("visible grid should validate, got %v", err)
	}
	invisible := *valid
	invisible.Opacity = 0
	if err := ValidateClipEffects(nil, &invisible); err == nil || !strings.Contains(err.Error(), "grid.opacity must be in (0,1]") {
		t.Fatalf("opacity 0 must be rejected as an invisible grid, got %v", err)
	}
	overRange := *valid
	overRange.Opacity = 1.4
	if err := ValidateClipEffects(nil, &overRange); err == nil || !strings.Contains(err.Error(), "grid.opacity must be in (0,1]") {
		t.Fatalf("opacity 1.4 must be rejected, got %v", err)
	}
	dots := &ClipGridSpec{Style: "dots", SpacingPX: 40, DotRadiusPX: 3, Color: "#FFFFFF", Opacity: 0.3}
	if err := ValidateClipEffects(nil, dots); err != nil {
		t.Fatalf("dots inside half a cell should validate, got %v", err)
	}
	overlapping := *dots
	overlapping.DotRadiusPX = 64
	if err := ValidateClipEffects(nil, &overlapping); err == nil || !strings.Contains(err.Error(), "must not exceed half of grid.spacing_px") {
		t.Fatalf("dot radius above half the spacing must be rejected, got %v", err)
	}
}
