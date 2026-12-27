package script

// effect_perceptibility.go — legal is not the same as visible.
//
// v4 shipped `scanlines: amount 0.08, wavelength 0.12`: both values were inside
// the contract's ranges, and both were invisible at 1080p. The render cost
// 35 minutes and the video was rebuilt from scratch. This file owns the two
// missing facts: which named presets are visible, and when a legal combination
// is not.
//
// 2026-12-13: the same failure shipped again with other types. The Rossella
// payloads declared `chromatic_aberration amount 0.18` (a sub-pixel offset: the
// renderer reads `amount` as PIXELS), `glitch 0.22` and `bloom radius 18 /
// intensity 0.28`, all legal, all invisible. Only scanlines had a floor, so the
// preflight stayed silent. Every effect type now declares the floor below which
// it draws nothing at 1080p (ticket effects-subs-plate-20261213/02).

import (
	"fmt"
	"math"
	"strings"
)

// ScanlinePreset is one named, perceptibility-tested scanline look.
type ScanlinePreset struct {
	Amount     float64
	Wavelength float64
}

// ScanlinePresets is the closed preset catalog. Preset and explicit
// amount/wavelength are mutually exclusive.
var ScanlinePresets = map[string]ScanlinePreset{
	"crt_subtle":  {Amount: 0.12, Wavelength: 0.020},
	"crt_visible": {Amount: 0.18, Wavelength: 0.025},
	"crt_strong":  {Amount: 0.24, Wavelength: 0.030},
}

// effectFloor is the lower bound of visibility for one parameter, in the
// renderer's native unit (pixels, 0..1 factor or degrees). A value below it is
// legal for the contract and invisible on a 1080p frame.
type effectFloor struct {
	field string
	floor float64
	value func(VideoClipEffectSpec) float64
	// when is nil for a required parameter. For an optional one it reports
	// whether the payload supplied it: the flat wire cannot tell an explicit
	// zero from an omitted key, so an unset sibling keeps its default.
	when func(VideoClipEffectSpec) bool
}

func supplied(f func(VideoClipEffectSpec) float64) func(VideoClipEffectSpec) bool {
	return func(e VideoClipEffectSpec) bool { return f(e) != 0 }
}

func amount(e VideoClipEffectSpec) float64       { return e.Amount }
func absAmount(e VideoClipEffectSpec) float64    { return math.Abs(e.Amount) }
func radius(e VideoClipEffectSpec) float64       { return e.Radius }
func intensity(e VideoClipEffectSpec) float64    { return e.Intensity }
func size(e VideoClipEffectSpec) float64         { return float64(e.Size) }
func blockSize(e VideoClipEffectSpec) float64    { return float64(e.BlockSize) }
func absAngle(e VideoClipEffectSpec) float64     { return math.Abs(e.Angle) }
func absCurvature(e VideoClipEffectSpec) float64 { return math.Abs(e.Curvature) }
func scaleDelta(e VideoClipEffectSpec) float64   { return math.Abs(e.Scale - 1) }

