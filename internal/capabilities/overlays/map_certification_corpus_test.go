package overlays

import (
	"math"
	"testing"
)

// mapCertificationPin is one grounded place from the map certification corpus
// (MAP-01…MAP-24 in the map E2E wave). The corpus is small and deterministic:
// each case isolates one framing/selection behaviour, so a failure names the
// behaviour instead of a whole documentary.
type mapCertificationPin struct {
	id   string
	lat  float64
	lon  float64
	role string
}

var mapCertificationCorpus = []struct {
	id    string
	title string
	pins  []mapCertificationPin
}{
	{
		id: "MAP-01", title: "single city (Milano)",
		pins: []mapCertificationPin{{"city:milano", 45.4642, 9.19, "city"}},
	},
	{
		id: "MAP-02", title: "country, region and city (Italia/Toscana/Firenze)",
		pins: []mapCertificationPin{
			{"country:italia", 42.5048, 12.5725, "country"},
			{"region:toscana", 43.4586541, 11.1389204, "region"},
			{"city:firenze", 43.7697955, 11.2556404, "city"},
		},
	},
	{
		id: "MAP-03", title: "five-city route (Milano→Napoli)",
		pins: []mapCertificationPin{
			{"city:milano", 45.4642, 9.19, "city"},
			{"city:bologna", 44.4949, 11.3426, "city"},
			{"city:firenze", 43.7696, 11.2558, "city"},
			{"city:roma", 41.9028, 12.4964, "city"},
			{"city:napoli", 40.8518, 14.2681, "city"},
		},
	},
	{
		id: "MAP-04", title: "intercontinental (New York/London/Tokyo)",
		pins: []mapCertificationPin{
			{"city:new_york", 40.7128, -74.0060, "city"},
			{"city:london", 51.5074, -0.1278, "city"},
			{"city:tokyo", 35.6762, 139.6503, "city"},
		},
	},
	{
		id: "MAP-24", title: "antimeridian pair (Tokyo/San Francisco)",
		pins: []mapCertificationPin{
			{"city:tokyo", 35.6762, 139.6503, "city"},
			{"city:san_francisco", 37.7749, -122.4194, "city"},
		},
	},
}

func wirePins(pins []mapCertificationPin) []map[string]any {
	out := make([]map[string]any, 0, len(pins))
	for _, pin := range pins {
		out = append(out, map[string]any{
			"id": pin.id, "label": pin.id,
			"latitude": pin.lat, "longitude": pin.lon,
		})
	}
	return out
}

// TestMapCertificationCorpusKeepsEveryPlaceInFrame certifies the framing
// invariant for the whole corpus: whatever the pin count and whether or not
// the places straddle the antimeridian, MapNativeCameraFraming must return a
// camera envelope that keeps every drawn place inside the native frame margin.
// This is the geometry half of "no place is cut off"; the selection half is
// TestSelectMapCompositionNeverDropsAPin.
func TestMapCertificationCorpusKeepsEveryPlaceInFrame(t *testing.T) {
	const (
		width  = 1920
		height = 1080
		margin = 0.12
	)
	for _, fixture := range mapCertificationCorpus {
		fixture := fixture
		t.Run(fixture.id, func(t *testing.T) {
			pins := wirePins(fixture.pins)
			lat, lon, start, end, send := MapNativeCameraFraming(pins, width, height, false, 0, 0)
			if len(fixture.pins) > 1 && !send {
				t.Fatalf("%s: a multi-place map must send the fit zooms", fixture.title)
			}
			if len(fixture.pins) > 1 && !(start <= end) {
				t.Fatalf("%s: start zoom %.3f must not exceed end zoom %.3f", fixture.title, start, end)
			}
			if len(fixture.pins) == 1 {
				if send {
					t.Fatalf("%s: a single place without a grounded camera move keeps the renderer's product dive", fixture.title)
				}
				if math.Abs(lat-fixture.pins[0].lat) > 1e-9 || math.Abs(lon-fixture.pins[0].lon) > 1e-9 {
					t.Fatalf("%s: anchor must be the place itself, got (%f,%f)", fixture.title, lat, lon)
				}
				return
			}
			// Re-derive the native projection at the chosen end zoom and check
			// every place lands inside the frame minus its margin.
			world := 256.0 * math.Pow(2, end)
			anchorX := (lon + 180) / 360
			anchorY := mercatorYFraction(lat)
			for _, pin := range fixture.pins {
				dx := math.Abs(((pin.lon+180)/360)-anchorX) * world
				dy := math.Abs(mercatorYFraction(pin.lat)-anchorY) * world
				if dx > float64(width)*(0.5-margin)+1 {
					t.Errorf("%s: %s is %.1fpx off-centre horizontally at zoom %.2f (limit %.1f)", fixture.title, pin.id, dx, end, float64(width)*(0.5-margin))
				}
				if dy > float64(height)*(0.5-margin)+1 {
					t.Errorf("%s: %s is %.1fpx off-centre vertically at zoom %.2f (limit %.1f)", fixture.title, pin.id, dy, end, float64(height)*(0.5-margin))
				}
			}
		})
	}
}

// TestMapCertificationCorpusSelectsMultiPlaceComposition certifies the
// selection invariant over the same corpus: a map holding more than one place
// never receives a composition that draws a single place.
func TestMapCertificationCorpusSelectsMultiPlaceComposition(t *testing.T) {
	for _, fixture := range mapCertificationCorpus {
		fixture := fixture
		t.Run(fixture.id, func(t *testing.T) {
			pinCount := len(fixture.pins)
			for seed := 0; seed < 32; seed++ {
				got := SelectMapComposition(string(rune('a'+seed%26))+"-"+fixture.id, "scene-1", "item-1", pinCount)
				if pinCount > 1 && got != "" && !MapCompositionDrawsAllPins(got) {
					t.Fatalf("%s: composition %q draws one place for %d pins", fixture.title, got, pinCount)
				}
				// With one place every certified composition draws it, so the
				// only requirement there is that the draw stays certified.
				if pinCount == 1 && got != "" && !containsString(MapCompositionCertified(), got) {
					t.Fatalf("%s: single-place draw %q is not certified", fixture.title, got)
				}
			}
		})
	}
}

// TestMapCertificationDuplicatePinsCollapse certifies MAP-15: the same place
// repeated in one composition is one place for framing purposes, so a repeated
// city does not stretch the camera or duplicate a pin.
func TestMapCertificationDuplicatePinsCollapse(t *testing.T) {
	repeated := []mapCertificationPin{
		{"city:milano", 45.4642, 9.19, "city"},
		{"city:milano", 45.4642, 9.19, "city"},
		{"city:milano", 45.4642, 9.19, "city"},
		{"city:milano", 45.4642, 9.19, "city"},
	}
	lat, lon, _, _, send := MapNativeCameraFraming(wirePins(repeated), 1920, 1080, false, 0, 0)
	if send {
		t.Fatal("four copies of one place must collapse to a single place (product dive), not a multi-place fit")
	}
	if math.Abs(lat-45.4642) > 1e-9 || math.Abs(lon-9.19) > 1e-9 {
		t.Fatalf("duplicate place must anchor on itself, got (%f,%f)", lat, lon)
	}
}
