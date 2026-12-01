package geography

import (
	"context"
	"strings"
	"testing"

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
