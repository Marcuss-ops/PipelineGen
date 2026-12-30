package geography

import (
	"context"
	"strings"
	"testing"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// countryConstrainedGeocoder reproduces the provider behaviour the r14 job hit:
// a place is unresolvable when the lookup carries a country the place does not
// belong to, and resolves normally once the frame is dropped.
type countryConstrainedGeocoder struct {
	calls []capabilitygeocoding.Request
}

func (g *countryConstrainedGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	switch req.Query {
	case "Parigi":
		if req.Context.CountryCode != "" {
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
		return capabilitygeocoding.Result{Latitude: 48.8534951, Longitude: 2.3483915, Scope: "city", Country: "Francia", CountryCode: "fr"}, nil
	case "Roma":
		// Rome is only resolvable under the Italian frame, like the r14 job:
		// the unconstrained lookup returns the provider's ambiguous top hit.
		if req.Context.CountryCode != "it" {
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
		return capabilitygeocoding.Result{Latitude: 41.8933, Longitude: 12.4829, Scope: "city", Country: "Italia", CountryCode: "it"}, nil
	case "Torino":
		return capabilitygeocoding.Result{Latitude: 45.0678, Longitude: 7.6825, Scope: "city", Country: "Italia", CountryCode: "it"}, nil
	case "Italia":
		return capabilitygeocoding.Result{Latitude: 42.6384, Longitude: 12.6743, Scope: "country", Country: "Italia", CountryCode: "it"}, nil
	case "Francia":
		return capabilitygeocoding.Result{Latitude: 46.6034, Longitude: 1.8883, Scope: "country", Country: "Francia", CountryCode: "fr"}, nil
	default:
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}
}

func place(name string) scriptpkg.AnnotatedEntity {
	return scriptpkg.AnnotatedEntity{Text: name, CanonicalName: name, Type: "GPE"}
}

func grounded(name string, lat, lon float64, scope, country, code string) scriptpkg.AnnotatedEntity {
	entity := place(name)
	entity.Geo = &scriptpkg.GeoCoordinate{Latitude: lat, Longitude: lon, Scope: scope, Country: country, CountryCode: code}
	return entity
}

// A scene that names two countries must not resolve a city after dropping all
// country constraints. When neither grounded frame resolves it, leave the pin
// absent rather than turning the provider's unscoped ranking into evidence.
func TestEnrichMultiCountrySceneDoesNotUseUnconstrainedFallback(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			place("Roma"), place("Torino"), place("Parigi"),
			place("Italia"), place("Alpi"), place("Francia"), place("Italia"),
		},
	}
	geocoder := &countryConstrainedGeocoder{}
	annotations := map[int]*scriptpkg.SceneAnnotations{0: annotation}
	if err := Enrich(context.Background(), geocoder, annotations, "it"); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	parigi := annotation.PrimaryEntities[2]
	if parigi.Geo != nil {
		t.Fatalf("Parigi resolved without an evidence-backed frame: %+v", parigi.Geo)
	}
	// Rome needs the Italian frame: the multi-country retry must try the
	// countries the scene grounded before falling back to no constraint.
	roma := annotation.PrimaryEntities[0]
	if roma.Geo == nil {
		t.Fatalf("Roma still unresolved after the retry pass; calls=%v", geocoder.calls)
	}
	if roma.Geo.CountryCode != "it" {
		t.Fatalf("Roma resolved to %q, want it", roma.Geo.CountryCode)
	}
	for _, call := range geocoder.calls {
		if call.Query == "Parigi" && call.Context.IsZero() {
			t.Fatalf("Parigi used an unconstrained fallback: %+v", call)
		}
	}
}

// A single-country scene keeps the frame: that is what disambiguates a
// namesake city.
func TestEnrichKeepsTheCountryFrameForASingleCountryScene(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			grounded("Italia", 42.63, 12.67, "country", "Italia", "it"),
			place("Parigi"),
		},
	}
	geocoder := &countryConstrainedGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it"); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if annotation.PrimaryEntities[1].Geo != nil {
		t.Fatalf("Parigi resolved inside a single-country Italian scene, want the constrained lookup to fail closed")
	}
	for _, call := range geocoder.calls {
		if call.Query == "Parigi" && call.Context.CountryCode == "" {
			t.Fatalf("single-country scene dropped its frame: %+v", call)
		}
	}
}

