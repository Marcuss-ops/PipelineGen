package script

// subtitle_presets.go is the SINGLE owner of the canonical subtitle presets.
//
// Before this file there were two independent registries:
//
//   - canonicalSubtitlePresets (this package) fed VideoRenderSpec.Normalize,
//     i.e. the size/position of the text layer the render plan burns;
//   - defaultFontPresets (capabilities/assets/texttracks) fed the ASS
//     sidecar compiler, with DIFFERENT sizes for the same style id
//     (Impact 58 vs 62, Montserrat 54 vs 58, …) and a silent Montserrat
//     fallback for every unknown id.
//
// Two maps that must agree but are edited in different packages WILL drift.
// This file owns one entry per visual preset and exposes:
//
//   - SubtitlePresetStyle:  the generation-time text-layer projection;
//   - ASSFontPreset:        the burned-subtitle projection.
//
// The two projections legitimately differ in SIZE (a text layer is measured
// by the plan builder, a burned glyph by the ASS renderer), but they can no
// longer differ in font, weight or intent, and there is exactly one place to
// add or change a preset.
//
// Strictness contract:
//   - LookupSubtitlePreset is exact (id or explicit alias), no substring
//     matching: `not-subs-young` can never resolve to the Young family;
//   - ValidateSubtitlePresetID rejects an unknown id for the clip.render API;
//   - the long-form ASS lane keeps a DOCUMENTED default (Montserrat) for
//     historical free-form ids, but the fallback is a named constant and is
//     never chosen by an unknown clip.render `style_id` (the request boundary
//     rejects those first).

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Canonical subtitle stroke/shadow defaults (1080p output). They are the ONE
// owner of these numbers for the Producer: presets, clip.render Normalize and
// the ASS sidecar all project them, and RenderingGen receives them resolved.
const (
	SubtitleDefaultStrokeColor   = "#000000"
	SubtitleDefaultStrokeWidth   = 3.0
	SubtitleDefaultShadowColor   = "#000000"
	SubtitleDefaultShadowOpacity = 0.60
	SubtitleDefaultShadowBlurPX  = 6.0
	SubtitleDefaultShadowOffsetX = 2.0
	SubtitleDefaultShadowOffsetY = 3.0
)

// DefaultSubtitleStroke returns a fresh copy of the canonical stroke.
func DefaultSubtitleStroke() *VideoStrokeSpec {
	return &VideoStrokeSpec{Color: SubtitleDefaultStrokeColor, Width: SubtitleDefaultStrokeWidth}
}

// DefaultSubtitleShadow returns a fresh copy of the canonical drop shadow.
func DefaultSubtitleShadow() *VideoShadowSpec {
	return &VideoShadowSpec{
		Color: SubtitleDefaultShadowColor, Opacity: SubtitleDefaultShadowOpacity,
		BlurPX: SubtitleDefaultShadowBlurPX, OffsetX: SubtitleDefaultShadowOffsetX, OffsetY: SubtitleDefaultShadowOffsetY,
	}
}

// SubtitlePreset is one named typography. Fields are the union of what the
// generation plan and the ASS compiler need; a projection reads only its own
// fields, so adding a preset never requires touching either renderer.
type SubtitlePreset struct {
	// ID is the canonical lower-case identifier.
	ID string
	// Aliases are additional accepted spellings. They are matched exactly
	// (after trimming + lower-casing), never by substring.
	Aliases []string
	// Font is the family name carried by the plan and the ASS header.
	Font string
	// SizePX is the generation-time text-layer size (the value
	// VideoRenderSpec.Normalize writes into Style.FontSizePX).
	SizePX float64
	// ASSSizePX is the burned-glyph size in the ASS [V4+ Styles] block. Zero
	// means "same as SizePX".
	ASSSizePX float64
	// Bold is the ASS bold flag (0/1); the plan has no separate weight field.
	Bold int
	// Outline is the ASS outline width in pixels.
	Outline float64
	// ASSShadow is the ASS shadow offset in pixels.
	ASSShadow int
	// MarginV is the ASS bottom margin in pixels.
	MarginV int
	// Color is the default glyph fill. Empty means white.
	Color string
	// Position is the plan position ("bottom_center", "middle_center", …).
	Position string
	// Stroke is the default outline. Nil keeps the historical derived keyline
	// in the plan mapper and the preset Outline in ASS.
	Stroke *VideoStrokeSpec
	// Shadow is the default drop shadow for the plan.
	Shadow *VideoShadowSpec
	// Background is the optional rounded plate behind the text. ASS cannot
	// express it natively, so it is a burn-only surface and the sidecar
	// documents the projection (see docs/operations/subtitles.md).
	Background *VideoTextBackgroundSpec
}

