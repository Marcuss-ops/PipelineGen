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
