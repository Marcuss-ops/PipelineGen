package geography

import (
	"context"
	"strings"
	"testing"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"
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
		{"Roma'da", "tr", "Roma"},
		{"Roma", "de", "Rom"},
		{"Roma’ya", "tr", "Roma"},
		{"İtalya'dan", "tr", "İtalya"},
		{"Rzymem", "pl", "Rzym"},
		{"Rzymie", "pl", "Rzym"},
		{"Rzym", "pl", "Rzym"},
		{"Римом", "ru", "Рим"},
		{"Риме", "ru", "Рим"},
		{"Рима", "ru", "Рим"},
		{"Рим", "ru", "Рим"},
		{"La Toscana", "en", "La Toscana"},
	}
	for _, tc := range cases {
		if got := normalizeGeocodePlaceQuery(tc.in, tc.language); got != tc.want {
			t.Fatalf("normalizeGeocodePlaceQuery(%q,%q) = %q, want %q", tc.in, tc.language, got, tc.want)
		}
	}
}

func TestUnicodePlaceGroundingAndLocalizedLocativeCues(t *testing.T) {
	if !containsGroundedPlaceName("Пара приехала в Рим и осталась там.", "Рим") {
		t.Fatal("Cyrillic place name was not grounded in scene text")
	}
	if !containsGroundedPlaceName("Mieszkał w Łodzi i podróżował do Rzymu.", "Łodzi") {
		t.Fatal("Polish place name with diacritics was not grounded in scene text")
	}
	cases := []struct {
		text, name, language string
	}{
		{"Летом они были в Риме.", "Риме", "ru"},
		{"Lokasinya di Roma.", "Roma", "id"},
		{"Był w Rzymie.", "Rzymie", "pl"},
		{"Il habite à Rome.", "Rome", "fr"},
		{"Sie war in Rom.", "Rom", "de"},
		{"Ela esteve em Roma.", "Roma", "pt"},
		{"Totti Roma'da oynadı.", "Roma", "tr"},
		{"Totti Roma'ya gitti.", "Roma", "tr"},
	}
	for _, tc := range cases {
		start := strings.Index(tc.text, tc.name)
		if start < 0 || !hasGeographicCueBefore(tc.text, start, tc.language) {
			t.Errorf("%s cue not recognized in %q", tc.language, tc.text)
		}
	}
	if hasGeographicCueBefore("Totti wspomniał Roma.", strings.Index("Totti wspomniał Roma.", "Roma"), "tr") {
		t.Fatal("Turkish location matching accepted a standalone preposition instead of a suffix")
	}
	if got := capitalizedNameRE.FindString("В Риме и Риме"); got == "" {
		t.Fatal("Unicode uppercase regex did not capture a Cyrillic proper name")
	}
}

func TestPolishMapCandidateBlocklistExcludesCommonWords(t *testing.T) {
	installMapLevelLexicon(t)
	exclusions, err := MapCandidateExclusionsFor(linguistics.DefaultProfilesOrNil(), "pl")
	if err != nil {
		t.Fatalf("Polish map exclusions: %v", err)
	}
	for _, word := range []string{"Media", "Można"} {
		if !IgnoredMapCandidate(exclusions, word, "pl") {
			t.Errorf("common Polish word %q was not excluded", word)
		}
	}
	if IgnoredMapCandidate(exclusions, "Rzym", "pl") {
		t.Fatal("real Polish place name Rzym was excluded")
	}
}

func TestItalianGenericViewWordIsNotAMapCandidate(t *testing.T) {
	installMapLevelLexicon(t)
	if !isGenericPlaceLabel("Vista", "it") {
		t.Fatal("generic Italian noun Vista was admitted as a place")
	}
	if isGenericPlaceLabel("Londra", "it") {
		t.Fatal("real Italian place name Londra was excluded")
	}
}

func TestSpanishAndPortugueseMapBlocklistsExcludeFalseCandidates(t *testing.T) {
	installMapLevelLexicon(t)
	cases := []struct {
		language string
		words    []string
	}{
		{language: "es", words: []string{"Antes", "Estos"}},
		{language: "pt-BR", words: []string{"Antes", "Ele"}},
	}
	for _, tc := range cases {
		exclusions, err := MapCandidateExclusionsFor(linguistics.DefaultProfilesOrNil(), tc.language)
		if err != nil {
			t.Fatalf("%s map exclusions: %v", tc.language, err)
		}
		for _, word := range tc.words {
			if !IgnoredMapCandidate(exclusions, word, tc.language) {
				t.Errorf("%s false map candidate %q was not excluded", tc.language, word)
			}
		}
	}
}

func TestPortuguesePronounsAndPossessivesAreNotMapCandidates(t *testing.T) {
	installMapLevelLexicon(t)
	exclusions, err := MapCandidateExclusionsFor(linguistics.DefaultProfilesOrNil(), "pt-BR")
	if err != nil {
		t.Fatalf("Portuguese map exclusions: %v", err)
	}
	for _, word := range []string{"Seu", "Sua", "seus", "suas", "Ele"} {
		if !IgnoredMapCandidate(exclusions, word, "pt-BR") {
			t.Errorf("Portuguese closed-class word %q was not excluded", word)
		}
	}
	if IgnoredMapCandidate(exclusions, "Roma", "pt-BR") {
		t.Fatal("real Portuguese place name Roma was excluded")
	}
}

