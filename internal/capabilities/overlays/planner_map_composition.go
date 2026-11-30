package overlays

import "strings"

// Map composition families: the editorial look one composition draws. The
// random draw is family-first, so one job varies across looks instead of
// deepening one of them. These constants are the SINGLE spelling of the family
// names: the typed resolver projection (map_composition.go) aliases
// them and the classification below is the only switch.
const (
	MapFamilyLocationFocus = "location_focus"
	MapFamilyMultiPin      = "multi_pin"
	MapFamilyJourney       = "journey_route"
	MapFamilyRegion        = "region_highlight"
	MapFamilyComparison    = "comparison"
	MapFamilyEditorial     = "editorial_documentary"
)

// mapCompositionFamily groups certified map compositions by editorial intent.
// A family is eligible only when the item's pin count fits its range, so a
// composition is never chosen for data it cannot draw.
// The authoritative catalog is the animation registry, and its map.composition
// entries are the projection of the native renderer's own vocabulary
// (ChrononPlugin/plugins/maps/maps-renderer-catalog.v1.json); this file holds
// no independent sampling pool — it only groups what the registry certifies,
// so adding a composition cannot diverge between planner and resolver.
type mapCompositionFamily struct {
	name    string
	members []string
	minPins int
	maxPins int
}

// MapCompositionFamilyOf classifies one certified composition id by the look
// it draws (the family is not a registry field: the registry owns identity and
// servability, this switch owns editorial grouping). The resolver facade
// (map_composition.go MapCompositionFamilyKindOf) wraps it, so planner and
// can never disagree about a family. Unknown ids stay in location_focus.
func MapCompositionFamilyOf(id string) string {
	switch strings.TrimSpace(id) {
	case "territory_glow_reveal", "satellite_scan_reveal", "territory_flood_fill",
		"territory_tactical_fill", "territory_extrusion", "volumetric_laser_scan",
		"vector_particle_flow", "holographic_postfx", "area_glow_pulse":
		return MapFamilyRegion
	case "route_line", "multi_leg_flight":
		return MapFamilyJourney
	case "editorial_vox", "editorial_paper_cutout", "editorial_dark_radar",
		"editorial_connection_arc", "editorial_floating_island":
		return MapFamilyEditorial
	}
	return MapFamilyLocationFocus
}

// PortedMapCompositions lists the map compositions the single dynamic map
// renderer (ChrononPlugin/maps_dynamic_map_render) can render from the data
// PipelineGen carries or explicit map_presentation fields. Special geography
// and extra-data styles remain exact-only and fail closed when requirements
// are missing.
//
// This is the SINGLE ported-subset declaration: the resolver's random pool
// (map_composition.go MapCompositionRandomPool) and the backend capability
// resolution project this same list.
func PortedMapCompositions() []string {
	return []string{
		"route_line",
		"multi_leg_flight",
		"territory_glow_reveal",
		"satellite_scan_reveal",
		"territory_flood_fill",
		"territory_tactical_fill",
		"territory_extrusion",
		"volumetric_laser_scan",
		"vector_particle_flow",
		"holographic_postfx",
		"continental_atlas",
		"historic_location_timeline",
		"radar_location_reveal",
		"light_beam_drop",
		"city_network_expansion",
		"map_style_morph",
		"editorial_vox",
		"editorial_paper_cutout",
		"editorial_dark_radar",
		"editorial_connection_arc",
		"editorial_floating_island",
		"area_glow_pulse",
	}
}

// MapCompositionMultiPinIDs lists the certified compositions whose renderer
// branch iterates EVERY pin. It is derived from the single native
// implementation (ChrononPlugin/plugins/maps/src/map_plate_render_frames.cpp):
// route_line/multi_leg_flight build a route over all stops,
// city_network_expansion draws a node per pin, continental_atlas draws every
// label, and the base flyover ("" — the else branch) labels every pin.
//
// Every other composition calls geo_to_screen(pins.front()) and therefore draws
// ONE place. Their registry max_pin_count is 1; the map decision report must
// never claim a place was presented by a composition that cannot draw it.
func MapCompositionMultiPinIDs() []string {
	return []string{
		"route_line",
		"multi_leg_flight",
		"city_network_expansion",
		"continental_atlas",
		"label_choreography",
	}
}

