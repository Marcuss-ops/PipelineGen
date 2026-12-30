package scriptgeneration

import (
	"context"
	"errors"
	"strings"
	"testing"

	geography "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/geography"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type recordingGeocoder struct {
	requests []capabilitygeocoding.Request
	result   capabilitygeocoding.Result
	err      error
}

func (g *recordingGeocoder) Geocode(_ context.Context, request capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.requests = append(g.requests, request)
	return g.result, g.err
}

func TestGeocodePlaceAnnotationsOnlyLooksUpPlacesAndDeduplicates(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{
		Latitude: 29.9511, Longitude: -90.0715, DisplayName: "New Orleans, Louisiana, United States",
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{
		1: {
			Version: 1, Language: "en", Status: "completed",
			PrimaryEntities: []scriptpkg.AnnotatedEntity{
				{CanonicalName: "New Orleans", Type: "GPE"},
				{CanonicalName: "New Orleans", Type: "LOCATION"},
				{CanonicalName: "Jane Doe", Type: "PERSON"},
			},
			SecondaryEntities: []scriptpkg.AnnotatedEntity{
				{CanonicalName: "New Orleans", Type: "GPE"},
				{CanonicalName: "economic growth", Type: "CONCEPT"},
			},
		},
		0: {
			Version: 1, Language: "en", Status: "completed",
			PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Houston", Type: "LOCATION"}},
		},
	}

	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 2 {
		t.Fatalf("geocoder calls = %d, want unique place names only (Houston, New Orleans)", len(geocoder.requests))
	}
	if geocoder.requests[0].Query != "Houston" || geocoder.requests[1].Query != "New Orleans" {
		t.Fatalf("requests are not in stable scene/entity order: %+v", geocoder.requests)
	}
	for _, annotation := range annotations {
		for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
			if isPlaceEntityType(entity.Type) {
				if entity.Geo == nil || entity.Geo.Latitude != 29.9511 || entity.Geo.Longitude != -90.0715 {
					t.Errorf("place %q was not enriched from the geocoder: %+v", entity.CanonicalName, entity.Geo)
				}
			} else if entity.Geo != nil {
				t.Errorf("non-place %q unexpectedly received coordinates: %+v", entity.CanonicalName, entity.Geo)
			}
		}
	}
}

// contextRecordingGeocoder answers each lookup from its (query, context) and
// records every request, so tests can prove which grounded context reached the
// provider.
type contextRecordingGeocoder struct {
	requests []capabilitygeocoding.Request
	answer   func(capabilitygeocoding.Request) (capabilitygeocoding.Result, error)
}

func (g *contextRecordingGeocoder) Geocode(_ context.Context, request capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.requests = append(g.requests, request)
	return g.answer(request)
}

// TestGeocodePlaceAnnotationsUsesGroundedSceneContext proves the scene's own
// already-grounded places become the lookup context (never invented): the
// homonymous city is asked under the country the scene already certified.
func TestGeocodePlaceAnnotationsUsesGroundedSceneContext(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		if req.Query == "Paris" {
			return capabilitygeocoding.Result{Latitude: 48.8566, Longitude: 2.3522, Scope: "city", DisplayName: "Paris, France"}, nil
		}
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{
		0: {
			Version: 1, Language: "fr", Status: "completed",
			PrimaryEntities: []scriptpkg.AnnotatedEntity{
				{CanonicalName: "Paris", Type: "GPE"},
				{CanonicalName: "France", Type: "GPE", Geo: &scriptpkg.GeoCoordinate{Latitude: 46.2276, Longitude: 2.2137, Scope: "country"}},
			},
		},
	}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "fr"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 {
		t.Fatalf("geocoder calls = %d, want 1 (Paris only): %+v", len(geocoder.requests), geocoder.requests)
	}
	if got := geocoder.requests[0].Context.Country; got != "France" {
		t.Fatalf("lookup context country = %q, want the scene's grounded France", got)
	}
}

// TestGeocodePlaceAnnotationsAdoptsCountryCodeFromResolvedCity pins the
// end-to-end fix for "La Toscana": the city resolved first contributes its
// provider country code, the region is normalized to "Toscana" and the lookup
// carries Italy as grounded context.
func TestGeocodePlaceAnnotationsAdoptsCountryCodeFromResolvedCity(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		switch req.Query {
		case "Milano":
			return capabilitygeocoding.Result{
				Latitude: 45.4641943, Longitude: 9.1896346, Scope: "city",
				DisplayName: "Milano, Italia", Country: "Italia", CountryCode: "it",
			}, nil
		case "Toscana":
			if req.Context.CountryCode == "it" {
				return capabilitygeocoding.Result{
					Latitude: 43.4586541, Longitude: 11.1389204, Scope: "region",
					DisplayName: "Toscana, Italia", Country: "Italia", CountryCode: "it",
				}, nil
			}
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Milano", Type: "GPE"},
			{CanonicalName: "La Toscana", Type: "LOCATION"},
		},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 2 {
		t.Fatalf("geocoder calls = %d, want 2: %+v", len(geocoder.requests), geocoder.requests)
	}
	second := geocoder.requests[1]
	if second.Query != "Toscana" || second.Context.CountryCode != "it" || second.Context.Country != "Italia" {
		t.Fatalf("region lookup context = query %q context %+v, want Toscana under Italia/it", second.Query, second.Context)
	}
	region := annotations[0].PrimaryEntities[1].Geo
	if region == nil || region.Scope != "region" || region.CountryCode != "it" || region.Latitude != 43.4586541 {
		t.Fatalf("region was not grounded in Italy: %+v", region)
	}
}

func TestGeocodePlaceAnnotationsAdoptsAdministrativeRegionFromCity(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		switch req.Query {
		case "Indianapolis":
			return capabilitygeocoding.Result{Latitude: 39.7683, Longitude: -86.1584, Scope: "city", Country: "United States", CountryCode: "us", AdminRegion: "Indiana"}, nil
		case "Canterbury":
			if req.Context.Region != "Indiana" {
				return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
			}
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "en", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Indianapolis", Type: "GPE"},
			{CanonicalName: "Canterbury", Type: "GPE"},
		},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) < 2 {
		t.Fatalf("Canterbury lookup did not inherit grounded state context: %+v", geocoder.requests)
	}
	for _, req := range geocoder.requests[1:] {
		if !strings.HasPrefix(req.Query, "Canterbury") || req.Context.Region != "Indiana" {
			t.Fatalf("Canterbury lookup did not inherit grounded state context: %+v", geocoder.requests)
		}
	}
}

