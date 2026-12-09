package script

// effect_perceptibility.go — legal is not the same as visible.
//
// v4 shipped `scanlines: amount 0.08, wavelength 0.12`: both values were inside
// the contract's ranges, and both were invisible at 1080p. The render cost
// 35 minutes and the video was rebuilt from scratch. This file owns the two
// missing facts: which named presets are visible, and when a legal combination
// is not.

import (
	"fmt"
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

// EffectPerceptibilityWarnings reports legal-but-invisible combinations at
// 1080p. It never blocks: an operator may want a subliminal texture, but must
// see that choice BEFORE a long render, not after.
func EffectPerceptibilityWarnings(e VideoClipEffectSpec) []string {
	if !strings.EqualFold(strings.TrimSpace(e.Type), "scanlines") {
		return nil
	}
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
