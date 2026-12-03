// Package detail — map_presentation.go owns the unified map configuration
// contract's data shape and its fail-closed resolution rules. It is the leaf
// extraction of the map_presentation block that lived in the parent script
// package's generation_envelope.go (600-LOC strict cap; registered hotspot
// internal/kernel/script targets this detail leaf). The parent package keeps
// type aliases, so every existing scriptpkg.MapPresentationSpec reference is
// unchanged.
package detail

import (
	"fmt"
	"strings"
)

// MapPresentationSpec is the unified map configuration contract. Every field
// is optional: the system resolves defaults through the certified registry and
// the deterministic animation selector, so a caller no longer has to know how
// map_type, map_camera_animation, map_label_animation and map_animation
// combine.
type MapPresentationSpec struct {
	// Enabled turns map presentation on; nil means true (present = enabled).
	Enabled *bool `json:"enabled,omitempty"`
	// Mode is "auto" (system resolves a compatible certified composition) or
	// "manual" (the caller's explicit ids win verbatim). Empty means auto.
	Mode string `json:"mode,omitempty"`
	// GroupNearbyPlaces groups places spoken in quick succession into ONE map
	// group (x1–x5) instead of one overlay per place. Nil means true.
	GroupNearbyPlaces *bool `json:"group_nearby_places,omitempty"`
	// MaxPinsPerGroup caps one map group at this many pins (1..5). Zero uses
	// the certified default of 5; above 5 fails closed (the renderer budget).
	MaxPinsPerGroup int `json:"max_pins_per_group,omitempty"`
	// Preset is one of the twelve approved Italy map treatments
	// (see overlays.MapPresets). A preset is an alias for a composition +
	// basemap pair and is expanded before Normalize; it cannot be combined
	// with a conflicting Animation or Style. Empty means no preset.
	Preset string `json:"preset,omitempty"`
	// Style selects the cartographic look: classic (aliases chronon,
	// chronon_editorial, editorial) draws the editorial vector basemap;
	// modern_map_1 (aliases modern, topo, terrain, esri_topo) draws the real
	// Esri World Topo Map; satellite/esri_sat draws Esri World Imagery;
	// random draws over the servable styles. Empty means modern_map_1.
	Style string `json:"style,omitempty"`
	// Level selects the cartographic scale: continent, country, region or
	// municipality (alias comune). Empty keeps the camera's own envelope.
	Level string `json:"level,omitempty"`
	// Animation is the composition id, "random" (family-based seeded draw) or
	// empty (same as random).
	Animation string `json:"animation,omitempty"`
	// AnimationPool restricts automatic composition draws to registered ids.
	AnimationPool []string `json:"animation_pool,omitempty"`
	// StylePool restricts automatic basemap draws to registered ids.
	StylePool []string `json:"style_pool,omitempty"`
	// Optional data for compositions that need a country, historical label, or
	// a bundled RGBA mountain overlay. The renderer still validates each value.
	CountryFeature       string `json:"country_feature,omitempty"`
	TimelineLabel        string `json:"timeline_label,omitempty"`
	MountainOverlayAsset string `json:"mountain_overlay_asset,omitempty"`
	// Camera is the camera move id, "auto"/"random" (seeded draw) or empty.
	Camera string `json:"camera,omitempty"`
	// AllowRoute permits journey/route presentations when the text describes
	// movement. Nil means true.
	AllowRoute *bool `json:"allow_route,omitempty"`
	// SelectionMode is "auto" (pick compatible certified variants) or "exact"
	// (explicit ids only; an incompatible pairing fails closed). Empty = auto.
	SelectionMode string `json:"selection_mode,omitempty"`
	// Require is the mandatory capability list: every id named here must be
	// honoured by the composed map, otherwise the render fails closed naming
	// what is missing (see MapRequirementIDs).
	//
	// The difference matters. Without `require`, a capability the renderer has
	// not ported is a DECLARED degradation: the map still renders, the decision
	// report says what was simplified. With `require`, the same situation is a
	// contract violation and the map does not render at all. A caller that
	// cannot accept the degradation asks for the capability instead.
	Require []string `json:"require,omitempty"`
}

// MapRequirementIDs is the closed vocabulary of map_presentation.require.
//
// Each id names a capability the composed map can or cannot honour. The ids
// are the caller's vocabulary, not the renderer's: `pin_timing` is the per-pin
// spoken schedule, `area_glow` the pulsing radius ring, `pins` that every
// grounded place is actually drawn, `pin_presentation` the accent color and
// extra cards of each pin. Any other id fails closed at ingress, so a typo can
// never silently become "no requirement".
var MapRequirementIDs = []string{"pins", "pin_timing", "area_glow", "pin_presentation"}

