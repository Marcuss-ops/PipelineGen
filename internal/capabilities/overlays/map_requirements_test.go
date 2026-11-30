package overlays

import (
	"strings"
	"testing"
)

// TestMapRequirementSatisfiedIsTheCapabilityTruth pins the closed vocabulary's
// meaning: each requirement is answered from the composed map, never from the
// caller's intent. A composition that cannot draw the thing must never report
// the capability as satisfied.
func TestMapRequirementSatisfiedIsTheCapabilityTruth(t *testing.T) {
	cases := []struct {
		name    string
		require string
		state   MapRequirementState
		want    bool
	}{
		{"pins on a composition that draws every pin", "pins",
			MapRequirementState{Composition: "city_network_expansion", PinCount: 2}, true},
		{"pins on a bounded-budget composition", "pins",
			MapRequirementState{Composition: "area_glow_pulse", PinCount: 2}, false},
		{"pins on a single-place composition with one pin", "pins",
			MapRequirementState{Composition: "area_glow_pulse", PinCount: 1}, true},
		{"pins with nothing to draw", "pins",
			MapRequirementState{Composition: "city_network_expansion", PinCount: 0}, false},
		{"pin_timing honoured", "pin_timing",
			MapRequirementState{Composition: "city_network_expansion", PinCount: 2, PinTimingHonored: true}, true},
		{"pin_timing declined by the host", "pin_timing",
			MapRequirementState{Composition: "city_network_expansion", PinCount: 2}, false},
		{"area_glow drawn by the glow composition", "area_glow",
			MapRequirementState{Composition: "area_glow_pulse", AreaGlowRadiusKM: 12}, true},
		{"area_glow declined by the base flyover", "area_glow",
			MapRequirementState{Composition: "", AreaGlowRadiusKM: 12}, false},
		{"area_glow without a radius", "area_glow",
			MapRequirementState{Composition: "area_glow_pulse"}, false},
		{"pin_presentation on the accent-honouring flyover", "pin_presentation",
			MapRequirementState{Composition: "", PinCount: 1}, true},
		{"pin_presentation on the city network", "pin_presentation",
			MapRequirementState{Composition: "city_network_expansion", PinCount: 2}, true},
		{"pin_presentation on a fixed-palette composition", "pin_presentation",
			MapRequirementState{Composition: "territory_glow_reveal", PinCount: 1}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MapRequirementSatisfied(tc.require, tc.state); got != tc.want {
				t.Fatalf("MapRequirementSatisfied(%q) = %v, want %v", tc.require, got, tc.want)
			}
		})
	}
}

// TestValidateMapRequirementsFailsClosedWithTheReason checks that an unmet
// requirement is a contract violation naming the capability AND what to change;
// a satisfied or empty list stays on the ordinary render path.
func TestValidateMapRequirementsFailsClosedWithTheReason(t *testing.T) {
	state := MapRequirementState{Composition: "", PinCount: 1, AreaGlowRadiusKM: 8}
	if err := ValidateMapRequirements(nil, state); err != nil {
		t.Fatalf("an empty requirement list must not fail: %v", err)
	}
	fixedPalette := MapRequirementState{Composition: "territory_glow_reveal", PinCount: 1}
	err := ValidateMapRequirements([]string{"pin_presentation"}, fixedPalette)
	if err == nil {
		t.Fatal("a required accent the composition ignores must fail the map")
	}
	if !strings.Contains(err.Error(), "pin_presentation") || !strings.Contains(err.Error(), "palette") {
		t.Fatalf("the error must name the capability and the reason, got %v", err)
	}
	// The base flyover reads the accent, so the same requirement is honoured
	// there: the port closed the degradation on the certified default path.
	if err := ValidateMapRequirements([]string{"pin_presentation"}, state); err != nil {
		t.Fatalf("the flyover draws the declared accent, so it must satisfy it: %v", err)
	}
	err = ValidateMapRequirements([]string{"area_glow"}, state)
	if err == nil || !strings.Contains(err.Error(), "area glow") {
		t.Fatalf("the error must name the glow ring, got %v", err)
	}
}

// TestMapCompositionDrawsAreaGlowOwnsTheAnswer keeps the report and the
// requirement check on the same predicate: a composition cannot be "glow" for
// one caller and "not glow" for the other.
func TestMapCompositionDrawsAreaGlowOwnsTheAnswer(t *testing.T) {
	if !MapCompositionDrawsAreaGlow("area_glow_pulse") {
		t.Fatal("area_glow_pulse must draw the ring")
	}
	for _, id := range []string{"", "city_network_expansion", "area_glow"} {
		if MapCompositionDrawsAreaGlow(id) {
			t.Fatalf("composition %q must not be reported as drawing the ring", id)
		}
	}
}
