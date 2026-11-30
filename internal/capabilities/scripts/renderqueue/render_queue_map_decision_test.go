package renderqueue

import (
	"testing"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/stretchr/testify/require"
)

// TestDecisionReportDeclaresPlacesOutsideTheWindow is the contract of
// MAP-E2E-09: a map that draws two of three grounded places must say which
// place the window left out, with its spoken position and the window bounds.
func TestDecisionReportDeclaresPlacesOutsideTheWindow(t *testing.T) {
	plan := capmodel.OverlayPlan{
		SchemaVersion: "overlay-plan.v1",
		PlanID:        "three-region",
		VideoID:       "three-region-video",
		DurationMS:    8952,
		Items: []capmodel.OverlayItem{{
			ID: "static__firenze__map__01", Kind: "map", SceneID: "scene-1",
			StartMs: 3520, EndMs: 8952,
			Params: map[string]any{
				"map_animation": "city_network_expansion",
				capoverlay.MapPlaceExclusionsParam: map[string]any{
					"start_us": float64(3_520_000), "end_us": float64(8_952_000),
					"places": []any{map[string]any{
						"entity_id": "ent_milano", "label": "Milano",
						"start_us": float64(291_125), "end_us": float64(947_375),
					}},
				},
			},
			Map: &capmodel.MapOverlay{
				Provider: "local",
				Pins: []capmodel.MapOverlayPin{
					{ID: "ent_firenze", Label: "Firenze", Latitude: 43.77, Longitude: 11.25, Color: "#FF3B30", RadiusPX: 6},
					{ID: "ent_bologna", Label: "Bologna", Latitude: 44.49, Longitude: 11.34, Color: "#FF3B30", RadiusPX: 6},
				},
			},
		}},
	}
	report, err := mapRenderPresentation{Composition: "city_network_expansion"}.decisionReport(plan, "seed")
	require.NoError(t, err)

	var found *capoverlay.MapDecisionExclusion
	for i := range report.Exclusions {
		if report.Exclusions[i].Reason == capoverlay.MapExclusionOutsideWindow {
			found = &report.Exclusions[i]
			break
		}
	}
	require.NotNil(t, found, "the excluded place must be declared")
	require.Contains(t, found.Detail, "Milano")
	require.Contains(t, found.Detail, "0.291")
	require.Contains(t, found.Detail, "3.520")
	require.Contains(t, found.Detail, "8.952")
}

// A malformed annotation must not fail a valid render: the report simply has
// nothing extra to say.
func TestDecisionReportIgnoresMalformedPlaceExclusions(t *testing.T) {
	plan := capmodel.OverlayPlan{
		SchemaVersion: "overlay-plan.v1",
		PlanID:        "bad-annotation",
		VideoID:       "bad-annotation-video",
		Items: []capmodel.OverlayItem{{
			ID: "map-1", Kind: "map", StartMs: 0, EndMs: 4000,
			Params: map[string]any{
				"map_animation":                    "area_glow_pulse",
				capoverlay.MapPlaceExclusionsParam: "not-a-list",
			},
			Map: &capmodel.MapOverlay{
				Provider: "local",
				Pins: []capmodel.MapOverlayPin{{
					ID: "city:roma", Label: "Roma", Latitude: 41.9, Longitude: 12.5,
					Color: "#FF3B30", RadiusPX: 6,
				}},
			},
		}},
	}
	report, err := mapRenderPresentation{Composition: "area_glow_pulse"}.decisionReport(plan, "seed")
	require.NoError(t, err)
	for _, exclusion := range report.Exclusions {
		require.NotEqual(t, capoverlay.MapExclusionOutsideWindow, exclusion.Reason)
	}
}