// MapCompositionDrawsAllPins reports whether one composition draws every
// grounded pin. The empty id is the certified base flyover, which labels every
// pin, so it always qualifies.
func MapCompositionDrawsAllPins(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return true
	}
	for _, candidate := range MapCompositionMultiPinIDs() {
		if candidate == id {
			return true
		}
	}
	return false
}

// MapCompositionAppliesPinTiming reports whether a composition's renderer
// branch honours the per-pin spoken activation windows.
//
// The native port applies the schedule where a composition draws EVERY pin:
// the certified base flyover ("") and city_network_expansion. The route
// compositions drive their own waypoint timing from route_timing, and the
// single-place families draw one place, so a schedule sent to those would be
// accepted and then ignored — which the renderer refuses and this function
// prevents the producer from asking for.
func MapCompositionAppliesPinTiming(id string) bool {
	switch strings.TrimSpace(id) {
	case "", "city_network_expansion":
		return true
	default:
		return false
	}
}

// mapCompositionFamilies builds families from the registry-certified random
// pool (the restrained sampler subset) restricted to the compositions the
// single dynamic renderer actually draws (PortedMapCompositions), grouped by
// the single family classification above. No hardcoded member lists: the
// registry certifies the catalog (a projection of the ChrononPlugin map
// catalog), the ported subset decides servability.
func mapCompositionFamilies(pinCount int) []mapCompositionFamily {
	ported := map[string]bool{}
	for _, id := range PortedMapCompositions() {
		ported[id] = true
	}
	pool := []string{}
	for _, id := range AnimationRandomCandidates("map.composition") {
		if ported[id] {
			pool = append(pool, id)
		}
	}
	if len(pool) == 0 {
		for _, id := range AnimationCandidates("map.composition") {
			if ported[id] {
				pool = append(pool, id)
			}
		}
	}
	byFamily := map[string][]string{}
	order := []string{}
	for _, id := range pool {
		// Pin-count eligibility comes from the registry (Min/MaxPinCount).
		eligible := false
		for _, e := range AnimationMapCompositionCandidates(pinCount) {
			if e == id {
				eligible = true
				break
			}
		}
		if !eligible {
			continue
		}
		fam := MapCompositionFamilyOf(id)
		if _, seen := byFamily[fam]; !seen {
			order = append(order, fam)
		}
		byFamily[fam] = append(byFamily[fam], id)
	}
	out := make([]mapCompositionFamily, 0, len(order))
	for _, fam := range order {
		out = append(out, mapCompositionFamily{name: fam, members: byFamily[fam], minPins: 1, maxPins: maxMapPinsPerGroup})
	}
	return out
}

// SelectMapComposition picks a certified, servable composition for one static
// map item. The family is chosen among those compatible with pinCount and
// ported to the single dynamic renderer, then the member within it. Both draws
// are seeded by (seed, scene, item), so the same job always yields the same
// composition and a new job may yield another. It returns "" when no family
// fits the data — the certified base flyover presentation, never an unportable
// composition.
func SelectMapComposition(seed, sceneID, itemID string, pinCount int) string {
	if pinCount < 1 || pinCount > maxMapPinsPerGroup {
		return ""
	}
	eligible := mapCompositionFamilies(pinCount)
	if len(eligible) == 0 {
		return ""
	}
	scope := seed + "\x00" + sceneID
	family := eligible[SeededGroupIndex(scope, "map_family", itemID, len(eligible))]
	return family.members[SeededGroupIndex(scope, "map_composition", itemID, len(family.members))]
}
