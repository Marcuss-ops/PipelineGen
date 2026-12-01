package overlays

import (
	"math"
	"sort"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/geodesy"
)

// mapFadeHalfBandZoom is the planner's half-width (in zoom stops) of every LOD
// cross-fade — the exact mirror of the worker's mapLODFadeHalfBandZoom. The
// viewport coverage below certifies each LOD over precisely the interval where
// the worker will render it visible.
const mapFadeHalfBandZoom = 0.5

// flyoverActiveZoomRange mirrors the worker's mapLODActiveZoomRange: the zoom
// interval where LOD[index] is visible over the move.
func flyoverActiveZoomRange(index int, zooms []int, startZoom, endZoom float64) (float64, float64) {
	var low, high float64
	if index == 0 {
		low = startZoom
	} else {
		low = (float64(zooms[index-1])+float64(zooms[index]))/2 - mapFadeHalfBandZoom
		if low < startZoom {
			low = startZoom
		}
	}
	if index == len(zooms)-1 {
		high = endZoom
	} else {
		high = (float64(zooms[index])+float64(zooms[index+1]))/2 + mapFadeHalfBandZoom
		if high > endZoom {
			high = endZoom
		}
	}
	return low, high
}

// routeEndpoints chooses the chronological first and last grounded locations;
// one grounded place intentionally becomes a stationary zoom-to, while a
// multi-place route follows spoken order. It never invents geography from
// spatial sorting or arithmetic averages.
func routeEndpoints(places []MapCandidate, fallback capmodel.MapCenter) (capmodel.MapCenter, capmodel.MapCenter) {
	if len(places) == 0 {
		return fallback, fallback
	}
	ordered := append([]MapCandidate(nil), places...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].StartUS != ordered[j].StartUS {
			return ordered[i].StartUS < ordered[j].StartUS
		}
		return ordered[i].EntityID < ordered[j].EntityID
	})
	return capmodel.MapCenter{Latitude: ordered[0].Latitude, Longitude: ordered[0].Longitude},
		capmodel.MapCenter{Latitude: ordered[len(ordered)-1].Latitude, Longitude: ordered[len(ordered)-1].Longitude}
}

// plateFitsCanvas reports whether the plate's certified raster is exactly the
// canvas the plan renders. A mismatch means the plate's georeference cannot be
// honoured, so the plate is unusable — never scaled.
func plateFitsCanvas(plate MapPlate, canvasWidth, canvasHeight int) bool {
	if len(plate.LODs) == 0 {
		return plate.Width == canvasWidth && plate.Height == canvasHeight
	}
	return plate.Width >= canvasWidth && plate.Height >= canvasHeight &&
		plate.Width <= capmodel.MaxMapRasterWidth && plate.Height <= capmodel.MaxMapRasterHeight
}

// certifyUnitRoute re-certifies the plate a chunked map will actually render.
//
// Narrative grouping may hand several places the plate of the first one, and a
// chunk's camera journey then starts and ends somewhere the resolved ladder was
// never certified for: the worker validates every LOD over the exact zoom
// interval where it is visible and voids the plan when the emitted route leaves
// the raster. The item's own endpoints are the only route the renderer will
// travel, so the flyover is re-resolved for them and the chunk keeps its pins
// only when the new ladder covers every one of them. When no certified journey
// exists, use its coarse certified plate as a static map when it covers the
// chunk. Keeping the old camera ladder would send a route certified for the
// original group to the worker, where its per-LOD viewport check can reject the
// whole render after the chunk boundaries have changed.
func certifyUnitRoute(plate MapPlate, places []MapCandidate, resolver PlateResolver, canvasWidth, canvasHeight int) MapPlate {
	if len(plate.LODs) < 2 || resolver == nil || canvasWidth <= 0 || canvasHeight <= 0 || len(places) == 0 {
		return plate
	}
	flyovers, ok := resolver.(FlyoverPlateResolver)
	if !ok {
		return plate
	}
	from, to := routeEndpoints(places, plate.Center)
	certified, ok := flyovers.ResolveFlyover(from, to, canvasWidth, canvasHeight)
	if !ok || len(certified.LODs) == 0 || !plateTextMatches(plate, certified) || !plateCoversPlaces(certified, places) || !plateCoversCameraMove(certified, from, to, canvasWidth, canvasHeight) {
		return staticPlateForPlaces(plate, places, canvasWidth, canvasHeight)
	}
	return certified
}

