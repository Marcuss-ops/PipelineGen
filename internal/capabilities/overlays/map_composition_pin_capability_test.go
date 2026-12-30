package overlays

import "testing"

// TestMapCompositionPinBudgetMatchesRendererCapability is the structural guard
// for the "pin mancanti" defect class: the registry's max_pin_count is a
// capability claim about the native renderer, and the renderer draws every pin
// only in the branches listed by MapCompositionMultiPinIDs. A composition that
// claims 5 pins but calls geo_to_screen(pins.front()) silently drops every
// place after the first, so a completed job still ships a map with one pin.
func TestMapCompositionPinBudgetMatchesRendererCapability(t *testing.T) {
	checked := 0
	for _, entry := range canonicalAnimationRegistry.Entries() {
		if entry.Status != "active" || !entry.RendererSupported {
			continue
		}
		if !containsString(entry.Families, "map.composition") {
			continue
		}
		checked++
		drawsAllPins := MapCompositionDrawsAllPins(entry.ID)
		if drawsAllPins && entry.MaxPinCount < maxMapPinsPerGroup {
			t.Errorf("composition %q draws every pin but declares max_pin_count=%d; a multi-place map can never select it",
				entry.ID, entry.MaxPinCount)
		}
		if !drawsAllPins && entry.MaxPinCount != 1 {
			t.Errorf("composition %q renders the first place only but declares max_pin_count=%d; a multi-place map would drop every other place",
				entry.ID, entry.MaxPinCount)
		}
	}
	if checked == 0 {
		t.Fatal("no active renderer-backed map.composition entries found; the registry projection is broken")
	}
}

// TestSelectMapCompositionNeverDropsAPin pins the selection half: for every
// grounded pin count a map may hold, the planner's draw either stays on the
// certified base flyover (empty id, which labels every pin) or picks a
// composition that draws all of them.
func TestSelectMapCompositionNeverDropsAPin(t *testing.T) {
	for i := 0; i < 128; i++ {
		seed := string(rune('a'+i%26)) + "-job-" + string(rune('0'+i%10))
		for pins := 2; pins <= maxMapPinsPerGroup; pins++ {
			got := SelectMapComposition(seed, "scene-1", "item-1", pins)
			if got != "" && !MapCompositionDrawsAllPins(got) {
				t.Fatalf("selection %q for %d pins renders the first place only (seed %q)", got, pins, seed)
			}
		}
	}
}

// TestAdmitMapCompositionRejectsSinglePlaceForMultiPin pins the explicit
// request half: asking for a single-place composition on a multi-place map now
// fails closed at admission instead of rendering one pin and reporting success.
func TestAdmitMapCompositionRejectsSinglePlaceForMultiPin(t *testing.T) {
	input := MapCompositionInput{PinCount: 2, AreaGlowRadiusKM: 5, Strategy: "multi_pin"}
	err := AdmitMapComposition("area_glow_pulse", input, MapCompositionCertified())
	if err == nil {
		t.Fatal("area_glow_pulse must not be admitted for a two-place map: the renderer draws one place")
	}
	single := MapCompositionInput{PinCount: 1, AreaGlowRadiusKM: 5}
	if err := AdmitMapComposition("area_glow_pulse", single, MapCompositionCertified()); err != nil {
		t.Fatalf("one place with a positive radius must still admit the glow composition, got %v", err)
	}
}

// TestExplicitMapRequestIsMandatory certifies the mandatory-capability channel
// that already exists: naming a CONCRETE composition is an explicit request, so
// the capability it implies is mandatory and an unsatisfiable one must fail
// closed at admission. There is no "declare the degradation instead" path for
// an explicit request — that is the conformance rule the map wave requires.
func TestExplicitMapRequestIsMandatory(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		input      MapCompositionInput
		wantReason string
	}{
		{
			name:       "glow ring without a radius",
			id:         "area_glow_pulse",
			input:      MapCompositionInput{PinCount: 1},
			wantReason: "area_glow_radius_km",
		},
		{
			name:       "single-place composition on a multi-place map",
			id:         "area_glow_pulse",
			input:      MapCompositionInput{PinCount: 3, AreaGlowRadiusKM: 10},
			wantReason: "cannot carry 3 pins",
		},
		{
			name:       "route composition with one place",
			id:         "route_line",
			input:      MapCompositionInput{PinCount: 1},
			wantReason: "cannot carry 1 pins",
		},
		{
			name:       "atlas without a grounded country",
			id:         "continental_atlas",
			input:      MapCompositionInput{PinCount: 1},
			wantReason: "country_feature",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := AdmitMapComposition(tc.id, tc.input, MapCompositionCertified())
			if err == nil {
				t.Fatalf("explicit request %q must fail closed when the capability is unsatisfiable", tc.id)
			}
			if !contains(err.Error(), tc.wantReason) {
				t.Fatalf("failure must name the missing capability %q, got %q", tc.wantReason, err.Error())
			}
		})
	}
}

func TestCountryCompositionRejectsCityPinEvenWithCountryFeature(t *testing.T) {
	for _, id := range []string{"continental_atlas", "historic_location_timeline"} {
		err := AdmitMapComposition(id, MapCompositionInput{
			PinCount: 1, CountryFeature: "Italy", TerritoryScope: "city",
		}, MapCompositionCertified())
		if err == nil || !contains(err.Error(), "country-level grounded pin") {
			t.Fatalf("%s admitted a city pin as a country map: err=%v", id, err)
		}
	}
	if err := AdmitMapComposition("continental_atlas", MapCompositionInput{
		PinCount: 1, CountryFeature: "Italy", TerritoryScope: "country",
	}, MapCompositionCertified()); err != nil {
		t.Fatalf("grounded country pin should still admit the country composition: %v", err)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