type stalePaviaGeocoder struct{ calls []capabilitygeocoding.Request }

func (g *stalePaviaGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	if req.Query != "Pavia" || req.Context.CountryCode != "it" {
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}
	return capabilitygeocoding.Result{Latitude: 45.1847, Longitude: 9.1582, Scope: "city", Country: "Italia", CountryCode: "it", AdminRegion: "Lombardia"}, nil
}

func TestEnrichRechecksCachedCityAgainstExplicitCountry(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{
		grounded("Pavia", 10.7748057, 122.5419293, "city", "Philippines", "ph"),
		grounded("Italia", 42.6384, 12.6743, "country", "Italia", "it"),
	}}
	geocoder := &stalePaviaGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it"); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := annotation.PrimaryEntities[0].Geo; got == nil || got.CountryCode != "it" || got.Latitude != 45.1847 {
		t.Fatalf("Pavia retained stale or wrong coordinates: %+v", got)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Context.CountryCode != "it" {
		t.Fatalf("Pavia was not re-resolved under explicit Italy context: %+v", geocoder.calls)
	}
}

type paviaIloiloGeocoder struct{ calls []capabilitygeocoding.Request }

func (g *paviaIloiloGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	switch req.Query {
	case "Iloilo":
		if req.Context.CountryCode != "" {
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
		return capabilitygeocoding.Result{Latitude: 10.7202, Longitude: 122.5621, Scope: "region", Country: "Filippine", CountryCode: "ph", AdminRegion: "Iloilo"}, nil
	case "Pavia":
		if req.Context.CountryCode == "ph" && req.Context.Region == "Iloilo" {
			return capabilitygeocoding.Result{Latitude: 10.7748, Longitude: 122.5419, Scope: "city", Country: "Filippine", CountryCode: "ph", AdminRegion: "Iloilo"}, nil
		}
		if req.Context.CountryCode == "it" {
			return capabilitygeocoding.Result{Latitude: 45.1847, Longitude: 9.1582, Scope: "city", Country: "Italia", CountryCode: "it", AdminRegion: "Lombardia"}, nil
		}
	case "Italia":
		if req.Context.IsZero() {
			return capabilitygeocoding.Result{Latitude: 42.6384, Longitude: 12.6743, Scope: "country", Country: "Italia", CountryCode: "it"}, nil
		}
	case "Filippine":
		if req.Context.IsZero() {
			return capabilitygeocoding.Result{Latitude: 12.8797, Longitude: 121.774, Scope: "country", Country: "Filippine", CountryCode: "ph"}, nil
		}
	}
	return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
}

// A country exonym in Italian must not inherit the preceding country's frame;
// the nearby Iloilo context must resolve Pavia to the Philippine city.
func TestEnrichPaviaIloiloWithItalianCountryExonym(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{
		place("Pavia"), place("Iloilo"), place("Italia"), place("Filippine"),
	}}
	geocoder := &paviaIloiloGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it", Options{
		SceneTexts: map[int]string{0: "Pavia in Italia è distinta da Pavia, Iloilo, nelle Filippine."},
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	var paviaGeo *scriptpkg.GeoCoordinate
	for _, entity := range annotation.PrimaryEntities {
		if entity.CanonicalName == "Pavia" {
			paviaGeo = entity.Geo
		}
	}
	if paviaGeo == nil || paviaGeo.CountryCode != "ph" || paviaGeo.AdminRegion != "Iloilo" || paviaGeo.Latitude != 10.7748 {
		t.Fatalf("Pavia resolved to %+v, want Pavia, Iloilo, Philippines", paviaGeo)
	}
	for _, call := range geocoder.calls {
		if call.Query == "Filippine" && !call.Context.IsZero() {
			t.Fatalf("country exonym inherited a scene frame: %+v", call)
		}
	}
}