func TestGermanRestoredEntityBlocklistEntriesReachMapGate(t *testing.T) {
	installMapLevelLexicon(t)
	exclusions, err := MapCandidateExclusionsFor(linguistics.DefaultProfilesOrNil(), "de")
	if err != nil {
		t.Fatalf("German map exclusions: %v", err)
	}
	for _, word := range []string{"Präsenz", "zeitgenössischen Medien"} {
		if !IgnoredMapCandidate(exclusions, word, "de") {
			t.Errorf("German false candidate %q was not excluded", word)
		}
	}
}

type nameRecoveryGeocoder struct {
	calls []capabilitygeocoding.Request
}

func (g *nameRecoveryGeocoder) Geocode(_ context.Context, request capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, request)
	return capabilitygeocoding.Result{Latitude: 52.52, Longitude: 13.405, Scope: "city", Country: "Germany", CountryCode: "de"}, nil
}

type fixedResultGeocoder struct {
	result capabilitygeocoding.Result
	calls  []capabilitygeocoding.Request
}

func (g *fixedResultGeocoder) Geocode(_ context.Context, request capabilitygeocoding.Request) (capabilitygeocoding.Result, error) {
	g.calls = append(g.calls, request)
	return g.result, nil
}

func TestGeocodeAnnotatedEntityRejectsMissingOrMismatchedHardCountry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result capabilitygeocoding.Result
	}{
		{name: "missing country", result: capabilitygeocoding.Result{Latitude: 45.18, Longitude: 9.15, Scope: "city"}},
		{name: "wrong country", result: capabilitygeocoding.Result{Latitude: 10.77, Longitude: 122.54, Scope: "city", Country: "Filippine", CountryCode: "ph"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			geocoder := &fixedResultGeocoder{result: tc.result}
			entity := place("Pavia")
			state := &enrichState{resolved: map[string]capabilitygeocoding.Result{}}
			geoContext := capabilitygeocoding.Context{Country: "Italia", CountryCode: "it"}
			if err := geocodeAnnotatedEntity(context.Background(), geocoder, state, &entity, 0, "it", "city", &geoContext); err != nil {
				t.Fatalf("geocode Pavia: %v", err)
			}
			if entity.Geo != nil {
				t.Fatalf("accepted unverified country result: %+v", entity.Geo)
			}
		})
	}
}

func TestKnownEnglishAdminRegionRejectsHomonymousCityResult(t *testing.T) {
	geocoder := &nameRecoveryGeocoder{}
	entity := place("California")
	state := &enrichState{resolved: map[string]capabilitygeocoding.Result{}}
	if err := geocodeAnnotatedEntity(context.Background(), geocoder, state, &entity, 0, "en", "region", nil); err != nil {
		t.Fatalf("geocode California: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Level != capabilitygeocoding.LevelRegion {
		t.Fatalf("geocoder calls = %+v, want one region-level lookup", geocoder.calls)
	}
	if entity.Geo != nil {
		t.Fatalf("homonymous city was accepted as California: %+v", entity.Geo)
	}
}

func TestGroundedRecoveryAcceptsThreeRunePlaceName(t *testing.T) {
	installMapLevelLexicon(t)
	geocoder := &nameRecoveryGeocoder{}
	text := "Er reiste nach Rom."
	// German capitalizes every noun, so the place must come from semantic
	// extraction; capitalization plus a locative preposition is not evidence.
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Rom")}}
	err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}},
		annotation, text, "", "de", "", 0, nil, nil, false)
	if err != nil {
		t.Fatalf("grounded recovery: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Query != "Rom" {
		t.Fatalf("geocoder calls = %+v, want the three-rune place name Rom", geocoder.calls)
	}
}

// A German scene is full of capitalized common nouns. None may reach the
// geocoder just because a locative preposition precedes it; only the semantic
// place entity does.
func TestGermanCapitalizedNounsDoNotReachGeocoder(t *testing.T) {
	installMapLevelLexicon(t)
	geocoder := &nameRecoveryGeocoder{}
	text := "Die Erscheinung und das Programme waren in der Öffentlichkeit. " +
		"Die Karriere begann in Deutschland, die Reise ging nach Rom."
	annotation := &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{place("Rom")}}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}},
		annotation, text, "", "de", "", 0, nil, nil, true); err != nil {
		t.Fatalf("grounded recovery: %v", err)
	}
	for _, call := range geocoder.calls {
		if call.Query != "Rom" && call.Query != "Deutschland" {
			t.Errorf("generic German noun %q reached the geocoder: %+v", call.Query, geocoder.calls)
		}
	}
	if len(geocoder.calls) > 2 {
		t.Fatalf("geocoder calls = %+v, want only the grounded places", geocoder.calls)
	}
}