// effectVisibilityFloors is the per-type visibility floor at 1080p. Each floor
// sits BELOW every value shipped by the certified `clip_styles/fx-*.v1.json`
// presets, so a preset never warns: a warning on a certified look would mean
// the floor is wrong, and `TestEffectFloorsDoNotWarnOnCertifiedStyles` pins it.
//
// Values are in the unit the renderer consumes, not a normalized 0..1 scale:
//   - chromatic_aberration.amount is a PIXEL offset (default 2, bounds ±128);
//   - glitch amount fans out to wave amplitude 2.5% of the frame, ±8 px
//     chromatic split and 12% noise at amount 1.0;
//   - bloom radius is pixels, intensity a factor, threshold a luma gate.
var effectVisibilityFloors = map[string][]effectFloor{
	"glitch":               {{field: "amount", floor: 0.35, value: amount}},
	"chromatic_aberration": {{field: "amount", floor: 2, value: absAmount}},
	"bloom":                {{field: "radius", floor: 12, value: radius}, {field: "intensity", floor: 0.35, value: intensity}},
	"glow":                 {{field: "radius", floor: 8, value: radius}, {field: "intensity", floor: 0.15, value: intensity}},
	"noise":                {{field: "amount", floor: 0.02, value: amount}},
	"vignette":             {{field: "amount", floor: 0.05, value: amount}},
	"gaussian_blur":        {{field: "radius", floor: 1, value: radius}},
	"mosaic":               {{field: "block_size", floor: 2, value: blockSize}},
	"sharpen":              {{field: "amount", floor: 0.2, value: amount}},
	"halftone":             {{field: "size", floor: 2, value: size}, {field: "amount", floor: 0.05, value: amount}},
	"black_and_white":      {{field: "amount", floor: 0.1, value: amount}},
	"banded_grain":         {{field: "intensity", floor: 0.2, value: intensity}},
	"retro_tv":             {{field: "amount", floor: 0.15, value: amount}},
	"film_halation":        {{field: "intensity", floor: 0.3, value: intensity}},
	"anamorphic_streak":    {{field: "intensity", floor: 0.3, value: intensity}},
	"radial_blur":          {{field: "amount", floor: 0.2, value: amount}},
	"bulge":                {{field: "amount", floor: 0.05, value: absAmount}},
	"echo":                 {{field: "amount", floor: 0.05, value: amount}},
	"twirl":                {{field: "angle", floor: 5, value: absAngle}},
	"ripple":               {{field: "amount", floor: 0.05, value: amount}},
	"lens_distortion": {
		{field: "curvature", floor: 0.02, value: absCurvature, when: supplied(absCurvature)},
		{field: "scale", floor: 0.02, value: scaleDelta, when: supplied(scaleDelta)},
	},
}

// GridVisibilityFloor is the opacity below which a declared grid stops being a
// grid: the contract accepts (0,1], and 0.01 is a haze nobody sees.
const GridVisibilityFloor = 0.03

// EffectPerceptibilityWarnings reports legal-but-invisible combinations at
// 1080p. It never blocks: an operator may want a subliminal texture, but must
// see that choice BEFORE a long render, not after.
func EffectPerceptibilityWarnings(e VideoClipEffectSpec) []string {
	typ := strings.ToLower(strings.TrimSpace(e.Type))
	if typ == "scanlines" {
		return scanlineWarnings(e)
	}
	floors, ok := effectVisibilityFloors[typ]
	if !ok {
		return nil
	}
	var out []string
	for _, floor := range floors {
		if floor.when != nil && !floor.when(e) {
			continue
		}
		value := floor.value(e)
		if math.IsNaN(value) || value < floor.floor {
			out = append(out, fmt.Sprintf(
				"EFFECT_NEARLY_INVISIBLE: %s %s=%.3f is below the visible floor %.3f on 1080p",
				typ, floor.field, value, floor.floor))
		}
	}
	return out
}

// scanlineWarnings keeps the historical messages: wavelength is a fraction of
// the frame height, and amount is the modulation depth.
func scanlineWarnings(e VideoClipEffectSpec) []string {
	var out []string
	// wavelength is a fraction of the frame height: above 0.05 the lines are
	// wider than ~5px at 1080p and the downscale/encode erases them; below
	// 0.010 they alias into noise.
	if e.Wavelength > 0.05 || e.Wavelength < 0.010 {
		out = append(out, fmt.Sprintf(
			"EFFECT_NEARLY_INVISIBLE: scanlines wavelength=%.3f is outside the visible band 0.015-0.035 on 1080p", e.Wavelength))
	}
	if e.Amount < 0.10 {
		out = append(out, fmt.Sprintf(
			"EFFECT_NEARLY_INVISIBLE: scanlines amount=%.3f is below the visible floor 0.12-0.22 on 1080p", e.Amount))
	}
	return out
}

// GridPerceptibilityWarnings mirrors the effect floors for the procedural grid:
// a declared grid whose opacity is a haze draws nothing the viewer can name.
func GridPerceptibilityWarnings(grid *VideoClipGridSpec) []string {
	if grid == nil {
		return nil
	}
	if grid.Opacity < GridVisibilityFloor {
		return []string{fmt.Sprintf(
			"EFFECT_NEARLY_INVISIBLE: grid opacity=%.3f is below the visible floor %.2f on 1080p",
			grid.Opacity, GridVisibilityFloor)}
	}
	return nil
}

