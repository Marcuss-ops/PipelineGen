// Package mediacontracts renders the cross-language media constants from the
// one JSON contract.
//
// The frame grid, the transition bounds and per-preset durations, and the
// light-leak cap are facts BOTH languages implement: the Go producer renders
// and clamps with them, and the BrainRust planner caps its overlays with the
// same numbers. Hand-maintained copies drifted silently (a 25 fps audio
// master against a 24 fps video grid is a lip-sync break), so the JSON is the
// one origin and the Go and Rust files below are its output.
package mediacontracts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// SourcePath is the one origin, relative to the PipelineGen repository root.
const SourcePath = "contracts/media-constants-v1/media-constants.json"

// Default output paths, relative to the PipelineGen repository root. The Rust
// file lives in the sibling BrainRust checkout.
const (
	DefaultGoPath   = "internal/kernel/media/mediaconstants/generated.go"
	DefaultRustPath = "../BrainRust/overlay-compiler/src/editorial_plan_v2/generated_media_constants.rs"
)

// Constants is the wire shape of the JSON contract.
type Constants struct {
	Version   int `json:"version"`
	Canonical struct {
		FPSNum int `json:"fps_num"`
		FPSDen int `json:"fps_den"`
	} `json:"canonical"`
	Transition struct {
		MinMS              int64            `json:"min_ms"`
		MaxFastMS          int64            `json:"max_fast_ms"`
		MaxFractionPercent int64            `json:"max_fraction_percent"`
		PresetDefaultMS    map[string]int64 `json:"preset_default_ms"`
	} `json:"transition"`
	LightLeak struct {
		MaxDurationUS int64 `json:"max_duration_us"`
	} `json:"light_leak"`
}

// Parse decodes and validates the contract. A zero or negative number, an
// inverted bound, or an empty preset table is rejected here: a generated
// constant of 0 would silently disable a clamp downstream.
func Parse(raw []byte) (Constants, error) {
	var constants Constants
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&constants); err != nil {
		return constants, err
	}
	if constants.Version != 1 {
		return constants, fmt.Errorf("version %d is not 1", constants.Version)
	}
	if constants.Canonical.FPSNum <= 0 || constants.Canonical.FPSDen <= 0 {
		return constants, fmt.Errorf("canonical fps %d/%d must be positive", constants.Canonical.FPSNum, constants.Canonical.FPSDen)
	}
	transition := constants.Transition
	if transition.MinMS <= 0 || transition.MaxFastMS <= 0 {
		return constants, fmt.Errorf("transition bounds %d..%d must be positive", transition.MinMS, transition.MaxFastMS)
	}
	if transition.MinMS > transition.MaxFastMS {
		return constants, fmt.Errorf("transition min %d exceeds max %d", transition.MinMS, transition.MaxFastMS)
	}
	if transition.MaxFractionPercent <= 0 || transition.MaxFractionPercent > 100 {
		return constants, fmt.Errorf("transition max fraction %d must be in (0,100]", transition.MaxFractionPercent)
	}
	if len(transition.PresetDefaultMS) == 0 {
		return constants, fmt.Errorf("preset_default_ms is empty")
	}
	for preset, duration := range transition.PresetDefaultMS {
		if strings.TrimSpace(preset) == "" {
			return constants, fmt.Errorf("preset_default_ms has an empty preset id")
		}
		if duration <= 0 {
			return constants, fmt.Errorf("preset %q duration %d must be positive", preset, duration)
		}
	}
	if constants.LightLeak.MaxDurationUS <= 0 {
		return constants, fmt.Errorf("light_leak.max_duration_us %d must be positive", constants.LightLeak.MaxDurationUS)
	}
	return constants, nil
}

// Header names the origin and its bytes, so a generated file is traceable to
// the contract revision that produced it.
func Header(raw []byte) string {
	// The digest comes from the kernel SSOT, like every other identity in the
	// repository: this header only names the contract revision.
	return fmt.Sprintf("%s (sha256 %s)", SourcePath, digest.SHA256Bytes(raw))
}

// PresetIDs returns the preset ids in a stable order, so the generated files
// do not change when the JSON's key order does.
func PresetIDs(constants Constants) []string {
	ids := make([]string, 0, len(constants.Transition.PresetDefaultMS))
	for preset := range constants.Transition.PresetDefaultMS {
		ids = append(ids, preset)
	}
	sort.Strings(ids)
	return ids
}

// ExportedName converts a wire preset id to the exported Go suffix:
// "light_leak_hard" becomes "LightLeakHard".
func ExportedName(preset string) string {
	var name strings.Builder
	upper := true
	for _, r := range preset {
		if r == '_' || r == '-' || r == ' ' {
			upper = true
			continue
		}
		if upper {
			name.WriteRune(unicode.ToUpper(r))
			upper = false
			continue
		}
		name.WriteRune(r)
	}
	return name.String()
}

