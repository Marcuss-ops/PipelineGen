// Package overlays — map_requirements.go owns the `map_presentation.require`
// contract: the closed capability vocabulary a caller can DEMAND from a map.
//
// The distinction this file exists for: every capability the native renderer
// has not ported is a DECLARED degradation — the map renders, the decision
// report names what was simplified (see the exclusions in render_queue_map.go).
// That is right for "best effort". It is wrong for a caller who needs the
// capability: a title card that must carry the radius ring cannot ship without
// it. `require` turns the same degradation into a contract violation, checked
// at the composition boundary, before a single frame is rendered.
//
// Fail-closed rules:
//   - an unknown requirement id never reaches here: the ingress validator in
//     kernel/script/detail rejects it with the accepted ids listed;
//   - a requirement the composed map cannot honour returns an error naming the
//     capability AND the reason, so the operator learns what to change.
package overlays

import (
	"fmt"
	"strings"
)

// MapRequirementState is the observed capability state of ONE composed map,
// after the composition has been selected. The requirement check runs on this
// state, never on the caller's intent: the planner's choice is what renders.
type MapRequirementState struct {
	// Composition is the resolved native composition id.
	Composition string
	// PinCount is the number of grounded places the map carries.
	PinCount int
	// AreaGlowRadiusKM is the requested glow radius (0 = none requested).
	AreaGlowRadiusKM float64
	// PinTimingHonored reports whether this host + composition actually applies
	// the per-pin spoken schedule.
	PinTimingHonored bool
}

// MapCompositionDrawsAreaGlow reports whether the composition draws the pulsing
// radius ring. It is the single owner of that answer: the decision report and
// the requirement check read it, so a caller requiring the glow can never be
// told it was honoured by a composition that silently skipped the ring.
func MapCompositionDrawsAreaGlow(id string) bool {
	return strings.EqualFold(strings.TrimSpace(id), "area_glow_pulse")
}

// MapCompositionHonoursPinAccent reports whether the composition paints a pin
// with the accent the planner declared for it.
//
// Two branches read the accent: the certified base flyover ("") draws each
// label in the pin's own color, and city_network_expansion colors its node.
// Every other composition owns a fixed palette (territory fills, atlas
// typography, editorial packs) and would ignore the declared color, so a
// caller that requires the accent must not be routed to them.
func MapCompositionHonoursPinAccent(id string) bool {
	switch strings.TrimSpace(id) {
	case "", "city_network_expansion":
		return true
	default:
		return false
	}
}

// MapRequirementSatisfied reports whether one required capability holds.
func MapRequirementSatisfied(requirement string, state MapRequirementState) bool {
	switch strings.ToLower(strings.TrimSpace(requirement)) {
	case "pins":
		if state.PinCount == 0 {
			return false
		}
		if MapCompositionDrawsAllPins(state.Composition) {
			return true
		}
		// Every other certified branch draws exactly one place (pins.front()).
		// With a single grounded pin that IS every pin; with two or more the
		// requirement is not honoured and the caller must not be told it is.
		return state.PinCount == 1
	case "pin_timing":
		return state.PinTimingHonored
	case "area_glow":
		return state.AreaGlowRadiusKM > 0 && MapCompositionDrawsAreaGlow(state.Composition)
	case "pin_presentation":
		// The declared accent is drawn by the compositions that read it. A
		// composition with a fixed palette would silently drop it, so requiring
		// the accent there fails closed instead of rendering a look nobody asked
		// for.
		return MapCompositionHonoursPinAccent(state.Composition)
	default:
		return false
	}
}

// MapRequirementReason explains, for the operator, why one requirement failed.
func MapRequirementReason(requirement string, state MapRequirementState) string {
	composition := state.Composition
	if composition == "" {
		composition = "base flyover"
	}
	switch strings.ToLower(strings.TrimSpace(requirement)) {
	case "pins":
		if state.PinCount == 0 {
			return "the map has no grounded place to draw"
		}
		return fmt.Sprintf("composition %q does not draw all %d grounded pins (the planner filled its pin budget instead)", composition, state.PinCount)
	case "pin_timing":
		return fmt.Sprintf("composition %q does not apply the per-pin spoken schedule on this host", composition)
	case "area_glow":
		if state.AreaGlowRadiusKM <= 0 {
			return "no area glow radius was requested for this map"
		}
		return fmt.Sprintf("composition %q does not draw the %.1f km area glow ring (area_glow_pulse is the ported glow composition)", composition, state.AreaGlowRadiusKM)
	case "pin_presentation":
		return fmt.Sprintf("composition %q renders its own fixed pin palette and ignores the declared accent", composition)
	default:
		return "unknown capability"
	}
}

// ValidateMapRequirements fails closed. It returns the FIRST unmet requirement
// with its reason; a satisfied (or empty) list returns nil, which is the same
// path an absent `require` takes.
func ValidateMapRequirements(required []string, state MapRequirementState) error {
	for _, requirement := range required {
		id := strings.ToLower(strings.TrimSpace(requirement))
		if id == "" {
			continue
		}
		if MapRequirementSatisfied(id, state) {
			continue
		}
		return fmt.Errorf("map_presentation.require %q is not honoured: %s", id, MapRequirementReason(id, state))
	}
	return nil
}