// plateCoversCameraMove proves the viewport coverage of every raster over the
// exact zoom range where it is visible, including cross-fade bands. Pin
// containment alone is insufficient: the basemap can contain every endpoint
// while the moving camera still exposes pixels outside an intermediate LOD.
func plateCoversCameraMove(plate MapPlate, from, to capmodel.MapCenter, canvasWidth, canvasHeight int) bool {
	if len(plate.LODs) == 0 || canvasWidth <= 0 || canvasHeight <= 0 {
		return false
	}
	windows := make([]geodesy.Window, 0, len(plate.LODs)+1)
	zooms := make([]int, 0, len(plate.LODs)+1)
	windows = append(windows, plate.Window)
	zooms = append(zooms, plate.Zoom)
	for _, lod := range plate.LODs {
		windows = append(windows, geodesy.CenteredOn(lod.Center.Latitude, lod.Center.Longitude, lod.Zoom, lod.Width, lod.Height))
		zooms = append(zooms, lod.Zoom)
	}
	startZoom, endZoom := float64(plate.Zoom), float64(plate.LODs[len(plate.LODs)-1].Zoom)
	fromPoint := geodesy.Point{Latitude: from.Latitude, Longitude: from.Longitude}
	toPoint := geodesy.Point{Latitude: to.Latitude, Longitude: to.Longitude}
	for index, window := range windows {
		low, high := flyoverActiveZoomRange(index, zooms, startZoom, endZoom)
		if !window.CoversMove(fromPoint, toPoint, startZoom, endZoom, low, high, canvasWidth, canvasHeight) {
			return false
		}
	}
	return true
}

func staticPlateForPlaces(plate MapPlate, places []MapCandidate, canvasWidth, canvasHeight int) MapPlate {
	if !plate.RasterDeferred || len(places) == 0 || canvasWidth <= 0 || canvasHeight <= 0 {
		return plate
	}
	for _, place := range places {
		if !plate.Window.Contains(place.Latitude, place.Longitude) {
			return plate
		}
	}
	// Deferred plates have no raster bytes of their own: the map renderer
	// fetches tiles for the declared viewport. Recenter that static viewport on
	// the chunk's projected pin bounds so the pins remain inside the map after
	// the old, route-specific LOD ladder is discarded.
	center, ok := deferredStaticCenter(plate, places, canvasWidth, canvasHeight)
	if !ok {
		return plate
	}
	plate.Center = center
	plate.Width = canvasWidth
	plate.Height = canvasHeight
	plate.LODs = nil
	return plate
}

func deferredStaticCenter(plate MapPlate, places []MapCandidate, canvasWidth, canvasHeight int) (capmodel.MapCenter, bool) {
	firstX, firstY := geodesy.LatLonToGlobalPixel(places[0].Latitude, places[0].Longitude, plate.Zoom)
	minX, maxX, minY, maxY := firstX, firstX, firstY, firstY
	worldWidth := geodesy.MercatorTileSize * math.Pow(2, float64(plate.Zoom))
	for _, place := range places[1:] {
		x, y := geodesy.LatLonToGlobalPixel(place.Latitude, place.Longitude, plate.Zoom)
		deltaX := x - firstX
		if deltaX > worldWidth/2 {
			deltaX -= worldWidth
		} else if deltaX < -worldWidth/2 {
			deltaX += worldWidth
		}
		x = firstX + deltaX
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	// Keep a small safety margin so pins are not parked on the frame edge.
	if maxX-minX > float64(canvasWidth)*0.9 || maxY-minY > float64(canvasHeight)*0.9 {
		return capmodel.MapCenter{}, false
	}
	lat, lon := geodesy.GlobalPixelToLatLon((minX+maxX)/2, (minY+maxY)/2, plate.Zoom)
	window := geodesy.CenteredOn(lat, lon, plate.Zoom, canvasWidth, canvasHeight)
	for _, place := range places {
		if !window.Contains(place.Latitude, place.Longitude) {
			return capmodel.MapCenter{}, false
		}
	}
	return capmodel.MapCenter{Latitude: lat, Longitude: lon}, true
}

// plateTextMatches keeps the provenance the plan already carries: a re-resolved
// ladder is only substitutable when it describes the same imagery licensing.
func plateTextMatches(current, candidate MapPlate) bool {
	return current.License == candidate.License && current.Attribution == candidate.Attribution
}

// plateCoversPlaces reports whether every pin of the chunk falls inside the
// certified base raster and each of its LODs.
func plateCoversPlaces(plate MapPlate, places []MapCandidate) bool {
	windows := make([]geodesy.Window, 0, len(plate.LODs)+1)
	windows = append(windows, plate.Window)
	for _, lod := range plate.LODs {
		windows = append(windows, geodesy.CenteredOn(lod.Center.Latitude, lod.Center.Longitude, lod.Zoom, lod.Width, lod.Height))
	}
	for _, place := range places {
		for _, window := range windows {
			if !window.Contains(place.Latitude, place.Longitude) {
				return false
			}
		}
	}
	return true
}
