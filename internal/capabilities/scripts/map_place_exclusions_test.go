package scriptgeneration

import (
	"testing"

	capabilityentities "github.com/Marcuss-ops/PipelineGen/internal/capabilities/entities"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/stretchr/testify/require"
)

// mapWithWindow builds the one-item plan the three-region run produced: the
// window opens at Firenze (3.520 s) and closes at the end of the scene.
func mapWithWindow(pins ...capmodel.MapOverlayPin) *contract.GenerateResult {
	return &contract.GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{
			Items: []capmodel.OverlayItem{{
				ID: "static__firenze__map__01", Kind: "map", SceneID: "scene-1",
				StartMs: 3520, EndMs: 8952,
				Map: &capmodel.MapOverlay{Pins: pins},
			}},
		},
		EntityTimeline: &capabilityentities.EntityTimeline{
			Version: 1,
			Scenes: []capabilityentities.SceneEntityTimeline{{
				SceneID: "scene-1",
				Entities: []capabilityentities.EntityOccurrence{
					{EntityID: "ent_milano", Name: "Milano", Type: "GPE", AudioStartUS: 291_125, AudioEndUS: 947_375},
					{EntityID: "ent_firenze", Name: "Firenze", Type: "GPE", AudioStartUS: 3_520_925, AudioEndUS: 4_359_885},
					{EntityID: "ent_bologna", Name: "Bologna", Type: "GPE", AudioStartUS: 6_119_335, AudioEndUS: 6_657_835},
					{EntityID: "ent_person", Name: "Chi parla", Type: "PERSON", AudioStartUS: 100_000, AudioEndUS: 200_000},
				},
			}},
		},
	}
}

func exclusionsOf(t *testing.T, params map[string]any) capabilityoverlay.MapPlaceExclusionWindow {
	t.Helper()
	window, ok := capabilityoverlay.ParseMapPlaceExclusions(params)
	if !ok {
		return capabilityoverlay.MapPlaceExclusionWindow{}
	}
	return window
}

func TestAnnotateMapPlaceExclusionsDeclaresOnlyPlacesBeforeTheWindow(t *testing.T) {
	result := mapWithWindow(
		capmodel.MapOverlayPin{ID: "ent_firenze", Label: "Firenze"},
		capmodel.MapOverlayPin{ID: "ent_bologna", Label: "Bologna"},
	)
	annotateMapPlaceExclusions(result)

	window := exclusionsOf(t, result.OverlayPlan.Items[0].Params)
	require.Equal(t, int64(3_520_000), window.StartUS, "the ABSOLUTE window must travel with the places")
	require.Equal(t, int64(8_952_000), window.EndUS)
	require.Len(t, window.Places, 1, "only Milano is outside the window")
	require.Equal(t, "ent_milano", window.Places[0].EntityID)
	require.Equal(t, "Milano", window.Places[0].Label)
	require.Equal(t, int64(291_125), window.Places[0].StartUS)

	// Everything the map already draws, and every non-place entity, must stay
	// out: a report that repeats a pin or a person is noise, not an explanation.
	for _, exclusion := range window.Places {
		require.NotEqual(t, "ent_firenze", exclusion.EntityID)
		require.NotEqual(t, "ent_bologna", exclusion.EntityID)
		require.NotEqual(t, "ent_person", exclusion.EntityID)
	}
}

func TestAnnotateMapPlaceExclusionsKeepsOverlappingMentions(t *testing.T) {
	result := mapWithWindow(capmodel.MapOverlayPin{ID: "ent_x", Label: "X"})
	// The mention starts before the window and ends inside it: the planner may
	// still draw it, so it is not "outside".
	result.EntityTimeline.Scenes[0].Entities = []capabilityentities.EntityOccurrence{{
		EntityID: "ent_milano", Name: "Milano", Type: "GPE",
		AudioStartUS: 3_000_000, AudioEndUS: 3_700_000,
	}}
	annotateMapPlaceExclusions(result)
	require.Empty(t, exclusionsOf(t, result.OverlayPlan.Items[0].Params).Places)
}

func TestAnnotateMapPlaceExclusionsSkipsOtherScenesAndNonMapItems(t *testing.T) {
	result := mapWithWindow(capmodel.MapOverlayPin{ID: "ent_firenze", Label: "Firenze"})
	result.EntityTimeline.Scenes[0].SceneID = "scene-2"
	annotateMapPlaceExclusions(result)
	require.Empty(t, exclusionsOf(t, result.OverlayPlan.Items[0].Params).Places)

	result = mapWithWindow(capmodel.MapOverlayPin{ID: "ent_firenze", Label: "Firenze"})
	result.OverlayPlan.Items[0].Kind = "phrase"
	annotateMapPlaceExclusions(result)
	require.Empty(t, exclusionsOf(t, result.OverlayPlan.Items[0].Params).Places)
}

func TestAnnotateMapPlaceExclusionsIsIdempotent(t *testing.T) {
	result := mapWithWindow(capmodel.MapOverlayPin{ID: "ent_firenze", Label: "Firenze"})
	annotateMapPlaceExclusions(result)
	first := exclusionsOf(t, result.OverlayPlan.Items[0].Params)
	require.Len(t, first.Places, 1)
	annotateMapPlaceExclusions(result)
	second := exclusionsOf(t, result.OverlayPlan.Items[0].Params)
	require.Equal(t, first, second, "re-planning the same document must not duplicate the declaration")
}
