package script

import (
	"strings"
	"testing"
)

// TestValidateVideoClipEffectsFilmSet pins the new cinematic effects: each
// visible parameter is accepted inside its renderer bounds, and a missing or
// out-of-range defining parameter fails closed instead of rendering nothing.
func TestValidateVideoClipEffectsFilmSet(t *testing.T) {
	valid := []VideoClipEffectSpec{
		{Type: "retro_tv", Amount: 0.4, Intensity: 0.1, Radius: 8, Size: 3, Speed: 24, Seed: 7},
		{Type: "film_halation", Intensity: 0.5, Threshold: 0.85, Softness: 0.15, Radius: 12},
		{Type: "anamorphic_streak", Intensity: 0.35, Threshold: 0.85, Softness: 0.1, Radius: 128},
		{Type: "radial_blur", Amount: 0.6, Size: 8},
		{Type: "bulge", Amount: 0.4, Radius: 0.5},
		{Type: "echo", Amount: 0.5, Size: 3},
		{Type: "twirl", Angle: 90, Radius: 0.5},
		{Type: "ripple", Radius: 0.25, Amount: 0.05, Speed: 1.5},
	}
	if err := ValidateVideoClipEffects(valid, nil); err != nil {
		t.Fatalf("valid film effects rejected: %v", err)
	}

	cases := []struct {
		name   string
		effect VideoClipEffectSpec
		want   string
	}{
		{"retro_tv without amount", VideoClipEffectSpec{Type: "retro_tv"}, "amount"},
		{"retro_tv speed above bound", VideoClipEffectSpec{Type: "retro_tv", Amount: 0.3, Speed: 121}, "speed"},
		{"film_halation without intensity", VideoClipEffectSpec{Type: "film_halation"}, "intensity"},
		{"film_halation radius above bound", VideoClipEffectSpec{Type: "film_halation", Intensity: 1, Radius: 65}, "radius"},
		{"anamorphic_streak without intensity", VideoClipEffectSpec{Type: "anamorphic_streak"}, "intensity"},
		{"radial_blur without amount", VideoClipEffectSpec{Type: "radial_blur"}, "amount"},
		{"radial_blur above bound", VideoClipEffectSpec{Type: "radial_blur", Amount: 11}, "amount"},
		{"bulge without amount", VideoClipEffectSpec{Type: "bulge"}, "amount"},
		{"bulge above bound", VideoClipEffectSpec{Type: "bulge", Amount: 1.5}, "amount"},
		{"echo without amount", VideoClipEffectSpec{Type: "echo"}, "amount"},
		{"echo too many echoes", VideoClipEffectSpec{Type: "echo", Amount: 0.5, Size: 9}, "size"},
		{"twirl without angle", VideoClipEffectSpec{Type: "twirl", Radius: 0.5}, "angle"},
		{"twirl radius above bound", VideoClipEffectSpec{Type: "twirl", Angle: 90, Radius: 3}, "radius"},
		{"ripple without radius", VideoClipEffectSpec{Type: "ripple", Amount: 0.1}, "radius"},
		{"ripple amount above bound", VideoClipEffectSpec{Type: "ripple", Radius: 0.3, Amount: 1.5}, "amount"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateVideoClipEffects([]VideoClipEffectSpec{tc.effect}, nil)
			if err == nil {
				t.Fatalf("%+v should be rejected", tc.effect)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not name %q", err, tc.want)
			}
		})
	}
}