// NormalizeMapRequirements canonicalizes a requirement list: trimmed,
// lowercased, de-duplicated in declaration order, and validated against the
// closed vocabulary. It is the ingress gate, so an unknown capability fails
// with the field named and the accepted ids listed.
func NormalizeMapRequirements(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" {
			return nil, fmt.Errorf("map_presentation.require contains an empty capability id")
		}
		if !isMapRequirementID(id) {
			return nil, fmt.Errorf("map_presentation.require %q is not a certified capability; choose one of %s", raw, strings.Join(MapRequirementIDs, ", "))
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func isMapRequirementID(id string) bool {
	for _, known := range MapRequirementIDs {
		if id == known {
			return true
		}
	}
	return false
}

// MapPresentation is the RESOLVED canonical map configuration. It is the only
// shape downstream owners consume.
type MapPresentation struct {
	Enabled              bool     `json:"enabled"`
	Mode                 string   `json:"mode"`
	GroupNearbyPlaces    bool     `json:"group_nearby_places"`
	MaxPinsPerGroup      int      `json:"max_pins_per_group"`
	Preset               string   `json:"preset,omitempty"`
	Style                string   `json:"style"`
	Level                string   `json:"level"`
	Animation            string   `json:"animation"`
	AnimationPool        []string `json:"animation_pool,omitempty"`
	StylePool            []string `json:"style_pool,omitempty"`
	CountryFeature       string   `json:"country_feature,omitempty"`
	TimelineLabel        string   `json:"timeline_label,omitempty"`
	MountainOverlayAsset string   `json:"mountain_overlay_asset,omitempty"`
	Camera               string   `json:"camera"`
	AllowRoute           bool     `json:"allow_route"`
	SelectionMode        string   `json:"selection_mode"`
	Require              []string `json:"require,omitempty"`
}

// DefaultMaxPinsPerGroup is the certified renderer budget for one map group.
const DefaultMaxPinsPerGroup = 5

// Normalize resolves the spec to its canonical form. It fails closed on
// unknown modes/selection modes, out-of-budget pin caps, and exact selection
// without explicit ids — never on absence (an absent spec means the legacy
// map_* fields stand).
func (s *MapPresentationSpec) Normalize() (MapPresentation, error) {
	resolved := defaultMapPresentation()
	if s == nil {
		resolved.Enabled = false
		return resolved, nil
	}
	require, err := NormalizeMapRequirements(s.Require)
	if err != nil {
		return MapPresentation{}, err
	}
	resolved.Require = require
	resolved.AnimationPool = append([]string(nil), s.AnimationPool...)
	resolved.StylePool = append([]string(nil), s.StylePool...)
	resolved.Preset = strings.TrimSpace(s.Preset)
	resolved.CountryFeature = strings.TrimSpace(s.CountryFeature)
	resolved.TimelineLabel = strings.TrimSpace(s.TimelineLabel)
	resolved.MountainOverlayAsset = strings.TrimSpace(s.MountainOverlayAsset)
	if strings.TrimSpace(s.Style) == "" && len(s.StylePool) > 0 {
		resolved.Style = "random"
	}
	if s.Enabled != nil {
		resolved.Enabled = *s.Enabled
	}
	if s.GroupNearbyPlaces != nil {
		resolved.GroupNearbyPlaces = *s.GroupNearbyPlaces
	}
	if s.AllowRoute != nil {
		resolved.AllowRoute = *s.AllowRoute
	}
	if err := applyMaxPinsPerGroup(&resolved, s.MaxPinsPerGroup); err != nil {
		return MapPresentation{}, err
	}
	if err := applyMapMode(&resolved, s.Mode); err != nil {
		return MapPresentation{}, err
	}
	if err := applySelectionMode(&resolved, s.SelectionMode); err != nil {
		return MapPresentation{}, err
	}
	if err := applyMapStyle(&resolved, s.Style); err != nil {
		return MapPresentation{}, err
	}
	if err := applyMapLevel(&resolved, s.Level); err != nil {
		return MapPresentation{}, err
	}
	if animation := strings.TrimSpace(s.Animation); animation != "" {
		resolved.Animation = animation
	}
	if strings.HasPrefix(strings.ToLower(resolved.Animation), "editorial_") && strings.TrimSpace(s.Style) == "" {
		resolved.Style = "chronon_editorial"
	}
	if camera := strings.TrimSpace(s.Camera); camera != "" {
		resolved.Camera = normalizeMapCamera(camera)
	}
	if err := validateExactMapSelection(resolved); err != nil {
		return MapPresentation{}, err
	}
	return resolved, nil
}

// defaultMapPresentation is the resolved default a nil or partial spec starts
// from. It is the single owner of the defaults the validation passes below
// then refine.
func defaultMapPresentation() MapPresentation {
	return MapPresentation{
		Enabled:           true,
		Mode:              "auto",
		GroupNearbyPlaces: true,
		MaxPinsPerGroup:   DefaultMaxPinsPerGroup,
		Style:             "esri_topo",
		Animation:         "random",
		Camera:            "auto",
		AllowRoute:        true,
		SelectionMode:     "auto",
	}
}

func applyMaxPinsPerGroup(resolved *MapPresentation, maxPins int) error {
	if maxPins == 0 {
		return nil
	}
	if maxPins < 1 || maxPins > DefaultMaxPinsPerGroup {
		return fmt.Errorf("map_presentation.max_pins_per_group %d outside [1,%d]", maxPins, DefaultMaxPinsPerGroup)
	}
	resolved.MaxPinsPerGroup = maxPins
	return nil
}

func applyMapMode(resolved *MapPresentation, raw string) error {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return nil
	}
	if mode != "auto" && mode != "manual" {
		return fmt.Errorf("map_presentation.mode %q is unsupported; choose auto or manual", raw)
	}
	resolved.Mode = mode
	return nil
}