func TestEnrichPrefersSceneContextOverConflictingDocumentContext(t *testing.T) {
	italy := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Pavia")}}
	philippines := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Pavia")}}
	geocoder := &paviaIloiloGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: italy, 1: philippines}, "it", Options{
		SceneTexts: map[int]string{
			0: "Pavia, Italia.",
			1: "Pavia, Iloilo, nelle Filippine.",
		},
		DocumentText: "Pavia, Italia è distinta da Pavia, Iloilo, nelle Filippine.",
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	italyGeo := italy.PrimaryEntities[0].Geo
	if italyGeo == nil || italyGeo.CountryCode != "it" || italyGeo.AdminRegion != "Lombardia" || italyGeo.Latitude != 45.1847 {
		t.Fatalf("Italian scene Pavia resolved to %+v, want Pavia, Lombardia, Italia", italyGeo)
	}
	philippinesGeo := philippines.PrimaryEntities[0].Geo
	if philippinesGeo == nil || philippinesGeo.CountryCode != "ph" || philippinesGeo.AdminRegion != "Iloilo" || philippinesGeo.Latitude != 10.7748 {
		t.Fatalf("Philippine scene Pavia resolved to %+v, want Pavia, Iloilo, Philippines", philippinesGeo)
	}
	for _, call := range geocoder.calls {
		if call.Query == "Pavia" && call.Context.CountryCode == "it" && call.Context.Region != "" {
			t.Fatalf("Italian Pavia lookup inherited unexpected region context: %+v", call)
		}
	}
}

func TestEnrichOmitsConflictingCachedCityPinsWithoutCountryEvidence(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{
		grounded("Pavia", 10.7748057, 122.5419293, "city", "Philippines", "ph"),
		grounded("Milano", 45.4642, 9.19, "city", "Italia", "it"),
	}}
	geocoder := &stalePaviaGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it"); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if annotation.PrimaryEntities[0].Geo != nil || annotation.PrimaryEntities[1].Geo != nil {
		t.Fatalf("conflicting city countries must not leave a guessed map pin: %+v", annotation.PrimaryEntities)
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("provider/cache order must not resolve an ambiguous scene: %+v", geocoder.calls)
	}
}

type explicitContextGeocoder struct {
	calls []capabilitygeocoding.Request
}

func (g *explicitContextGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	switch req.Query {
	case "New York City":
		return capabilitygeocoding.Result{
			Latitude: 40.7128, Longitude: -74.0060, Scope: "city",
			Country: "United States", CountryCode: "us", AdminRegion: "New York",
		}, nil
	case "United States":
		return capabilitygeocoding.Result{
			Latitude: 39.8283, Longitude: -98.5795, Scope: "country",
			Country: "United States", CountryCode: "us",
		}, nil
	case "Brooklyn":
		if req.Context.CountryCode == "us" && req.Context.Region == "New York" {
			return capabilitygeocoding.Result{
				Latitude: 40.6782, Longitude: -73.9442, Scope: "city",
				Country: "United States", CountryCode: "us", AdminRegion: "New York",
			}, nil
		}
		return capabilitygeocoding.Result{
			Latitude: 41.439754, Longitude: -81.740556, Scope: "city",
			Country: "United States", CountryCode: "us", AdminRegion: "Ohio",
		}, nil
	case "Nevada":
		if req.Context.CountryCode == "us" {
			return capabilitygeocoding.Result{
				Latitude: 39.5, Longitude: -116.9, Scope: "region",
				Country: "United States", CountryCode: "us", AdminRegion: "Nevada",
			}, nil
		}
		return capabilitygeocoding.Result{
			Latitude: 37.0410583, Longitude: -3.0399539, Scope: "region",
			Country: "Spain", CountryCode: "es", AdminRegion: "Andalusia",
		}, nil
	default:
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}
}