func TestMapGeocodingRejectsPersonSurnameGroundedInAnotherScene(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{Latitude: 38.8951, Longitude: -77.0364, Scope: "city", Country: "United States", CountryCode: "us"}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{
		0: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Desiree Washington", Type: "PERSON"}}},
		1: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Washington", Type: "GPE"}}},
	}
	err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en", geocodeOptions{
		MapsOnly:   true,
		SceneTexts: map[int]string{1: "Washington files a complaint in Indianapolis."},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range geocoder.requests {
		if req.Query == "Washington" {
			t.Fatalf("a person's surname was geocoded as a map candidate: requests=%+v", geocoder.requests)
		}
	}
	if annotations[1].PrimaryEntities[0].Geo != nil {
		t.Fatalf("a person's surname became a map candidate across scenes: requests=%+v entity=%+v", geocoder.requests, annotations[1].PrimaryEntities[0])
	}
}

func TestGeocodePlaceAnnotationsRetriesCityAfterCountryContextAppears(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		switch req.Query {
		case "Lisbona":
			if req.Context.Country == "Portogallo" {
				return capabilitygeocoding.Result{Latitude: 38.7223, Longitude: -9.1393, Scope: "city", DisplayName: "Lisboa, Portugal"}, nil
			}
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		case "Portogallo":
			return capabilitygeocoding.Result{Latitude: 39.6622, Longitude: -8.1354, Scope: "country", DisplayName: "Portugal"}, nil
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Lisbona", Type: "GPE"},
			{CanonicalName: "Portogallo", Type: "GPE"},
		},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it"); err != nil {
		t.Fatal(err)
	}
	city := annotations[0].PrimaryEntities[0].Geo
	if city == nil || city.Latitude != 38.7223 || city.Longitude != -9.1393 {
		t.Fatalf("city was not retried under the grounded country context: %+v", city)
	}
	if len(geocoder.requests) != 3 || geocoder.requests[0].Context.Country != "" || geocoder.requests[2].Context.Country != "Portogallo" {
		t.Fatalf("lookup sequence did not retry the city after grounding country context: %+v", geocoder.requests)
	}
}

