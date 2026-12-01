package geography

import (
	"context"
	"strings"
	"testing"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestNormalizeGeocodePlaceQueryStripsOnlyKnownItalianRegionArticles(t *testing.T) {
	cases := []struct {
		in, language, want string
	}{
		{"La Toscana", "it", "Toscana"},
		{"O Brasil", "pt", "Brasil"},
		{"O Porto", "pt", "O Porto"},
		{"La Lombardia", "it", "Lombardia"},
		{"Il Lazio", "it", "Lazio"},
		{"Le Marche", "it", "Marche"},
		{"L'Umbria", "it", "Umbria"},
		{"La Valle d'Aosta", "it", "Valle d'Aosta"},
		{"La Spezia", "it", "La Spezia"},
		{"L'Aquila", "it", "L'Aquila"},
		{"La Toscana", "en", "La Toscana"},
	}
	for _, tc := range cases {
		if got := normalizeGeocodePlaceQuery(tc.in, tc.language); got != tc.want {
			t.Fatalf("normalizeGeocodePlaceQuery(%q,%q) = %q, want %q", tc.in, tc.language, got, tc.want)
		}
	}
}

func TestFixedHallOfFameTitleFragmentIsNotAPlace(t *testing.T) {
	text := "Totti è entrato nella Hall of Fame giallorossa."
	start := strings.Index(text, "Hall")
	if !fixedNonPlaceFragment(text, start, start+len("Hall")) {
		t.Fatal("Hall from Hall of Fame was not recognized as a non-place fragment")
	}
	text = "La squadra gioca a Hall."
	start = strings.Index(text, "Hall")
	if fixedNonPlaceFragment(text, start, start+len("Hall")) {
		t.Fatal("standalone Hall was excluded")
	}
}

func TestSemanticGPEIsNotDroppedAsPartOfASCapitalizedName(t *testing.T) {
	installMapLevelLexicon(t)
	text := "Francesco Totti è legato all'AS Roma."
	roma := place("Roma")
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{roma}}
	geocoder := &levelRecordingGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it",
		Options{MapsOnly: true, SceneTexts: map[int]string{0: text}, MapLevel: "municipality"}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if annotation.PrimaryEntities[0].Geo == nil {
		t.Fatalf("semantic GPE Roma was not geocoded; provider calls=%+v", geocoder.calls)
	}
	StripPersonNameMapCandidates(annotation, text)
	if annotation.PrimaryEntities[0].Geo == nil {
		t.Fatal("semantic GPE Roma lost coordinates to the AS Roma name-fragment heuristic")
	}
	found := false
	for _, call := range geocoder.calls {
		if call.Query == "Roma" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Roma did not reach the geocoder: %+v", geocoder.calls)
	}
}

func TestWeakLocationFragmentStillLosesCoordinates(t *testing.T) {
	text := "Francesco Totti è legato all'AS Roma."
	location := scriptpkg.AnnotatedEntity{
		Type: "LOCATION", CanonicalName: "Roma",
		Geo: &scriptpkg.GeoCoordinate{Latitude: 41.8933, Longitude: 12.4829, Scope: "city"},
	}
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{location}}
	StripPersonNameMapCandidates(annotation, text)
	if annotation.PrimaryEntities[0].Geo != nil {
		t.Fatal("weak LOCATION fragment unexpectedly kept coordinates")
	}
}

func TestGroundedNameRecoveryRequiresSpatialCueAndSingleToken(t *testing.T) {
	installMapLevelLexicon(t)
	text := "Totti ha citato Passaparola, Le Iene e Grande Fratello Vip; poi si trasferì a Roma."
	annotation := &scriptpkg.SceneAnnotations{}
	geocoder := &levelRecordingGeocoder{}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, "", "it", "", 0, nil, nil, false); err != nil {
		t.Fatalf("grounded-name recovery: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Query != "Roma" {
		t.Fatalf("geocoder calls = %+v, want only the spatially cued city Roma", geocoder.calls)
	}
}

func TestItalianFootballClubAliasLaRomaIsNotGeocoded(t *testing.T) {
	installMapLevelLexicon(t)
	geocoder := &levelRecordingGeocoder{}
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("La Roma")}}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it",
		Options{MapsOnly: true, SceneTexts: map[int]string{0: "La Roma è una squadra amata dai tifosi."}, MapLevel: "municipality"}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("club alias reached geocoder: %+v", geocoder.calls)
	}
	if annotation.PrimaryEntities[0].Geo != nil {
		t.Fatalf("club alias received geographic coordinates: %+v", annotation.PrimaryEntities[0].Geo)
	}
}

func TestGroundedNameRecoveryInheritsLocativeCueAcrossPlaceCoordination(t *testing.T) {
	installMapLevelLexicon(t)
	text := "Il racconto parte tra Roma, Firenze e Milano."
	annotation := &scriptpkg.SceneAnnotations{}
	geocoder := &levelRecordingGeocoder{}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, "", "it", "municipality", 0, nil, nil, false); err != nil {
		t.Fatalf("grounded-name recovery: %v", err)
	}
	got := make(map[string]bool)
	for _, call := range geocoder.calls {
		got[call.Query] = true
	}
	for _, want := range []string{"Roma", "Firenze", "Milano"} {
		if !got[want] {
			t.Errorf("coordinated place %q did not inherit the locative cue; calls=%+v", want, geocoder.calls)
		}
	}
}

func TestGroundedNameRecoveryAllowsGeocoderToClassifyMultiwordPlace(t *testing.T) {
	installMapLevelLexicon(t)
	text := "New York apre il racconto di viaggio."
	annotation := &scriptpkg.SceneAnnotations{}
	geocoder := &levelRecordingGeocoder{}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, "", "it", "municipality", 0, nil, nil, true); err != nil {
		t.Fatalf("grounded-name recovery: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Query != "New York" {
		t.Fatalf("geocoder calls = %+v, want a candidate New York for geographic classification", geocoder.calls)
	}
}