func TestEnrichReplacesPreGeocodedHomonymWhenExplicitContextConflicts(t *testing.T) {
	tests := []struct {
		name, place, text, wrongCountry, wrongCode, wrongRegion string
		wantCountry, wantCode, wantRegion                       string
		wantLongitude                                           float64
	}{
		{
			name: "Brooklyn follows New York City", place: "Brooklyn",
			text:         "These milestones provide a documented path from Brooklyn, New York City, through Tryon.",
			wrongCountry: "United States", wrongCode: "us", wrongRegion: "Ohio",
			wantCountry: "United States", wantCode: "us", wantRegion: "New York", wantLongitude: -73.9442,
		},
		{
			name: "Nevada follows United States", place: "Nevada",
			text:         "The athletic commission in Nevada, United States, revoked his license.",
			wrongCountry: "Spain", wrongCode: "es", wrongRegion: "Andalusia",
			wantCountry: "United States", wantCode: "us", wantRegion: "Nevada", wantLongitude: -116.9,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := place(tt.place)
			entity.Geo = &scriptpkg.GeoCoordinate{
				Latitude: 37.0410583, Longitude: -3.0399539,
				Scope: "region", Country: tt.wrongCountry, CountryCode: tt.wrongCode, AdminRegion: tt.wrongRegion,
			}
			annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{entity}}
			geocoder := &explicitContextGeocoder{}
			if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "en", Options{SceneTexts: map[int]string{0: tt.text}}); err != nil {
				t.Fatalf("Enrich: %v", err)
			}
			geo := annotation.PrimaryEntities[0].Geo
			if geo == nil || geo.Country != tt.wantCountry || geo.CountryCode != tt.wantCode || geo.AdminRegion != tt.wantRegion || geo.Longitude != tt.wantLongitude {
				t.Fatalf("%s geocode = %+v, want country=%q code=%q region=%q longitude=%v", tt.place, geo, tt.wantCountry, tt.wantCode, tt.wantRegion, tt.wantLongitude)
			}
			foundContextualLookup := false
			for _, call := range geocoder.calls {
				if call.Query == tt.place && call.Context.CountryCode == tt.wantCode {
					foundContextualLookup = true
				}
			}
			if !foundContextualLookup {
				t.Fatalf("%s was not retried with grounded context: %+v", tt.place, geocoder.calls)
			}
		})
	}
}

