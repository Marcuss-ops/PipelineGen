package geography

import (
	"context"
	"strings"
	"testing"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type titleLookupGeocoder struct{ calls []capabilitygeocoding.Request }

func (g *titleLookupGeocoder) Geocode(_ context.Context, req capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, req)
	return capabilitygeocoding.Result{Latitude: -38.95, Longitude: -68.06, Scope: "city", Country: "Argentina", CountryCode: "ar"}, nil
}

func TestKnownProgrammeTitleProtectsOnlyItsOccurrence(t *testing.T) {
	text := "Nel 1996 entra nel percorso Uomini e donne. Uomini, invece, è il nome del borgo citato dopo."
	titleStart := strings.Index(text, "Uomini e donne")
	if !spanInsideKnownNonGeographicTitle(text, titleStart, titleStart+len("Uomini"), "it") {
		t.Fatal("Uomini title fragment was not recognized")
	}
	standaloneStart := strings.LastIndex(text, "Uomini")
	if spanInsideKnownNonGeographicTitle(text, standaloneStart, standaloneStart+len("Uomini"), "it") {
		t.Fatal("independent Uomini occurrence was incorrectly protected")
	}
	if !entityOccursOnlyWithinKnownNonGeographicTitle("Nel 1996 entra in Uomini e donne.", "Uomini", "it") {
		t.Fatal("annotation surface inside title should be protected")
	}
	if entityOccursOnlyWithinKnownNonGeographicTitle(text, "Uomini", "it") {
		t.Fatal("title annotation with an independent source occurrence should stay eligible")
	}
}

func TestEnrichSkipsPlaceAnnotationInsideProgrammeTitle(t *testing.T) {
	text := "Nel 1996 entra nel percorso Uomini e donne."
	if !entityOccursOnlyWithinKnownNonGeographicTitle(text, "Uomini", "it") {
		t.Fatal("test source does not recognize the title occurrence")
	}
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
		Text: "Uomini", CanonicalName: "Uomini", Type: "GPE",
	}}}
	request := enrichRequest{language: "it", sceneTexts: map[int]string{0: text}}
	policy := request.policy(&enrichState{}, annotation, 0)
	if policy.sceneText != text || !entityOccursOnlyWithinKnownNonGeographicTitle(policy.sceneText, "Uomini", request.language) {
		t.Fatalf("title policy projection = %+v", policy)
	}
	geocoder := &titleLookupGeocoder{}
	err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it", Options{SceneTexts: map[int]string{0: text}})
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(geocoder.calls) != 0 || annotation.PrimaryEntities[0].Geo != nil {
		t.Fatalf("title fragment reached geocoder or received a map location: calls=%+v geo=%+v", geocoder.calls, annotation.PrimaryEntities[0].Geo)
	}
}

func TestKnownProgrammeTitlesProtectOnlyTheirTitleSpans(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		entity string
	}{
		{name: "Uomini e donne", text: "Nel percorso Uomini e donne cambia la televisione.", entity: "Uomini"},
		{name: "curly apostrophe", text: "C’è posta per te cambia il sabato sera.", entity: "C’è"},
		{name: "ASCII apostrophe", text: "C'è posta per te cambia il sabato sera.", entity: "C'è"},
		{name: "Amici with programme cue", text: "Il talent Amici torna in prima serata.", entity: "Amici"},
		{name: "full Amici title", text: "Amici di Maria De Filippi torna in prima serata.", entity: "Amici"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !entityOccursOnlyWithinKnownNonGeographicTitle(tc.text, tc.entity, "it") {
				t.Fatalf("title fragment %q in %q was not protected", tc.entity, tc.text)
			}
		})
	}
}

func TestStandaloneAmiciIsNotGloballyBlacklisted(t *testing.T) {
	if entityOccursOnlyWithinKnownNonGeographicTitle("Amici è il nome del paese citato.", "Amici", "it") {
		t.Fatal("standalone Amici was suppressed without a programme-title cue")
	}
}

func TestEnrichKeepsMilanoBesideAProgrammeTitle(t *testing.T) {
	text := "Milano ospita Uomini e donne."
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{
		{Text: "Milano", CanonicalName: "Milano", Type: "GPE"},
		{Text: "Uomini", CanonicalName: "Uomini", Type: "GPE"},
	}}
	geocoder := &titleLookupGeocoder{}
	if err := Enrich(context.Background(), geocoder, map[int]*scriptpkg.SceneAnnotations{0: annotation}, "it", Options{SceneTexts: map[int]string{0: text}}); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Query != "Milano" {
		t.Fatalf("geocoder calls = %+v; want only the independent Milano mention", geocoder.calls)
	}
	if annotation.PrimaryEntities[0].Geo == nil || annotation.PrimaryEntities[1].Geo != nil {
		t.Fatalf("resolved entities = %+v; want Milano retained and title fragment omitted", annotation.PrimaryEntities)
	}
}