// subtitlePresetRegistry lists every canonical preset exactly once. Order is
// irrelevant: the derived maps are keyed by ID/alias, not by position.
var subtitlePresetRegistry = []SubtitlePreset{
	{
		ID: "montserrat", Font: "Montserrat", SizePX: 54, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "poppins", Font: "Poppins", SizePX: 54, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "oswald", Font: "Oswald", SizePX: 54, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "impact", Font: "Impact", SizePX: 58, ASSSizePX: 62,
		Bold: 0, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "anton", Font: "Anton", SizePX: 56, ASSSizePX: 60,
		Bold: 0, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "bebas", Aliases: []string{"bebas_neue", "bebas neue"}, Font: "Bebas Neue",
		SizePX: 60, ASSSizePX: 64,
		Bold: 0, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "roboto", Aliases: []string{"roboto_bold"}, Font: "Roboto",
		SizePX: 52, ASSSizePX: 56,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	// "Young" family — short-form typography aimed at the younger-audience
	// clip line. Rounder typefaces, heavier keyline, rounder drop, and a
	// lower margin so two lines stay inside the 1080p safe area.
	{
		ID: "subs-young", Font: "Poppins", SizePX: 54, ASSSizePX: 54,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 96,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "subs-young-pop", Font: "Poppins", SizePX: 58, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 108,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "subs-young-clean", Font: "Montserrat", SizePX: 52, ASSSizePX: 52,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 96,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		// Centring is a plan/ASS alignment axis, not a different size.
		ID: "subs-young-center", Font: "Poppins", SizePX: 54, ASSSizePX: 54,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 96,
		Color: "#FFFFFF", Position: "middle_center",
	},
	// Historical ids that must keep resolving. Their typography is the
	// canonical preset they alias; the ids exist so a caller's older payload
	// does not silently change look.
	{
		ID: "shorts-v1", Aliases: []string{"vidrush-default"}, Font: "Montserrat",
		// 58 preserves the historical burned-caption size; the text-layer
		// projection deliberately matches it so burn and sidecar agree.
		SizePX: 58, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "shorts-v2", Font: "Poppins", SizePX: 54, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
	{
		ID: "matt-damon-benchmark-v1-poppins", Font: "Poppins",
		SizePX: 54, ASSSizePX: 58,
		Bold: 1, Outline: 3.0, ASSShadow: 3, MarginV: 36,
		Color: "#FFFFFF", Position: "bottom_center",
	},
}

// subtitlePresetsByLookup is the derived exact-match index: canonical id and
// every alias map to the same preset. Built once at init; adding an alias to
// the registry above is the only edit needed.
var subtitlePresetsByLookup = buildSubtitlePresetIndex()

func buildSubtitlePresetIndex() map[string]SubtitlePreset {
	index := make(map[string]SubtitlePreset, len(subtitlePresetRegistry)*2)
	for _, preset := range subtitlePresetRegistry {
		preset.ID = normalizeSubtitlePresetID(preset.ID)
		index[preset.ID] = preset
		for _, alias := range preset.Aliases {
			index[normalizeSubtitlePresetID(alias)] = preset
		}
	}
	return index
}

func normalizeSubtitlePresetID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

// LookupSubtitlePreset resolves an id or alias EXACTLY. Unknown ids report
// ok=false; they are never approximated by a substring or a family guess.
func LookupSubtitlePreset(id string) (SubtitlePreset, bool) {
	preset, ok := subtitlePresetsByLookup[normalizeSubtitlePresetID(id)]
	return preset, ok
}

// ValidateSubtitlePresetID is the clip.render gate: an explicitly requested
// style id must name a shipped preset. A caller that wants a free-form look
// declares an inline style instead (or a style catalog id, resolved earlier).
func ValidateSubtitlePresetID(id string) error {
	if normalizeSubtitlePresetID(id) == "" {
		return nil
	}
	if _, ok := LookupSubtitlePreset(id); ok {
		return nil
	}
	return fmt.Errorf("unknown subtitle preset %q (known: %s)", strings.TrimSpace(id), strings.Join(KnownSubtitlePresetIDs(), ", "))
}

// KnownSubtitlePresetIDs returns the canonical ids sorted, for errors and
// the read-only catalog endpoint.
func KnownSubtitlePresetIDs() []string {
	ids := make([]string, 0, len(subtitlePresetRegistry))
	for _, preset := range subtitlePresetRegistry {
		ids = append(ids, preset.ID)
	}
	sort.Strings(ids)
	return ids
}

// SubtitlePresetStyle resolves a preset id/alias to its generation-time text
// layer style. Unknown ids report ok=false (the caller decides whether that is
// a documented default or an error).
func SubtitlePresetStyle(id string) (VideoVisualStyleSpec, bool) {
	preset, ok := LookupSubtitlePreset(id)
	if !ok {
		return VideoVisualStyleSpec{}, false
	}
	return presetStyle(preset), true
}

// presetStyle projects a registry entry onto the generation-time text-layer
// style. Stroke/Shadow/Background pointers are copied so a caller cannot
// mutate the registry.
func presetStyle(preset SubtitlePreset) VideoVisualStyleSpec {
	style := VideoVisualStyleSpec{
		Font:       preset.Font,
		FontSizePX: preset.SizePX,
		Color:      preset.Color,
		Position:   preset.Position,
	}
	if preset.Stroke != nil {
		stroke := *preset.Stroke
		style.Stroke = &stroke
	} else if preset.Outline > 0 {
		// The burned ASS row always carries the preset outline. Without this
		// stroke, the plan's text layer would render WITHOUT any keyline while
		// the sidecar describes one — the exact burn/sidecar divergence this
		// registry exists to remove.
		style.Stroke = &VideoStrokeSpec{Color: "#000000", Width: preset.Outline}
	}
	if preset.Shadow != nil {
		shadow := *preset.Shadow
		style.Shadow = &shadow
	} else {
		// Every subtitle preset carries the canonical drop shadow (black,
		// 60% opacity, 6px blur, 2/3 offset) so the style sent to RenderingGen
		// is complete and the worker never re-defaults it.
		style.Shadow = DefaultSubtitleShadow()
	}
	if preset.Background != nil {
		background := *preset.Background
		style.Background = &background
	}
	return style
}

// ASSFontPreset is the burned-subtitle projection consumed by
// capabilities/assets/texttracks. It deliberately contains only what an ASS
// [V4+ Styles] line can carry.
type ASSFontPreset struct {
	FontName string
	FontSize int
	Bold     int
	Outline  float64
	Shadow   int
	MarginV  int
	Color    string
}

// ASSFontPresetFor resolves the burned typography for a style id. Known
// preset/alias → exact projection. Unknown id → the DOCUMENTED long-form
// default (Montserrat), never a family guess. ClipRender rejects unknown ids
// before this function can be reached from the API.
func ASSFontPresetFor(id string) ASSFontPreset {
	preset, ok := LookupSubtitlePreset(id)
	if !ok {
		preset, ok = lookupSubtitlePresetByFamilySuffix(id)
	}
	if !ok {
		preset, _ = LookupSubtitlePreset(DefaultASSSubtitlePresetID)
	}
	size := preset.ASSSizePX
	if size <= 0 {
		size = preset.SizePX
	}
	color := preset.Color
	if color == "" {
		color = "#FFFFFF"
	}
	return ASSFontPreset{
		FontName: preset.Font,
		FontSize: int(math.Round(size)),
		Bold:     preset.Bold,
		Outline:  preset.Outline,
		Shadow:   preset.ASSShadow,
		MarginV:  preset.MarginV,
		Color:    color,
	}
}

// assFamilySuffixes is the CLOSED list of family suffixes the long-form lane
// appends to its style hash (SubtitleStyleHash produces
// "vidrush-default-<font>"). Matching the suffix against this list keeps
// historical ids like "vidrush-default-oswald" working without restoring the
// old substring matching that let `not-subs-young` resolve to the Young
// family.
var assFamilySuffixes = []string{
	"montserrat", "poppins", "oswald", "impact", "anton", "bebas", "roboto", "inter",
}

func lookupSubtitlePresetByFamilySuffix(id string) (SubtitlePreset, bool) {
	normalized := normalizeSubtitlePresetID(id)
	for _, family := range assFamilySuffixes {
		if strings.HasSuffix(normalized, "-"+family) {
			return LookupSubtitlePreset(family)
		}
	}
	return SubtitlePreset{}, false
}

// DefaultASSSubtitlePresetID is the documented long-form ASS fallback. It is
// a named constant so the fallback is visible and testable instead of being
// an implicit last branch.
const DefaultASSSubtitlePresetID = "montserrat"
