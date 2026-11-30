package scriptgeneration

import (
	"strings"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// annotateMapPlaceExclusions records, on every map item, the grounded places of
// its scene whose spoken interval lies entirely outside the item's window. The
// planner owns the window and legitimately drops those places; without this
// annotation the Map Decision Report can only list the pins that survived, so a
// viewer (and the operator) sees *fewer* places than the script named with no
// explanation. The annotation is a declaration, not a planner decision: it
// never adds a pin or changes the window.
//
// Only places the map lane could have drawn are considered (GPE/LOC/FAC and the
// local place types), and a place equal to a pin id or label is skipped: an
// aggregate pin (e.g. `country:italia`) must not be reported twice.
func annotateMapPlaceExclusions(result *contract.GenerateResult) {
	if result == nil || result.EntityTimeline == nil || result.OverlayPlan == nil {
		return
	}
	seen := make(map[string]struct{})
	for i := range result.OverlayPlan.Items {
		item := &result.OverlayPlan.Items[i]
		if !isMapPlanItem(*item) {
			continue
		}
		startUS, endUS := item.StartUSValue(), item.EndUSValue()
		if endUS <= startUS {
			continue
		}
		sceneID := strings.TrimSpace(item.SceneID)
		var exclusions []capabilityoverlay.MapPlaceExclusion
		for _, scene := range result.EntityTimeline.Scenes {
			if sceneID != "" && strings.TrimSpace(scene.SceneID) != sceneID {
				continue
			}
			for _, occurrence := range scene.Entities {
				if !isMapPlaceType(occurrence.Type) {
					continue
				}
				if occurrence.AudioEndUS <= 0 || occurrence.AudioStartUS >= occurrence.AudioEndUS {
					continue
				}
				// Outside means the whole spoken mention sits before the window
				// opens or after it closes. A mention that merely overlaps the
				// boundary is inside the map and belongs to the pin decision.
				if occurrence.AudioEndUS > startUS && occurrence.AudioStartUS < endUS {
					continue
				}
				if pinRepresentsPlace(item.Map.Pins, occurrence.EntityID, occurrence.Name) {
					continue
				}
				dedupeKey := strings.Join([]string{item.ID, occurrence.EntityID, occurrence.Name}, "\x00")
				if _, ok := seen[dedupeKey]; ok {
					continue
				}
				seen[dedupeKey] = struct{}{}
				exclusions = append(exclusions, capabilityoverlay.MapPlaceExclusion{
					EntityID: occurrence.EntityID,
					Label:    occurrence.Name,
					StartUS:  occurrence.AudioStartUS,
					EndUS:    occurrence.AudioEndUS,
				})
			}
		}
		if len(exclusions) == 0 {
			continue
		}
		if item.Params == nil {
			item.Params = make(map[string]any, 1)
		}
		item.Params[capabilityoverlay.MapPlaceExclusionsParam] = capabilityoverlay.MapPlaceExclusionWindow{
			StartUS: startUS, EndUS: endUS, Places: exclusions,
		}
	}
}

// isMapPlanItem is the single predicate for "this plan item draws a map".
func isMapPlanItem(item capmodel.OverlayItem) bool {
	return strings.EqualFold(strings.TrimSpace(item.Kind), "map") && item.Map != nil
}

// isMapPlaceType admits the named-entity types the map lane can ground. The
// list is explicit so a phrase entity (PERSON, ORG, DATE) is never reported as
// a place the map failed to draw.
func isMapPlaceType(entityType string) bool {
	switch strings.ToUpper(strings.TrimSpace(entityType)) {
	case "GPE", "LOC", "LOCATION", "FAC":
		return true
	default:
		return false
	}
}

// pinRepresentsPlace reports whether the item already draws this place. Pins
// carry either the entity id or, for aggregate scopes, a scope key plus the
// place label; matching both keeps the exclusion honest.
func pinRepresentsPlace(pins []capmodel.MapOverlayPin, entityID, label string) bool {
	for _, pin := range pins {
		if entityID != "" && strings.EqualFold(strings.TrimSpace(pin.ID), strings.TrimSpace(entityID)) {
			return true
		}
		if label != "" && strings.EqualFold(strings.TrimSpace(pin.Label), strings.TrimSpace(label)) {
			return true
		}
	}
	return false
}