func applySelectionMode(resolved *MapPresentation, raw string) error {
	selection := strings.ToLower(strings.TrimSpace(raw))
	if selection == "" {
		return nil
	}
	if selection != "auto" && selection != "exact" {
		return fmt.Errorf("map_presentation.selection_mode %q is unsupported; choose auto or exact", raw)
	}
	resolved.SelectionMode = selection
	return nil
}

func applyMapStyle(resolved *MapPresentation, raw string) error {
	style := strings.TrimSpace(raw)
	if style == "" {
		return nil
	}
	name, err := normalizeMapStyleName(style)
	if err != nil {
		return err
	}
	resolved.Style = name
	return nil
}

// normalizeMapStyleName maps a style alias onto the natively renderable
// styles and refuses one the renderer cannot produce.
func normalizeMapStyleName(style string) (string, error) {
	switch strings.ToLower(style) {
	case "classic", "chronon_editorial", "chronon", "editorial":
		return "chronon_editorial", nil
	case "modern_map_1", "modernmap1", "modern", "topo", "terrain", "esri_topo":
		return "esri_topo", nil
	case "satellite", "esri_sat":
		return "esri_sat", nil
	case "random":
		return "random", nil
	case "roadmap", "esri_light":
		return "", fmt.Errorf("map_presentation.style %q is not available natively; choose classic (editorial vector) or modern_map_1 (Esri World Topo)", style)
	default:
		return "", fmt.Errorf("map_presentation.style %q is unsupported; choose classic or modern_map_1", style)
	}
}

func applyMapLevel(resolved *MapPresentation, raw string) error {
	switch level := strings.ToLower(strings.TrimSpace(raw)); level {
	case "":
		return nil
	case "continent", "country", "region", "municipality":
		resolved.Level = level
	case "comune":
		resolved.Level = "municipality"
	case "auto":
		resolved.Level = ""
	default:
		return fmt.Errorf("map_presentation.level %q is unsupported; choose continent, country, region or municipality", raw)
	}
	return nil
}

func normalizeMapCamera(camera string) string {
	switch strings.ToLower(camera) {
	case "auto":
		return "auto"
	case "random":
		return "random"
	default:
		return camera
	}
}

// validateExactMapSelection enforces the exact-selection promise: the render
// must receive exactly what was named, so a random or absent animation (and a
// random style) is refused instead of silently substituted. A manual mode
// carries the same promise for the animation id.
func validateExactMapSelection(resolved MapPresentation) error {
	if resolved.SelectionMode == "exact" {
		if strings.EqualFold(resolved.Animation, "random") || strings.TrimSpace(resolved.Animation) == "" {
			return fmt.Errorf("map_presentation.selection_mode=exact requires an explicit animation id")
		}
		if resolved.Style == "random" {
			return fmt.Errorf("map_presentation.selection_mode=exact forbids style=random")
		}
	}
	if resolved.Mode == "manual" && (strings.EqualFold(resolved.Animation, "random") || strings.TrimSpace(resolved.Animation) == "") {
		return fmt.Errorf("map_presentation.mode=manual requires an explicit animation id")
	}
	return nil
}
