package script

import (
	"encoding/json"
	"os"
	"slices"
	"sort"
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

// TestClipEffectSpecsMatchRendererClipRequired pins the Script table to the
// RenderingGen catalog: a type the script accepts but the renderer refuses (or
// the reverse) is a payload that passes preflight and fails after TTS. The JSON
// is the renderer's clipRequired list, checked in and regenerated from
// RenderingGen's semantic_effect_catalog.go.
func TestClipEffectSpecsMatchRendererClipRequired(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/operations/effect-required-params.json")
	if err != nil {
		t.Fatalf("read renderer snapshot: %v", err)
	}
	var renderer map[string][]string
	if err := json.Unmarshal(raw, &renderer); err != nil {
		t.Fatalf("decode renderer snapshot: %v", err)
	}
	if len(renderer) != len(clipEffectSpecs) {
		t.Fatalf("type count differs: renderer=%d script=%d", len(renderer), len(clipEffectSpecs))
	}
	for name, spec := range clipEffectSpecs {
		want, ok := renderer[name]
		if !ok {
			t.Fatalf("type %q is in Script but not in the renderer snapshot", name)
		}
		got := append([]string(nil), spec.required...)
		sort.Strings(got)
		sorted := append([]string(nil), want...)
		sort.Strings(sorted)
		if !slices.Equal(got, sorted) {
			t.Errorf("type %q: script requires %v, renderer requires %v", name, got, sorted)
		}
		if len(spec.requiredAny) > 0 {
			t.Errorf("type %q still uses requiringAny; the renderer requires every field", name)
		}
	}
}

// TestVignetteWithoutRadiusIsRejected is the regression from the Sauce Walka
// session: `{"type":"vignette","amount":0.3}` passed preflight and failed in
// RENDERING_VIDEO with "clip effect vignette requires radius".
func TestVignetteWithoutRadiusIsRejected(t *testing.T) {
	cases := []struct {
		effect VideoClipEffectSpec
		want   string
	}{
		{VideoClipEffectSpec{Type: "vignette", Amount: 0.3}, "radius"},
		{VideoClipEffectSpec{Type: "vignette", Amount: 0.3, Radius: 0.8}, "softness"},
		{VideoClipEffectSpec{Type: "halftone", Size: 8, Amount: 0.5}, "angle"},
		{VideoClipEffectSpec{Type: "bloom", Radius: 20}, "intensity"},
		{VideoClipEffectSpec{Type: "glow", Intensity: 1}, "radius"},
		{VideoClipEffectSpec{Type: "lens_distortion", Scale: 1.2}, "curvature"},
	}
	for _, tc := range cases {
		err := ValidateVideoClipEffects([]VideoClipEffectSpec{tc.effect}, nil)
		if err == nil {
			t.Fatalf("%+v should be rejected", tc.effect)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("error %q does not name %q", err, tc.want)
		}
	}
	// The full set is accepted, and the message lists every required field.
	ok := []VideoClipEffectSpec{
		{Type: "vignette", Amount: 0.3, Radius: 0.8, Softness: 0.55},
		{Type: "halftone", Size: 8, Angle: 45, Amount: 0.5},
		{Type: "bloom", Radius: 20, Intensity: 1},
		{Type: "glow", Radius: 20, Intensity: 1},
		{Type: "lens_distortion", Curvature: 0.2},
	}
	if err := ValidateVideoClipEffects(ok, nil); err != nil {
		t.Fatalf("complete effects rejected: %v", err)
	}
	err := ValidateVideoClipEffects([]VideoClipEffectSpec{{Type: "vignette", Amount: 0.3}}, nil)
	if err == nil || !strings.Contains(err.Error(), "amount, radius, softness") {
		t.Fatalf("message does not list every required field: %v", err)
	}
}