func TestEnrichUsesExplicitFollowingPlaceToDisambiguateBrooklyn(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Brooklyn")}}
	geocoder := &explicitContextGeocoder{}
	texts := map[int]string{0: "From the streets of Brooklyn, a raw intensity began to take hold."}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "en", Options{
		SceneTexts: texts, DocumentText: "Mike Tyson was born in Brooklyn, New York City, in 1966.",
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	geo := annotation.PrimaryEntities[0].Geo
	if geo == nil || geo.AdminRegion != "New York" || geo.Longitude != -73.9442 {
		t.Fatalf("Brooklyn geocode = %+v, want Brooklyn, New York", geo)
	}
	if len(geocoder.calls) < 2 || geocoder.calls[0].Query != "New York City" || geocoder.calls[1].Query != "Brooklyn" || geocoder.calls[1].Context.Region != "New York" {
		t.Fatalf("geocoder calls = %+v, want New York City context before contextual Brooklyn lookup", geocoder.calls)
	}
}

func TestExplicitFollowingPlaceNameSkipsEarlierPossessiveMention(t *testing.T) {
	text := "Nevada’s commission revoked his license. On July 9, Nevada, United States, took action."
	if got := explicitFollowingPlaceName(text, "Nevada"); got != "United States" {
		t.Fatalf("explicitFollowingPlaceName = %q, want United States after skipping possessive mention", got)
	}
}

type cairoContextGeocoder struct{ calls []capabilitygeocoding.Request }

func (g *cairoContextGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	switch req.Query {
	case "Egitto":
		return capabilitygeocoding.Result{Latitude: 26.8206, Longitude: 30.8025, Scope: "country", Country: "Egypt", CountryCode: "eg"}, nil
	case "Il Cairo", "Cairo":
		if req.Context.CountryCode == "eg" {
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
		// Reproduce the provider's unconstrained homonym selection.
		return capabilitygeocoding.Result{Latitude: 37.0058, Longitude: -89.1772, Scope: "city", Country: "United States", CountryCode: "us", AdminRegion: "Illinois"}, nil
	case "Il Cairo, Egypt", "Cairo, Egypt", "Cairo, Egitto":
		if req.Context.CountryCode == "eg" {
			return capabilitygeocoding.Result{Latitude: 30.0444, Longitude: 31.2357, Scope: "city", Country: "Egypt", CountryCode: "eg"}, nil
		}
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	default:
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}
}

func TestEnrichUsesLocativeCountryPhraseToDisambiguateCairo(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Il Cairo")}}
	geocoder := &cairoContextGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it", Options{
		SceneTexts: map[int]string{0: "Il Cairo, in Egitto, si trova nel nordest dell Africa."},
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	geo := annotation.PrimaryEntities[0].Geo
	if geo == nil || geo.CountryCode != "eg" || geo.Latitude != 30.0444 {
		t.Fatalf("Cairo geocode = %+v, want Cairo, Egypt", geo)
	}
	if len(geocoder.calls) < 3 || geocoder.calls[0].Query != "Egitto" || geocoder.calls[1].Query != "Il Cairo" ||
		geocoder.calls[1].Context.CountryCode != "eg" || geocoder.calls[2].Query != "Il Cairo, Egypt" ||
		geocoder.calls[2].Context.CountryCode != "eg" {
		t.Fatalf("geocoder calls = %+v, want Egypt context then country-constrained qualified Cairo fallback", geocoder.calls)
	}
}

func TestEnrichUsesDocumentContextWhenNarrationOmitsIt(t *testing.T) {
	entity := place("Nevada")
	entity.Geo = &scriptpkg.GeoCoordinate{
		Latitude: 37.0410583, Longitude: -3.0399539,
		Scope: "region", Country: "Spain", CountryCode: "es", AdminRegion: "Andalusia",
	}
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{entity}}
	geocoder := &explicitContextGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "en", Options{
		SceneTexts:   map[int]string{0: "The commission in Nevada, Spain, revoked the boxer's license."},
		DocumentText: "Nevada’s commission acted. On July 9, Nevada, United States, revoked Tyson’s license.",
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	geo := annotation.PrimaryEntities[0].Geo
	if geo == nil || geo.CountryCode != "us" || geo.Longitude != -116.9 {
		t.Fatalf("Nevada geocode = %+v, want Nevada, United States", geo)
	}
}

func TestEnrichGroundedNameUsesDocumentContextWhenAnnotationOmitsPlace(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{
		{CanonicalName: "Mike Tyson", Text: "Mike Tyson", Type: "PERSON"},
		{CanonicalName: "Nevada athletic commission", Text: "Nevada athletic commission", Type: "ORG"},
	}}
	geocoder := &explicitContextGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "en", Options{
		SceneTexts:   map[int]string{0: "Nevada athletic commission revoked Tyson’s license after the rematch."},
		DocumentText: "Nevada’s athletic commission acted. On July 9, Nevada, United States, revoked Tyson’s license.",
		MapsOnly:     true,
	}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	nevada := groundedPlaceEntity(annotation, "Nevada")
	if nevada == nil || nevada.Geo == nil || nevada.Geo.CountryCode != "us" || nevada.Geo.Longitude != -116.9 {
		t.Fatalf("Nevada annotation = %+v, want grounded Nevada, United States", nevada)
	}
	foundContextLookup, foundContextualLookup := false, false
	for _, call := range geocoder.calls {
		if call.Query == "United States" {
			foundContextLookup = true
			if call.Level != "" {
				t.Errorf("context lookup level = %q, want empty to allow a country result", call.Level)
			}
		}
		if call.Query == "Nevada" && call.Context.CountryCode == "us" {
			foundContextualLookup = true
		}
	}
	if !foundContextLookup {
		t.Fatalf("explicit United States context was not geocoded: %+v", geocoder.calls)
	}
	if !foundContextualLookup {
		t.Fatalf("Nevada was not looked up with the grounded United States frame: %+v", geocoder.calls)
	}
}

func TestSceneCountryCodesCountsDistinctGroundedCountries(t *testing.T) {
	annotation := &scriptpkg.SceneAnnotations{
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			grounded("Roma", 41.89, 12.48, "city", "Italia", "it"),
			grounded("Parigi", 48.85, 2.34, "city", "Francia", "fr"),
			grounded("Italia", 42.63, 12.67, "country", "Italia", "it"),
			place("Torino"),
		},
	}
	if codes := sceneCountryCodes(annotation); len(codes) != 2 {
		t.Fatalf("sceneCountryCodes = %v, want it,fr", codes)
	}
}

func groundedPlaceEntity(annotation *scriptpkg.SceneAnnotations, name string) *scriptpkg.AnnotatedEntity {
	if annotation == nil || strings.TrimSpace(name) == "" {
		return nil
	}
	for _, group := range [][]scriptpkg.AnnotatedEntity{annotation.PrimaryEntities, annotation.SecondaryEntities} {
		for i := range group {
			if isPlaceEntityType(group[i].Type) && strings.EqualFold(strings.TrimSpace(group[i].CanonicalName), strings.TrimSpace(name)) {
				return &group[i]
			}
		}
	}
	return nil
}
