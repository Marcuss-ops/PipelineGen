package renderqueue

import (
	"testing"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
)

// TestMapPinTimingWireOnlyForCompositionsThatApplyIt pins the producer half of
// the per-pin timing contract: the schedule rides the native wire only for a
// composition whose renderer branch draws every pin and applies it. Every other
// composition receives an empty array, because the native renderer refuses a
// schedule it cannot honour instead of silently ignoring it.
func TestMapPinTimingWireOnlyForCompositionsThatApplyIt(t *testing.T) {
	// The wire field rides a renderer that ports the schedule; the deploy turns
	// the producer half on with the same flag.
	t.Setenv(PinTimingEnableEnv, "1")
	schedule := []map[string]any{
		{"id": "city:roma", "start_s": 0.0, "duration_s": 2.5},
		{"id": "city:napoli", "start_s": 3.0, "duration_s": 2.5},
	}
	cases := []struct {
		composition string
		wantSent    bool
	}{
		{"", true},                       // certified base flyover labels every pin
		{"city_network_expansion", true}, // one node per pin, scheduled reveal
		{"route_line", false},            // drives its own waypoint timing
		{"multi_leg_flight", false},      // drives its own waypoint timing
		{"continental_atlas", false},     // label-only atlas, no schedule
		{"area_glow_pulse", false},       // single-place composition
		{"territory_glow_reveal", false}, // single-place composition
	}
	for _, tc := range cases {
		presentation := mapRenderPresentation{Composition: tc.composition, PinTiming: schedule}
		got := mapPinTimingWire(presentation)
		if tc.wantSent && len(got) != len(schedule) {
			t.Fatalf("composition %q must send the %d-entry schedule, got %v", tc.composition, len(schedule), got)
		}
		if !tc.wantSent {
			if len(got) != 0 {
				t.Fatalf("composition %q ignores the schedule and must send an empty array, got %v", tc.composition, got)
			}
			// The decision report relies on the same declaration: a composition
			// that does not apply the schedule must not claim it does.
			if capoverlay.MapCompositionAppliesPinTiming(tc.composition) {
				t.Fatalf("composition %q must not be reported as applying the schedule", tc.composition)
			}
		}
	}
}

// TestMapPinTimingWireNilSchedule guards the no-timing path: a plan without
// per-pin timing keeps sending the empty array it always sent.
func TestMapPinTimingWireNilSchedule(t *testing.T) {
	t.Setenv(PinTimingEnableEnv, "1")
	for _, composition := range []string{"", "city_network_expansion"} {
		if got := mapPinTimingWire(mapRenderPresentation{Composition: composition}); len(got) != 0 {
			t.Fatalf("composition %q without a schedule must send an empty array, got %v", composition, got)
		}
	}
}

// TestMapPinTimingWireOffByDefault pins the rollout safety: with the flag
// unset the producer sends exactly the empty array it sent before the port, so
// a host still running the older renderer (which refuses the field) keeps
// rendering. Turning the flag on is a deploy decision, made together with the
// renderer.
func TestMapPinTimingWireOffByDefault(t *testing.T) {
	t.Setenv(PinTimingEnableEnv, "")
	schedule := []map[string]any{{"id": "city:roma", "start_s": 0.0, "duration_s": 2.5}}
	for _, composition := range []string{"", "city_network_expansion"} {
		got := mapPinTimingWire(mapRenderPresentation{Composition: composition, PinTiming: schedule})
		if len(got) != 0 {
			t.Fatalf("composition %q must not send the schedule while the port is disabled, got %v", composition, got)
		}
		if pinTimingHonored(composition) {
			t.Fatalf("composition %q must not be reported as honouring the schedule while the port is disabled", composition)
		}
	}
}