func TestGeocodePlaceAnnotationsSkipsItalianGenericPaese(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		if req.Query == "Coimbra" {
			return capabilitygeocoding.Result{Latitude: 40.2033, Longitude: -8.4103, DisplayName: "Coimbra, Portugal", Scope: "city"}, nil
		}
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Paese", Type: "LOCATION", Geo: &scriptpkg.GeoCoordinate{
			Latitude: 45.6999302, Longitude: 12.1491918, DisplayName: "Paese, Treviso, Italia", Scope: "city",
		}}},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it", geocodeOptions{
		SceneTexts: map[int]string{0: "Ci spostiamo verso Coimbra, nel centro del Paese."}, MapsOnly: true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 || geocoder.requests[0].Query != "Coimbra" || annotations[0].PrimaryEntities[0].Geo != nil {
		t.Fatalf("generic noun produced a homonymous map instead of recovering Coimbra: requests=%+v geo=%+v", geocoder.requests, annotations[0].PrimaryEntities[0].Geo)
	}
	if len(annotations[0].PrimaryEntities) < 2 || annotations[0].PrimaryEntities[1].CanonicalName != "Coimbra" || annotations[0].PrimaryEntities[1].Geo == nil || annotations[0].PrimaryEntities[1].Geo.Latitude != 40.2033 {
		t.Fatalf("grounded city candidate was not recovered: %+v", annotations[0].PrimaryEntities)
	}
}

func TestMapOnlyGeocodingUsesGroundedCountryForCity(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		if req.Query == "Lisbona" && req.Context.Country == "Portogallo" {
			return capabilitygeocoding.Result{Latitude: 38.7223, Longitude: -9.1393, DisplayName: "Lisboa, Portugal", Scope: "city"}, nil
		}
		return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Lisbona", Type: "GPE"},
			{CanonicalName: "Portogallo", Type: "GPE", Geo: &scriptpkg.GeoCoordinate{Latitude: 39.66, Longitude: -8.13, Scope: "country"}},
		},
	}}
	err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it", geocodeOptions{
		SceneTexts: map[int]string{0: "Il viaggio comincia a Lisbona, in Portogallo."}, MapsOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	city := annotations[0].PrimaryEntities[0].Geo
	if city == nil || city.Latitude != 38.7223 || city.Longitude != -9.1393 {
		t.Fatalf("map-only request did not resolve the grounded city under its country: %+v", city)
	}
}

func TestMapOnlyGeocodingRecoversCityOmittedByEntityExtractor(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{
		Latitude: 40.2033, Longitude: -8.4103, DisplayName: "Coimbra, Portugal", Scope: "city",
	}}
	annotation := &scriptpkg.SceneAnnotations{Version: 1, Language: "it", Status: "completed"}
	var geoContext capabilitygeocoding.Context
	if err := geography.GeocodeGroundedPlaceNames(context.Background(), geocoder, map[string]capabilitygeocoding.Result{},
		annotation, "Ci spostiamo verso Coimbra, nel centro del Paese.", "it", 0, &geoContext); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 || geocoder.requests[0].Query != "Coimbra" {
		t.Fatalf("map-only candidate recovery requests=%+v, want only Coimbra", geocoder.requests)
	}
	if len(annotation.PrimaryEntities) != 1 || annotation.PrimaryEntities[0].CanonicalName != "Coimbra" || annotation.PrimaryEntities[0].Geo == nil || annotation.PrimaryEntities[0].Geo.Latitude != 40.2033 {
		t.Fatalf("grounded Coimbra was not recovered without the generic Paese false positive: %+v", annotation.PrimaryEntities)
	}
}

