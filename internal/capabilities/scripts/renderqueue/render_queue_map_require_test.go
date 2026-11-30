package renderqueue

import (
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// requireMapPlan is the smallest plan that reaches the composition boundary:
// one grounded pin, one map item, and the explicit requirements under test.
func requireMapPlan(require ...string) capmodel.OverlayPlan {
	params := map[string]any{
		"map_animation": "area_glow_pulse",
		"map_require":   require,
	}
	return capmodel.OverlayPlan{
		SchemaVersion: "overlay-plan.v1",
		PlanID:        "require-test",
		VideoID:       "require-video",
		DurationMS:    6000,
		Items: []capmodel.OverlayItem{{
			ID: "map-1", Kind: "map", StartMs: 0, EndMs: 6000,
			Params: params,
			Map: &capmodel.MapOverlay{
				Provider: "local", AreaGlowRadiusKM: 10,
				Pins: []capmodel.MapOverlayPin{{
					ID: "city:roma", Label: "Roma",
					Latitude: 41.9, Longitude: 12.5, Color: "#ffffff", RadiusPX: 6,
				}},
			},
		}},
	}
}

// TestRequiredCapabilityFailsClosedAtTheCompositionBoundary is the contract the
// ticket asks for: a capability the caller DEMANDED and the composed map cannot
// honour stops the render with the capability named. Without `require` the same
// map renders and merely declares the degradation.
func TestRequiredCapabilityFailsClosedAtTheCompositionBoundary(t *testing.T) {
	t.Setenv(PinTimingEnableEnv, "1")
	// The glow composition draws the ring and its single pin, so these two
	// requirements are honoured: the map must render.
	for _, requirement := range []string{"pins", "area_glow"} {
		if _, err := resolveMapRenderPresentation(requireMapPlan(requirement), "seed", "slot", 1920, 1080); err != nil {
			t.Fatalf("requirement %q is honoured by area_glow_pulse but the render was refused: %v", requirement, err)
		}
	}
	// A composition that draws one place cannot apply the per-pin schedule, and
	// pin accent/cards are still not ported: both must fail closed, by contract.
	cases := []struct {
		require string
		want    string
	}{
		{"pin_timing", "per-pin spoken schedule"},
		{"pin_presentation", "palette"},
	}
	for _, tc := range cases {
		_, err := resolveMapRenderPresentation(requireMapPlan(tc.require), "seed", "slot", 1920, 1080)
		if err == nil {
			t.Fatalf("requirement %q cannot be honoured by area_glow_pulse but the render proceeded", tc.require)
		}
		if !strings.Contains(err.Error(), tc.require) || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("requirement %q failure must name the capability and the reason, got %v", tc.require, err)
		}
	}
	// The same map with no requirement renders: the degradation stays a
	// declaration, which is what a best-effort caller asked for.
	if _, err := resolveMapRenderPresentation(requireMapPlan(), "seed", "slot", 1920, 1080); err != nil {
		t.Fatalf("a map without requirements must keep rendering: %v", err)
	}
}