// ExpandEffectPreset turns a named scanline preset into the canonical numeric
// fields the renderer already understands. Explicit fields win, so the renderer
// contract stays unchanged.
func ExpandEffectPreset(e VideoClipEffectSpec) (VideoClipEffectSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(e.Preset))
	if preset == "" {
		return e, nil
	}
	if !strings.EqualFold(strings.TrimSpace(e.Type), "scanlines") {
		return e, fmt.Errorf("EFFECT_PRESET_UNSUPPORTED: preset %q requires type \"scanlines\", got %q", e.Preset, e.Type)
	}
	look, ok := ScanlinePresets[preset]
	if !ok {
		return e, fmt.Errorf("EFFECT_PRESET_UNKNOWN: %q is not one of crt_subtle, crt_visible, crt_strong", e.Preset)
	}
	if e.Amount != 0 || e.Wavelength != 0 {
		return e, fmt.Errorf("EFFECT_PRESET_CONFLICT: preset %q and explicit amount/wavelength are mutually exclusive", e.Preset)
	}
	e.Preset = preset
	e.Amount = look.Amount
	e.Wavelength = look.Wavelength
	return e, nil
}

// effectCap is the upper bound of a light-profile parameter, in the same unit
// as effectVisibilityFloors. The floors keep an effect visible; these caps keep
// a visible effect from making the underlying clip unreadable.
type effectCap struct {
	field string
	max   float64
	value func(VideoClipEffectSpec) float64
}

// effectLightCaps limits the "light" profile. Values above these limits are
// legal for the raw renderer but must be requested with "standard"/"strong".
var effectLightCaps = map[string][]effectCap{
	"glitch":               {{field: "amount", max: 0.10, value: amount}},
	"chromatic_aberration": {{field: "amount", max: 1.0, value: absAmount}},
	"gaussian_blur":        {{field: "radius", max: 0.40, value: radius}},
	"bloom":                {{field: "radius", max: 12, value: radius}, {field: "intensity", max: 0.20, value: intensity}},
	"glow":                 {{field: "radius", max: 14, value: radius}, {field: "intensity", max: 0.25, value: intensity}},
	"scanlines":            {{field: "amount", max: 0.20, value: amount}},
	"noise":                {{field: "amount", max: 0.05, value: amount}},
	"vignette":             {{field: "amount", max: 0.25, value: amount}},
	"mosaic":               {{field: "block_size", max: 6, value: blockSize}},
	"sharpen":              {{field: "amount", max: 0.50, value: amount}},
	"radial_blur":          {{field: "amount", max: 0.50, value: amount}},
	"bulge":                {{field: "amount", max: 0.10, value: absAmount}},
	"echo":                 {{field: "amount", max: 0.10, value: amount}},
	"twirl":                {{field: "angle", max: 10, value: absAngle}},
	"ripple":               {{field: "amount", max: 0.10, value: amount}},
}

// EffectProfileWarnings reports effects that are too heavy for an EXPLICIT
// light/clean profile. An omitted profile belongs to archived payloads whose
// renderer already exists; warning on them made canonical fixtures unlintable
// and never changed how those bytes were produced.
func EffectProfileWarnings(profile string, effects []VideoClipEffectSpec) []string {
	p := strings.ToLower(strings.TrimSpace(profile))
	if p != "light" && p != "clean" {
		return nil
	}
	var out []string
	for i, raw := range effects {
		effective := raw
		if strings.TrimSpace(effective.Preset) != "" {
			if expanded, err := ExpandEffectPreset(effective); err == nil {
				effective = expanded
			}
		}
		for _, cap := range effectLightCaps[strings.ToLower(strings.TrimSpace(effective.Type))] {
			if v := cap.value(effective); v > cap.max {
				out = append(out, fmt.Sprintf(
					"EFFECT_TOO_HEAVY: effects[%d] %s %s=%.3f supera il tetto %s %.3f",
					i, effective.Type, cap.field, v, profileOrDefault(p), cap.max))
			}
		}
	}
	return out
}

func profileOrDefault(p string) string {
	if p == "" {
		return "light"
	}
	return p
}