// The run-level budget stops the sequential Nominatim storm even when a scene
// names many coordinated places.
func TestGroundedRecoveryHonorsRunLookupBudget(t *testing.T) {
	installMapLevelLexicon(t)
	geocoder := &nameRecoveryGeocoder{}
	text := "Il viaggio passa tra Roma, Firenze, Milano, Napoli, Torino, Venezia, Bologna e Genova."
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}},
		&scriptpkg.SceneAnnotations{}, text, "", "it", "municipality", 0, nil, nil, false); err != nil {
		t.Fatalf("grounded recovery: %v", err)
	}
	if got := len(geocoder.calls); got != defaultGeocodeLookupBudget {
		t.Fatalf("provider calls = %d, want the run budget %d (calls=%+v)", got, defaultGeocodeLookupBudget, geocoder.calls)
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

func TestGroundedNameRecoveryKeepsLowercaseConnectorsInCityNames(t *testing.T) {
	installMapLevelLexicon(t)
	text := "La storia arriva a Rio de Janeiro, in Brasile."
	if got := capitalizedNameRE.FindString(text); got != "La storia" {
		// The first span is unrelated prose; inspect every match below for the
		// complete city name rather than accepting the first capitalized phrase.
		found := false
		for _, match := range capitalizedNameRE.FindAllString(text, -1) {
			if match == "Rio de Janeiro" {
				found = true
			}
		}
		if !found {
			t.Fatalf("capitalized spans = %q; missing complete Rio de Janeiro", got)
		}
	}
	annotation := &scriptpkg.SceneAnnotations{}
	geocoder := &levelRecordingGeocoder{}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, text, "it", "municipality", 0, nil, nil, false); err != nil {
		t.Fatalf("grounded-name recovery: %v", err)
	}
	for _, call := range geocoder.calls {
		if call.Query == "Rio de Janeiro" {
			return
		}
	}
	t.Fatalf("Rio de Janeiro did not reach the geocoder: %+v", geocoder.calls)
}

func TestSentenceInitialSingleWordNeedsRecognizedPlaceEntity(t *testing.T) {
	installMapLevelLexicon(t)
	text := "Pavia apre il racconto."
	geocoder := &levelRecordingGeocoder{}
	annotation := &scriptpkg.SceneAnnotations{}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, "", "it", "", 0, nil, nil, true); err != nil {
		t.Fatalf("untyped sentence-initial candidate: %v", err)
	}
	if len(geocoder.calls) != 0 {
		t.Fatalf("sentence capitalization alone reached geocoder: %+v", geocoder.calls)
	}

	geocoder = &levelRecordingGeocoder{}
	annotation.PrimaryEntities = []scriptpkg.AnnotatedEntity{place("Pavia")}
	if err := geocodeGroundedPlaceNames(context.Background(), geocoder, &enrichState{resolved: map[string]capabilitygeocoding.Result{}}, annotation, text, "", "it", "", 0, nil, nil, true); err != nil {
		t.Fatalf("recognized sentence-initial place: %v", err)
	}
	if len(geocoder.calls) != 1 || geocoder.calls[0].Query != "Pavia" {
		t.Fatalf("recognized GPE calls = %+v, want Pavia", geocoder.calls)
	}
}

// TestMultilangPlaceGroundingRegression pins the ticket #32 regression set:
// real toponyms must ground across the four failing languages and the known
// false positives must stay rejected, so a payload can run with
// overlay_categories.maps enabled under the strict editorial gate.
func TestMultilangPlaceGroundingRegression(t *testing.T) {
	// Real toponyms.
	if !containsGroundedPlaceNameForLanguage("Путь Тотти оставался связан с Римом.", "Рим", "ru") {
		t.Fatal("Russian oblique form must ground the nominative canonical Рим")
	}
	if !containsGroundedPlaceNameForLanguage("Летом они были в Риме.", "Рим", "ru") {
		t.Fatal("Russian locative Риме must ground the nominative canonical Рим")
	}
	if !containsGroundedPlaceNameForLanguage("Ayrılmaz çift Roma'da bir maç izledi.", "Roma", "tr") {
		t.Fatal("Turkish suffixed form Roma'da must ground Roma")
	}
	if !containsGroundedPlaceNameForLanguage("Lokasinya di Roma.", "Roma", "id") {
		t.Fatal("Indonesian prepositional form must ground Roma")
	}
	if !containsGroundedPlaceNameForLanguage("Był w Rzymie.", "Rzymie", "pl") {
		t.Fatal("Polish spoken locative form must ground itself")
	}
	// A language without an oblique rule must NOT gain one implicitly.
	if containsGroundedPlaceNameForLanguage("w Rzymie.", "Rzym", "pl") {
		t.Fatal("Polish must not adopt the Russian oblique acceptance")
	}
	if containsGroundedPlaceNameForLanguage("Das Spiel war faszinierend.", "Roma", "de") {
		t.Fatal("Text without the candidate stem must not ground it")
	}
	if containsGroundedPlaceNameForLanguage("римская мозаика украшала зал.", "Рим", "ru") {
		t.Fatal("A derived adjective is not the place name: the inflected word must appear whole")
	}
}