// RenderGo renders the generated Go constants, formatted with gofmt so the
// staleness check compares formatted bytes.
func RenderGo(constants Constants, header string) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by cmd/gen_media_constants from %s; DO NOT EDIT.\n\n", header)
	out.WriteString("// Package mediaconstants carries the media constants Go and BrainRust must\n")
	out.WriteString("// agree on: the canonical frame grid, the transition bounds and per-preset\n")
	out.WriteString("// durations, and the light-leak cap. The numbers live in one JSON contract;\n")
	out.WriteString("// no consumer may restate them.\n")
	out.WriteString("package mediaconstants\n\nconst (\n")
	out.WriteString("\t// CanonicalFPSNum and CanonicalFPSDen are the delivery frame grid.\n\t// The audio master is rounded to this grid, so a producer that changes\n\t// one side alone breaks lip-sync.\n")
	fmt.Fprintf(&out, "\tCanonicalFPSNum = %d\n", constants.Canonical.FPSNum)
	fmt.Fprintf(&out, "\tCanonicalFPSDen = %d\n\n", constants.Canonical.FPSDen)
	out.WriteString("\t// Transition bounds for the fast editorial lane.\n")
	fmt.Fprintf(&out, "\tMinTransitionMS = %d\n", constants.Transition.MinMS)
	fmt.Fprintf(&out, "\tMaxFastTransitionMS = %d\n", constants.Transition.MaxFastMS)
	fmt.Fprintf(&out, "\tMaxTransitionFractionPercent = %d\n\n", constants.Transition.MaxFractionPercent)
	out.WriteString("\t// LightLeakMaxDurationUS caps one light-leak insert, in the planner\n\t// and in the renderer alike.\n")
	fmt.Fprintf(&out, "\tLightLeakMaxDurationUS = %d\n\n", constants.LightLeak.MaxDurationUS)
	out.WriteString("\t// Default durations of the certified transition presets.\n")
	for _, preset := range PresetIDs(constants) {
		fmt.Fprintf(&out, "\tDefaultDuration%sMS = %d\n", ExportedName(preset), constants.Transition.PresetDefaultMS[preset])
	}
	out.WriteString(")\n\n// PresetDefaultDurationMS is the generated preset table, keyed by the wire\n// preset id. The typed constants above stay the compile-checked form.\n")
	out.WriteString("var PresetDefaultDurationMS = map[string]int64{\n")
	for _, preset := range PresetIDs(constants) {
		fmt.Fprintf(&out, "\t%s: %d,\n", strconv.Quote(preset), constants.Transition.PresetDefaultMS[preset])
	}
	out.WriteString("}\n")
	formatted, err := format.Source(out.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated Go constants: %w", err)
	}
	return formatted, nil
}

// RenderRust renders the generated Rust constants.
func RenderRust(constants Constants, header string) []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by refactored/cmd/gen_media_constants from %s; DO NOT EDIT.\n\n", header)
	out.WriteString("//! The media constants this planner shares with the Go producer.\n//!\n//! The frame grid, the transition bounds and the light-leak cap are one\n//! contract: the planner caps a light-leak insert with the same number the\n//! renderer uses, so a join is covered identically on both sides.\n")
	// The full set is generated so both languages read one origin; a constant
	// without a consumer yet is intentional, not residue.
	out.WriteString("#![allow(dead_code)]\n\n")
	fmt.Fprintf(&out, "/// Delivery frame-rate numerator.\npub const CANONICAL_FPS_NUM: i64 = %d;\n", constants.Canonical.FPSNum)
	fmt.Fprintf(&out, "/// Delivery frame-rate denominator.\npub const CANONICAL_FPS_DEN: i64 = %d;\n\n", constants.Canonical.FPSDen)
	fmt.Fprintf(&out, "/// Shortest accepted fast transition.\npub const MIN_TRANSITION_MS: i64 = %d;\n", constants.Transition.MinMS)
	fmt.Fprintf(&out, "/// Longest accepted fast transition.\npub const MAX_FAST_TRANSITION_MS: i64 = %d;\n", constants.Transition.MaxFastMS)
	fmt.Fprintf(&out, "/// One transition may not exceed this share of either neighbour.\npub const MAX_TRANSITION_FRACTION_PERCENT: i64 = %d;\n\n", constants.Transition.MaxFractionPercent)
	fmt.Fprintf(&out, "/// Cap of one light-leak insert, in microseconds.\npub const LIGHT_LEAK_MAX_DURATION_US: i64 = %d;\n\n", constants.LightLeak.MaxDurationUS)
	out.WriteString("/// Default duration of each certified transition preset, keyed by the wire\n/// preset id.\npub const PRESET_DEFAULT_MS: &[(&str, i64)] = &[\n")
	for _, preset := range PresetIDs(constants) {
		fmt.Fprintf(&out, "    (%s, %d),\n", strconv.Quote(preset), constants.Transition.PresetDefaultMS[preset])
	}
	out.WriteString("];\n\n/// The default duration of one preset, if the preset is certified.\npub fn preset_default_ms(preset: &str) -> Option<i64> {\n    PRESET_DEFAULT_MS\n        .iter()\n        .find(|(id, _)| *id == preset)\n        .map(|(_, duration)| *duration)\n}\n")
	return out.Bytes()
}

// Output pairs a rendered file with the path it must live at.
type Output struct {
	Path string
	Data []byte
}

// Render loads the contract bytes and returns both outputs, resolved
// against root.
func Render(raw []byte, root string) ([]Output, error) {
	constants, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	header := Header(raw)
	goOutput, err := RenderGo(constants, header)
	if err != nil {
		return nil, err
	}
	return []Output{
		{Path: GoPath(root), Data: goOutput},
		{Path: RustPath(root), Data: RenderRust(constants, header)},
	}, nil
}

// GoPath resolves the generated Go file against the repository root.
func GoPath(root string) string { return filepath.Join(root, DefaultGoPath) }

// RustPath resolves the generated Rust file against the sibling checkout.
func RustPath(root string) string { return filepath.Join(root, DefaultRustPath) }

// Source resolves the contract file against the repository root.
func Source(root string) string { return filepath.Join(root, SourcePath) }