// TestGeocodePlaceAnnotationsSeparatesContextsAcrossScenes proves one name
// under two different grounded contexts is two lookups, not one shared cached
// answer: each scene resolves its own locality.
func TestGeocodePlaceAnnotationsSeparatesContextsAcrossScenes(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		switch req.Context.Country {
		case "France":
			return capabilitygeocoding.Result{Latitude: 48.8566, Longitude: 2.3522, Scope: "city", DisplayName: "Paris, France"}, nil
		case "United States":
			return capabilitygeocoding.Result{Latitude: 33.6617, Longitude: -95.5555, Scope: "city", DisplayName: "Paris, Texas"}, nil
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{
		0: {
			Version: 1, Language: "en", Status: "completed",
			PrimaryEntities: []scriptpkg.AnnotatedEntity{
				{CanonicalName: "Paris", Type: "GPE"},
				{CanonicalName: "France", Type: "GPE", Geo: &scriptpkg.GeoCoordinate{Latitude: 46.2276, Longitude: 2.2137, Scope: "country"}},
			},
		},
		1: {
			Version: 1, Language: "en", Status: "completed",
			PrimaryEntities: []scriptpkg.AnnotatedEntity{
				{CanonicalName: "Paris", Type: "GPE"},
				{CanonicalName: "United States", Type: "GPE", Geo: &scriptpkg.GeoCoordinate{Latitude: 37.0902, Longitude: -95.7129, Scope: "country"}},
			},
		},
	}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 2 {
		t.Fatalf("geocoder calls = %d, want one per context: %+v", len(geocoder.requests), geocoder.requests)
	}
	fr := annotations[0].PrimaryEntities[0].Geo
	us := annotations[1].PrimaryEntities[0].Geo
	if fr == nil || us == nil || fr.Latitude == us.Latitude {
		t.Fatalf("one shared answer served two contexts: fr=%+v us=%+v", fr, us)
	}
}

func TestRunVidRushJoinAndPrepareSkipsGeocoderWhenPolicyDisabled(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{Latitude: 0, Longitude: 0}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotation := &scriptpkg.SceneAnnotations{
		Version: 1, Language: "en", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Paris", Type: "GPE"}},
	}
	prepared, err := runner.runVidRushJoinAndPrepare(context.Background(), "run-disabled", GenerateRequest{}, []sceneTextSnapshot{{
		ID: "scene-0", Index: 0, Text: "Paris is mentioned here.", Annotations: annotation,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 0 {
		t.Fatalf("disabled provider policy issued %d geocoding requests", len(geocoder.requests))
	}
	if got := prepared.annotations[0].PrimaryEntities[0].Geo; got != nil {
		t.Fatalf("disabled provider policy enriched coordinates: %+v", got)
	}
	if annotation.PrimaryEntities[0].Geo != nil {
		t.Fatalf("prepare branch mutated the shared source annotation: %+v", annotation.PrimaryEntities[0].Geo)
	}
}

func TestRunVidRushJoinAndPrepareGeocodesOnlyOnExplicitEnable(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{Latitude: 48.8566, Longitude: 2.3522}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotation := &scriptpkg.SceneAnnotations{
		Version: 1, Language: "en", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Paris", Type: "GPE"}},
	}
	request := GenerateRequest{}
	request.MediaPlan.ProviderPolicy.Geocoding = mediadomain.MediaToggleEnabled
	prepared, err := runner.runVidRushJoinAndPrepare(context.Background(), "run-enabled", request, []sceneTextSnapshot{{
		ID: "scene-0", Index: 0, Text: "Paris is mentioned here.", Annotations: annotation,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 || geocoder.requests[0].Query != "Paris" {
		t.Fatalf("explicit geocoding policy requests = %+v", geocoder.requests)
	}
	if got := prepared.annotations[0].PrimaryEntities[0].Geo; got == nil || got.Latitude != 48.8566 || got.Longitude != 2.3522 {
		t.Fatalf("explicit geocoding policy did not project coordinates: %+v", got)
	}
	if annotation.PrimaryEntities[0].Geo != nil {
		t.Fatalf("prepare branch mutated the shared source annotation: %+v", annotation.PrimaryEntities[0].Geo)
	}
}

func TestRequestedMapCountGeocodesGroundedPlaceNames(t *testing.T) {
	lexicon, err := linguistics.NewProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := linguistics.SetDefaultProfiles(lexicon); err != nil {
		t.Fatal(err)
	}
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{
		Latitude: 45.184, Longitude: 8.997, DisplayName: "Pavia, Lombardy, Italy", Scope: "city",
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	request := GenerateRequest{SourceLanguage: "it", AnimationCounts: map[string]int{"maps": 5}}
	request.MediaPlan.ProviderPolicy.Geocoding = mediadomain.MediaToggleEnabled
	annotation := &scriptpkg.SceneAnnotations{Version: 1, Language: "it", Status: "completed"}
	prepared, err := runner.runVidRushJoinAndPrepare(context.Background(), "run-map-count", request, []sceneTextSnapshot{{
		ID: "scene-pavia", Index: 0, Text: "Il racconto si apre a Pavia.", Annotations: annotation,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 || geocoder.requests[0].Query != "Pavia" {
		t.Fatalf("requested maps did not geocode the exact spoken place: %+v", geocoder.requests)
	}
	places := 0
	for _, entity := range prepared.annotations[0].PrimaryEntities {
		if isPlaceEntityType(entity.Type) && entity.Geo != nil {
			places++
		}
	}
	if places != 1 {
		t.Fatalf("grounded map places = %d, want one validated city candidate: %+v", places, prepared.annotations[0].PrimaryEntities)
	}
}

func TestGroundedMapFallbackIgnoresSentenceAdverbsAndUppercaseOrganizations(t *testing.T) {
	lexicon, err := linguistics.NewProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := linguistics.SetDefaultProfiles(lexicon); err != nil {
		t.Fatal(err)
	}
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{
		Latitude: 45.184, Longitude: 8.997, DisplayName: "homonymous locality", Scope: "city",
	}}
	annotation := &scriptpkg.SceneAnnotations{Version: 1, Language: "it", Status: "completed"}
	var noContext capabilitygeocoding.Context
	if err := geography.GeocodeGroundedPlaceNames(context.Background(), geocoder, map[string]capabilitygeocoding.Result{},
		annotation, "Infine, ANSA pubblica un aggiornamento.", "it", 0, &noContext); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 0 || len(annotation.PrimaryEntities) != 0 {
		t.Fatalf("prose and uppercase organization became map places: requests=%+v entities=%+v", geocoder.requests, annotation.PrimaryEntities)
	}
}

// TestIgnoredMapCandidateRejectsArticlePrefixedInstitutions certifies that a
// courthouse is not a map stop just because the article is attached to it.
// The exact-word set already lists "cassazione"/"corte"; the multi-word
// candidate must still resolve to that set instead of reaching Nominatim.
func TestIgnoredMapCandidateRejectsArticlePrefixedInstitutions(t *testing.T) {
	registry, err := linguistics.NewProfiles()
	if err != nil {
		t.Fatalf("load canonical lexicon: %v", err)
	}
	exclusions, err := geography.MapCandidateExclusionsFor(registry, "it")
	if err != nil {
		t.Fatalf("resolve Italian map candidate exclusions: %v", err)
	}
	for _, candidate := range []string{
		"La Cassazione", "La Corte", "Suprema Corte", "La Procura", "Il Tribunale",
	} {
		if !geography.IgnoredMapCandidate(exclusions, candidate, "it") {
			t.Errorf("institution %q must not be a map candidate", candidate)
		}
	}
	for _, candidate := range []string{"Garlasco", "Pavia", "La Spezia", "L'Aquila"} {
		if geography.IgnoredMapCandidate(exclusions, candidate, "it") {
			t.Errorf("a real place %q must remain a map candidate", candidate)
		}
	}
}

// The map gate is data, not code: the words must come out of the Rust
// language sources through the generated profile, so a curator can change an
// exclusion without touching Go.
func TestMapCandidateExclusionsComeFromTheRustLanguageSources(t *testing.T) {
	registry, err := linguistics.NewProfiles()
	if err != nil {
		t.Fatalf("load canonical lexicon: %v", err)
	}
	exclusions, err := geography.MapCandidateExclusionsFor(registry, "it")
	if err != nil {
		t.Fatalf("resolve Italian map candidate exclusions: %v", err)
	}
	for _, word := range []string{"infine", "dunque", "inoltre", "questo", "cio"} {
		if _, ok := exclusions.Words[word]; !ok {
			t.Errorf("Italian map blocklist is missing %q", word)
		}
	}
	for _, token := range []string{"corte", "cassazione", "procura", "tribunale", "stasi", "sempio", "poggi", "alberto", "andrea", "chiara"} {
		if _, ok := exclusions.Tokens[token]; !ok {
			t.Errorf("Italian map token blocklist is missing %q", token)
		}
	}
	if _, ok := exclusions.Words["pavia"]; ok {
		t.Fatal("a real place must not be part of the blocklist")
	}
	if _, ok := exclusions.Tokens["pavia"]; ok {
		t.Fatal("a real place must not be part of the token blocklist")
	}
}

func TestMapPlaceCandidateIgnoredWordsUsesConfiguredLexicon(t *testing.T) {
	registry, err := linguistics.NewProfiles()
	if err != nil {
		t.Fatalf("load canonical lexicon: %v", err)
	}
	ignored, err := geography.MapPlaceCandidateIgnoredWords(registry, "en")
	if err != nil {
		t.Fatalf("resolve English map candidate exclusions: %v", err)
	}
	for _, word := range []string{"a", "an", "the", "this", "from", "our", "we", "it", "as", "and", "but", "journey", "tracing", "continuing"} {
		if _, ok := ignored[word]; !ok {
			t.Errorf("canonical English entity blocklist does not exclude %q", word)
		}
	}
	if _, err := geography.MapPlaceCandidateIgnoredWords(registry, "missing-language"); err == nil {
		t.Fatal("unconfigured language must fail closed rather than invent a stopword set")
	}
	if _, err := geography.MapPlaceCandidateIgnoredWords(nil, "en"); err == nil {
		t.Fatal("missing lexicon registry must fail closed")
	}
}

func TestMapGeocodingSkipsItalianDiscourseWordsMisclassifiedAsPlaces(t *testing.T) {
	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{
		Latitude: 45.184, Longitude: 9.158, DisplayName: "Pavia, Italy", Scope: "city",
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotation := &scriptpkg.SceneAnnotations{
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Tale", Type: "LOCATION"},
			{CanonicalName: "Ciò", Type: "LOCATION"},
			{CanonicalName: "Egli", Type: "LOCATION"},
			{CanonicalName: "Essa", Type: "LOCATION"},
			{CanonicalName: "Secondo", Type: "LOCATION"},
			{CanonicalName: "Solo", Type: "LOCATION"},
			{CanonicalName: "Usare", Type: "LOCATION"},
			{CanonicalName: "Durante", Type: "LOCATION"},
			{CanonicalName: "Stasi", Type: "LOCATION"},
			{CanonicalName: "Sempio", Type: "LOCATION"},
			{CanonicalName: "Pavia", Type: "GPE"},
		},
	}
	err := runner.geocodePlaceAnnotations(context.Background(), map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it", geocodeOptions{
		SceneTexts: map[int]string{0: "Tale è la procedura; ciò avviene; egli è indagato; essa parla secondo gli atti, usare con cautela durante il processo, solo Alberto Stasi e Andrea Sempio a Pavia."},
		MapsOnly:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 1 || geocoder.requests[0].Query != "Pavia" {
		t.Fatalf("map geocoder requests = %+v, want only the grounded city Pavia", geocoder.requests)
	}
	for _, entity := range annotation.PrimaryEntities[:10] {
		if entity.Geo != nil {
			t.Errorf("Italian discourse word %q unexpectedly received map coordinates: %+v", entity.CanonicalName, entity.Geo)
		}
	}
}

// TestCountryLookupsIgnorePreviousCountryContext is the regression for the
// map-c payload: Italia grounded first, then Francia was queried with
// country=Italia and returned no result; Svizzera inherited Germania and
// resolved to a German park. A country is the frame, not a namesake, so every
// country lookup must reach the provider without a previous country filter.
func TestCountryLookupsIgnorePreviousCountryContext(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		if !req.Context.IsZero() {
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
		switch req.Query {
		case "Italia":
			return capabilitygeocoding.Result{Latitude: 42.6384, Longitude: 12.6743, Scope: "country", Country: "Italia", CountryCode: "it"}, nil
		case "Francia":
			return capabilitygeocoding.Result{Latitude: 46.2276, Longitude: 2.2137, Scope: "country", Country: "France", CountryCode: "fr"}, nil
		case "Germania":
			return capabilitygeocoding.Result{Latitude: 51.1638, Longitude: 10.4478, Scope: "country", Country: "Deutschland", CountryCode: "de"}, nil
		case "Svizzera":
			return capabilitygeocoding.Result{Latitude: 46.8182, Longitude: 8.2275, Scope: "country", Country: "Schweiz", CountryCode: "ch"}, nil
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Italia", Type: "GPE"},
			{CanonicalName: "Francia", Type: "GPE"},
			{CanonicalName: "Germania", Type: "GPE"},
			{CanonicalName: "Svizzera", Type: "GPE"},
		},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 4 {
		t.Fatalf("geocoder calls = %d, want one per country: %+v", len(geocoder.requests), geocoder.requests)
	}
	for _, request := range geocoder.requests {
		if !request.Context.IsZero() {
			t.Fatalf("country %q inherited a country context: %+v", request.Query, request.Context)
		}
	}
	for index, want := range []struct {
		name string
		code string
	}{
		{"Italia", "it"},
		{"Francia", "fr"},
		{"Germania", "de"},
		{"Svizzera", "ch"},
	} {
		geo := annotations[0].PrimaryEntities[index].Geo
		if geo == nil || geo.CountryCode != want.code {
			t.Fatalf("%s was not grounded as %s: %+v", want.name, want.code, geo)
		}
	}
}

// TestCountryContextRefreshesForFollowingCity proves the new country also
// becomes context for the finer names after it: Italia -> Francia -> Parigi
// must resolve Parigi under France, not Italia.
func TestCountryContextRefreshesForFollowingCity(t *testing.T) {
	geocoder := &contextRecordingGeocoder{answer: func(req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
		switch req.Query {
		case "Italia":
			return capabilitygeocoding.Result{Latitude: 42.6384, Longitude: 12.6743, Scope: "country", Country: "Italia", CountryCode: "it"}, nil
		case "Francia":
			if !req.Context.IsZero() {
				return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
			}
			return capabilitygeocoding.Result{Latitude: 46.2276, Longitude: 2.2137, Scope: "country", Country: "France", CountryCode: "fr"}, nil
		case "Parigi":
			if req.Context.Country != "France" || req.Context.CountryCode != "fr" {
				return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
			}
			return capabilitygeocoding.Result{Latitude: 48.8566, Longitude: 2.3522, Scope: "city", Country: "France", CountryCode: "fr"}, nil
		default:
			return capabilitygeocoding.Result{}, capabilitygeocoding.ErrNoResult
		}
	}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		Version: 1, Language: "it", Status: "completed",
		PrimaryEntities: []scriptpkg.AnnotatedEntity{
			{CanonicalName: "Italia", Type: "GPE"},
			{CanonicalName: "Francia", Type: "GPE"},
			{CanonicalName: "Parigi", Type: "GPE"},
		},
	}}
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "it"); err != nil {
		t.Fatal(err)
	}
	if len(geocoder.requests) != 3 {
		t.Fatalf("geocoder calls = %d, want Italia, Francia, Parigi: %+v", len(geocoder.requests), geocoder.requests)
	}
	parisLookup := geocoder.requests[2]
	if parisLookup.Query != "Parigi" || parisLookup.Context.Country != "France" || parisLookup.Context.CountryCode != "fr" {
		t.Fatalf("Parigi lookup = %+v, want France/fr", parisLookup)
	}
	geo := annotations[0].PrimaryEntities[2].Geo
	if geo == nil || geo.Latitude != 48.8566 || geo.CountryCode != "fr" {
		t.Fatalf("Parigi was not grounded under France: %+v", geo)
	}
}

func TestGeocodePlaceAnnotationsFailsClosedForMissingAdapterAndInvalidResult(t *testing.T) {
	annotations := map[int]*scriptpkg.SceneAnnotations{0: {
		PrimaryEntities: []scriptpkg.AnnotatedEntity{{CanonicalName: "Paris", Type: "GPE"}},
	}}
	if err := NewRunner(newInMemRunRepository(), nil, nil, nil).geocodePlaceAnnotations(context.Background(), annotations, "en"); err == nil {
		t.Fatal("enabled geocoding without an adapter must fail closed")
	}

	geocoder := &recordingGeocoder{result: capabilitygeocoding.Result{Latitude: 91, Longitude: 0}}
	runner := NewRunner(newInMemRunRepository(), nil, nil, nil)
	runner.SetPhraseAligner(testPhraseAligner{})
	runner.SetOverlayPlanCompiler(passthroughOverlayPlanCompiler{})
	runner.SetGeocoder(geocoder)
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en"); err == nil {
		t.Fatal("out-of-range provider coordinates must fail closed")
	}
	if annotations[0].PrimaryEntities[0].Geo != nil {
		t.Fatal("invalid coordinates must not be projected")
	}

	geocoder.err = errors.New("provider unavailable")
	if err := runner.geocodePlaceAnnotations(context.Background(), annotations, "en"); err == nil {
		t.Fatal("provider failure must fail closed when geocoding was explicitly enabled")
	}
}
