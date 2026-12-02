// Package geography owns grounded place enrichment for script annotations.
package geography

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// capitalizedNameFragment rejects a one-token location annotation that is
// actually one part of a grounded multi-token proper name in the scene. It
// covers cases where entity extraction omitted the corresponding PERSON row.
func capitalizedNameFragment(sceneText, candidate string) bool {
	candidate = strings.ToLower(strings.TrimSpace(candidate))
	if candidate == "" || strings.Contains(candidate, " ") {
		return false
	}
	for _, span := range capitalizedNameRE.FindAllString(sceneText, -1) {
		parts := strings.Fields(strings.ToLower(strings.TrimSpace(span)))
		// A leading article is not part of a proper name. Without this,
		// "La Toscana" looks like a two-token name and the correct single-token
		// annotation "Toscana" is discarded as if it were a person-name
		// fragment (e.g. "Chiara" from "Chiara Poggi").
		if len(parts) >= 2 && isCapitalizedNameArticle(parts[0]) {
			parts = parts[1:]
		}
		if len(parts) < 2 {
			continue
		}
		for _, part := range parts {
			if part == candidate {
				return true
			}
		}
	}
	return false
}

func isCapitalizedNameArticle(part string) bool {
	switch part {
	case "il", "lo", "la", "i", "gli", "le", "l'", "l’", "un", "uno", "una", "un'", "un’",
		"the", "a", "an", "el", "los", "las", "les", "der", "die", "das":
		return true
	default:
		return false
	}
}

func stripPersonNameMapCandidates(annotation *scriptpkg.SceneAnnotations, sceneText string) {
	if annotation == nil {
		return
	}
	strip := func(entities []scriptpkg.AnnotatedEntity) {
		for index := range entities {
			entity := &entities[index]
			if !isPlaceEntityType(entity.Type) {
				continue
			}
			name := strings.TrimSpace(entity.CanonicalName)
			// Keep semantically linked geographic identities (for example Roma,
			// wd:Q220) intact. Name-fragment heuristics apply only to unlinked,
			// weakly typed candidates.
			// GPE is already an explicit semantic place label. Requiring a
			// Wikidata ID here is too strict: the extractor often emits a valid
			// GPE without linking it. In "AS Roma", the capitalized-name
			// heuristic otherwise mistakes the city for part of the club name
			// and erases the coordinates just resolved by the geocoder.
			semanticGPE := strings.EqualFold(strings.TrimSpace(entity.Type), "GPE")
			if !semanticGPE && (personNameFragment(annotation, name) || capitalizedNameFragment(sceneText, name) || (len(name) > 1 && name == strings.ToUpper(name))) {
				entity.Geo = nil
			}
		}
	}
	strip(annotation.PrimaryEntities)
	strip(annotation.SecondaryEntities)
}

// personNameFragment rejects only single-token candidate places that are
// already grounded as part of a multi-token PERSON name in this scene.
func personNameFragment(annotation *scriptpkg.SceneAnnotations, candidate string) bool {
	if annotation == nil {
		return false
	}
	normalize := func(value string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
	}
	name := normalize(candidate)
	if name == "" || strings.Contains(name, " ") {
		return false
	}
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
			continue
		}
		for _, part := range strings.Fields(normalize(entity.CanonicalName)) {
			if part == name {
				return true
			}
		}
	}
	return false
}

// containsGroundedPlaceName prevents a semantic annotation or a geocoder
// homonym from creating a map stop for a name that the scene never says.
// Compare Unicode letters/digits while treating punctuation and spacing as
// separators, so possessives and sentence punctuation remain harmless.
func containsGroundedPlaceName(sceneText, candidate string) bool {
	normalize := func(s string) string {
		var b strings.Builder
		space := true
		for _, r := range s {
			r = unicode.ToLower(r)
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
				space = false
			} else if !space {
				b.WriteByte(' ')
				space = true
			}
		}
		return strings.TrimSpace(b.String())
	}
	needle := normalize(candidate)
	if needle == "" {
		return false
	}
	text := " " + normalize(sceneText) + " "
	if !strings.Contains(text, " "+needle+" ") {
		return false
	}
	// Proper place names are case-sensitive evidence here: a lowercase verb
	// such as "vigevano" must not become the city Vigevano by homonym lookup.
	if !strings.Contains(sceneText, candidate) {
		return false
	}
	// These temporal words are frequently mislabeled as Italian place names;
	// Nominatim can return tiny homonymous localities for them.
	if strings.EqualFold(needle, "anno") || strings.EqualFold(needle, "anni") {
		return false
	}
	return true
}

var capitalizedNameRE = regexp.MustCompile(`(?:\p{Lu}[\p{L}\p{M}'’’-]*)(?:[ \t]+\p{Lu}[\p{L}\p{M}'’’-]*){0,3}`)

// geocodeGroundedPlaceNames recovers exact proper-name spans that the semantic
// extractor can mislabel as people or omit (for example, a town named in a
// journey narration). It runs only for an explicit maps-only request and only
// accepts names that the configured geocoder classifies at a geographic level.
func GeocodeGroundedPlaceNames(ctx context.Context, geocoder capabilitygeocoding.Geocoder, resolved map[string]capabilitygeocoding.Result, annotation *scriptpkg.SceneAnnotations, text, language string, sceneIndex int, geoContext *capabilitygeocoding.Context) error {
	return geocodeGroundedPlaceNames(ctx, geocoder, &enrichState{resolved: resolved}, annotation, text, "", language, "", sceneIndex, geoContext, nil, false)
}

func geocodeGroundedPlaceNames(ctx context.Context, geocoder capabilitygeocoding.Geocoder, state *enrichState, annotation *scriptpkg.SceneAnnotations, text, documentText, language, level string, sceneIndex int, geoContext *capabilitygeocoding.Context, personTokens map[string]struct{}, allowSentenceInitialFallback bool) error {
	if annotation == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	exclusions, err := MapCandidateExclusionsFor(linguistics.DefaultProfilesOrNil(), language)
	if err != nil {
		return fmt.Errorf("load map candidate exclusion lexicon: %w", err)
	}
	ignored := exclusions.Words
	seen := make(map[string]struct{})
	entityIndexes := make(map[string]int)
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		canonical := strings.ToLower(strings.TrimSpace(entity.CanonicalName))
		// Keep unresolved named places eligible for a context-aware retry below:
		// their first annotation lookup may have run before the country entity.
		if entity.Geo != nil || !isPlaceEntityType(entity.Type) || isGenericPlaceLabel(entity.CanonicalName, language) {
			seen[canonical] = struct{}{}
			seen[strings.ToLower(normalizeGeocodePlaceQuery(entity.CanonicalName, language))] = struct{}{}
		}
		if entity.Geo != nil && (entity.Geo.Scope == "continent" || entity.Geo.Scope == "country" || entity.Geo.Scope == "region" || entity.Geo.Scope == "city") {
			seen[canonical] = struct{}{}
		}
	}
	for index, entity := range annotation.PrimaryEntities {
		entityIndexes[strings.ToLower(normalizeGeocodePlaceQuery(entity.CanonicalName, language))] = index
	}
	queries := make([]string, 0, 8)
	for _, span := range capitalizedNameRE.FindAllStringIndex(text, -1) {
		match := text[span[0]:span[1]]
		name := match
		if !strings.EqualFold(strings.SplitN(strings.TrimSpace(language), "-", 2)[0], "pl") || hasExactPlaceEntity(annotation, match) {
			name = normalizeGeocodePlaceQuery(match, language)
		}
		key := strings.ToLower(name)
		if name == "" || isGenericPlaceLabel(name, language) {
			continue
		}
		if isKnownNonGeographicName(name, language) {
			continue
		}
		if state.nameRefused(name) {
			continue
		}
		if _, ok := ignored[key]; ok {
			continue
		}
		// A map lookup needs semantic grounding or a nearby spatial cue. A
		// requested map can send multiword sentence-initial names through the
		// geocoder classifier; lone sentence-initial words require a recognized
		// place entity or locative cue. Curated administrative regions remain
		// valid without a locative preposition.
		// Exclusions and person-name evidence below still apply before lookup.
		if fixedNonPlaceFragment(text, span[0], span[1]) {
			continue
		}
		knownRegion := isKnownAdministrativeRegion(name, language)
		// German capitalizes every noun, so a locative preposition in front of a
		// capitalized span is not geographic evidence ("in Erscheinung", "im
		// Programm"). In noun-capitalizing languages a single-token candidate
		// must already be a semantic place entity or a curated country/region;
		// multiword proper names still reach the geocoder classifier below.
		if requiresSemanticGroundingForCapitalizedCandidates(language) {
			words := strings.Fields(name)
			if len(words) > 1 && isGermanArticle(words[0]) {
				words = words[1:]
			}
			if len(words) == 1 && !knownRegion && !hasRecognizedPlaceEntity(annotation, name, language) {
				continue
			}
		}
		sentenceInitial := allowSentenceInitialFallback && isSentenceInitial(span[0], text)
		// Sentence capitalization is punctuation, not geographic evidence. A
		// lone token at the start of a sentence can use the map-request fallback
		// only when semantic extraction already identified that exact token as a
		// place. Multiword proper names still go through the geocoder's place
		// classifier, and single-token cities still qualify with a locative cue.
		if sentenceInitial && len(strings.Fields(name)) == 1 && !hasRecognizedPlaceEntity(annotation, name, language) {
			sentenceInitial = false
		}
		// The geocoder is the final place classifier, so grounded multiword
		// names can be recovered too. A name needs a locative cue, an explicit
		// map-request sentence start, a curated region identity, or a clear
		// coordination with a place already introduced by a locative cue.
		if !hasGeographicCueBefore(text, span[0], language) && explicitFollowingPlaceName(documentText, name) == "" && !sentenceInitial && !knownRegion && !hasKnownGeoAnchorBefore(text, span[0], language) && !hasCoordinatedGeographicCue(text, span[0], language) {
			continue
		}
		// Very short sentence-initial words are especially likely to be prose.
		if len(strings.Fields(name)) == 1 && utf8.RuneCountInString(name) < 3 {
			continue
		}
		// Capitalization alone is weak evidence: sentence-initial adverbs
		// ("Infine") and uppercase organizations ("ANSA") must not become
		// map pins merely because a geocoder happens to know a homonymous town.
		if len(name) > 1 && name == strings.ToUpper(name) {
			continue
		}
		personTokenConflict := personNameToken(personTokens, name) && !hasExplicitGeographicUse(text, name, language)
		if IgnoredMapCandidate(exclusions, name, language) || groundedPersonName(annotation, name) || personTokenConflict {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		queries = append(queries, name)
		if len(queries) >= 8 {
			break
		}
	}
	for _, name := range queries {
		// Keep explicit source context local to this candidate. The context may
		// not appear in the scene annotation (for example, Nevada is mislabeled
		// as an organization while United States is omitted entirely).
		lookupFrame := capabilitygeocoding.Context{}
		if geoContext != nil {
			lookupFrame = *geoContext
		}
		if contextName := explicitFollowingPlaceName(documentText, name); contextName != "" {
			grounded, err := resolveExplicitPlaceContext(ctx, geocoder, state, contextName, name, language, sceneIndex, lookupFrame, personTokens)
			if err != nil {
				return err
			}
			if grounded != nil {
				AdoptGeoContext(&lookupFrame, grounded)
			}
		}
		lookupContext := placeLookupContext(name, language, &lookupFrame)
		cacheKey := GeocodeCacheKey(language, name, lookupContext)
		if state.refused(cacheKey) {
			continue
		}
		result, ok := state.resolved[cacheKey]
		if !ok {
			if !state.tryLookup() {
				break
			}
			var err error
			result, err = geocoder.Geocode(ctx, capabilitygeocoding.Request{Query: name, Language: language, Context: lookupContext, Level: level})
			if errors.Is(err, capabilitygeocoding.ErrNoResult) {
				// The same normalized span appears in every scene that names the
				// place; refuse the key for the rest of the run instead of asking
				// the provider once per scene.
				state.refuse(cacheKey)
				continue
			}
			if err != nil {
				return fmt.Errorf("geocode named map candidate %q in scene %d: %w", name, sceneIndex, err)
			}
			if err := result.Validate(); err != nil {
				return fmt.Errorf("geocode named map candidate %q returned invalid coordinates: %w", name, err)
			}
			state.resolved[cacheKey] = result
		}
		if result.Scope != "continent" && result.Scope != "country" && result.Scope != "region" && result.Scope != "city" {
			continue
		}
		// The requested level decides what this map may pin. A provider that
		// ignores the hint (or a cached answer from before the level existed)
		// must not slip a city onto a country-level plate here either.
		if !capabilitygeocoding.ScopeFitsLevel(result.Scope, level) {
			state.refuse(cacheKey)
			continue
		}
		geo := &scriptpkg.GeoCoordinate{
			Latitude: result.Latitude, Longitude: result.Longitude,
			DisplayName: result.DisplayName, Scope: result.Scope,
			Country: result.Country, CountryCode: result.CountryCode,
			AdminRegion: result.AdminRegion,
		}
		if index, exists := entityIndexes[strings.ToLower(name)]; exists {
			annotation.PrimaryEntities[index].Geo = geo
			// Keep the source form and entity type. The normalized name is
			// only a geocoder query; changing "Rzymem" to "Rzym" here breaks
			// the later source-to-audio occurrence match used to build map pins.
			continue
		}
		annotation.PrimaryEntities = append(annotation.PrimaryEntities, scriptpkg.AnnotatedEntity{
			ID:   "map-place-" + strings.ToLower(strings.ReplaceAll(strings.Fields(name)[0], "'", "")),
			Text: name, CanonicalName: name, Type: "LOCATION", Confidence: 0.85,
			Geo: geo,
		})
	}
	// Keep every grounded scope. A city, its region and its country are
	// distinct map candidates; collapsing them here silently lost regional
	// maps such as "La Toscana" whenever the same scene named a city. The
	// planner groups candidates by certified plate and the run budget bounds
	// how many maps are admitted.
	return nil
}

// requiresSemanticGroundingForCapitalizedCandidates reports the languages
// whose orthography capitalizes common nouns, so capitalization alone cannot
// identify a proper place name.
func requiresSemanticGroundingForCapitalizedCandidates(language string) bool {
	return strings.EqualFold(strings.SplitN(strings.TrimSpace(language), "-", 2)[0], "de")
}

func isGermanArticle(word string) bool {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "der", "die", "das", "den", "dem", "des", "ein", "eine", "einer", "eines", "einem", "einen":
		return true
	default:
		return false
	}
}

func hasRecognizedPlaceEntity(annotation *scriptpkg.SceneAnnotations, candidate, language string) bool {
	if annotation == nil {
		return false
	}
	candidate = strings.ToLower(strings.Join(strings.Fields(normalizeGeocodePlaceQuery(candidate, language)), " "))
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		typ := strings.ToUpper(strings.TrimSpace(entity.Type))
		if typ != "GPE" && typ != "LOC" && typ != "LOCATION" {
			continue
		}
		name := strings.ToLower(strings.Join(strings.Fields(normalizeGeocodePlaceQuery(entity.CanonicalName, language)), " "))
		if name == candidate {
			return true
		}
	}
	return false
}

func hasExactPlaceEntity(annotation *scriptpkg.SceneAnnotations, candidate string) bool {
	if annotation == nil {
		return false
	}
	want := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(candidate)), " "))
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		typ := strings.ToUpper(strings.TrimSpace(entity.Type))
		if typ != "GPE" && typ != "LOC" && typ != "LOCATION" {
			continue
		}
		name := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(entity.CanonicalName)), " "))
		if name == want {
			return true
		}
	}
	return false
}

func isKnownAdministrativeRegion(name, language string) bool {
	name = strings.ToLower(strings.TrimSpace(normalizeGeocodePlaceQuery(name, language)))
	_, ok := geoNameWordSet(language, "admin_regions")[name]
	return ok
}

func hasKnownGeoAnchorBefore(text string, candidateStart int, language string) bool {
	for _, span := range capitalizedNameRE.FindAllStringIndex(text, -1) {
		if span[0] >= candidateStart {
			break
		}
		name := normalizeGeocodePlaceQuery(text[span[0]:span[1]], language)
		key := strings.ToLower(strings.TrimSpace(name))
		if isKnownAdministrativeRegion(name, language) {
			return true
		}
		if _, ok := geoNameWordSet(language, "country_names")[key]; ok {
			return true
		}
	}
	return false
}

func isSentenceInitial(start int, text string) bool {
	if start < 0 || start > len(text) {
		return false
	}
	prefix := strings.TrimSpace(text[:start])
	if prefix == "" {
		return true
	}
	last := prefix[len(prefix)-1]
	return last == '.' || last == '!' || last == '?' || last == ':' || last == ';'
}

func hasCoordinatedGeographicCue(text string, candidateStart int, language string) bool {
	if candidateStart <= 0 || candidateStart > len(text) {
		return false
	}
	for _, span := range capitalizedNameRE.FindAllStringIndex(text, -1) {
		if span[0] >= candidateStart || !hasGeographicCueBefore(text, span[0], language) {
			continue
		}
		gap := text[span[1]:candidateStart]
		for _, nested := range capitalizedNameRE.FindAllStringIndex(gap, -1) {
			gap = gap[:nested[0]] + strings.Repeat(" ", nested[1]-nested[0]) + gap[nested[1]:]
		}
		gap = strings.ToLower(strings.TrimSpace(gap))
		gap = strings.ReplaceAll(gap, ",", " ")
		gap = strings.Join(strings.Fields(gap), " ")
		switch gap {
		case "", "e", "ed", "and", "&":
			return true
		}
	}
	return false
}

// hasExplicitGeographicUse disambiguates a token that is also a person's
// surname elsewhere in the script. A locative relation immediately before
// the name or an administrative qualifier immediately after it makes the
// local geographic reading explicit.
func hasExplicitGeographicUse(text, candidate, language string) bool {
	if strings.TrimSpace(text) == "" || strings.TrimSpace(candidate) == "" {
		return false
	}
	// Keep byte offsets in the original UTF-8 surface; case folding can change
	// byte length for some Unicode letters.
	start := strings.Index(text, candidate)
	if start < 0 {
		return false
	}
	if hasGeographicCueBefore(text, start, language) {
		return true
	}
	rest := strings.ToLower(strings.TrimSpace(text[start+len(candidate):]))
	for _, suffix := range []string{"state", "state of", "d.c.", "dc", "district of columbia"} {
		if strings.HasPrefix(rest, suffix) {
			return true
		}
	}
	return false
}

func fixedNonPlaceFragment(text string, start, end int) bool {
	if start < 0 || end > len(text) || start >= end {
		return false
	}
	rest := strings.ToLower(strings.TrimSpace(text[end:]))
	// A capitalized first token from this fixed non-geographic title is never
	// independently geocoded. Keep this vocabulary deliberately narrow; other
	// candidate names continue through normal semantic and provider grounding.
	return strings.HasPrefix(rest, "of fame")
}

func isKnownNonGeographicName(name, language string) bool {
	lang := strings.ToLower(strings.SplitN(strings.TrimSpace(language), "-", 2)[0])
	return lang == "it" && strings.EqualFold(strings.Join(strings.Fields(strings.TrimSpace(name)), " "), "La Roma")
}

// hasGeographicCueBefore accepts a capitalized fallback candidate only when
// the text immediately relates it to a place. It deliberately does not accept
// generic title phrases such as "in Grande Fratello Vip" or club references
// such as "per la Roma" merely because they contain a preposition.
func hasGeographicCueBefore(text string, start int, language string) bool {
	if start <= 0 || start > len(text) {
		return false
	}
	prefix := strings.ToLower(strings.TrimSpace(text[:start]))
	// Restrict the window so an unrelated preposition earlier in the sentence
	// cannot ground a later capitalized title or proper noun.
	prefixRunes := []rune(prefix)
	if len(prefixRunes) > 40 {
		prefix = string(prefixRunes[len(prefixRunes)-40:])
	}
	fields := strings.Fields(prefix)
	if len(fields) == 0 {
		return false
	}
	last := strings.Trim(fields[len(fields)-1], " ,;:([{\"'’")
	lang := strings.ToLower(strings.SplitN(strings.TrimSpace(language), "-", 2)[0])
	var cues map[string]struct{}
	switch lang {
	case "ru":
		cues = wordSet("в", "во", "на", "из", "к", "до", "у", "около", "возле", "рядом")
	case "tr":
		// Turkish relates a proper name to place through an inflected suffix
		// (Roma'da, Roma'ya, İtalya'dan), not a standalone preposition.
		return hasTurkishLocativeSuffixAt(text, start)
	case "id":
		cues = wordSet("di", "ke", "dari", "dekat", "menuju", "dalam", "sekitar")
	case "pl":
		cues = wordSet("w", "we", "na", "do", "z", "ze", "przy", "pod", "od", "ku", "wokół")
	case "fr":
		cues = wordSet("à", "au", "aux", "en", "dans", "de", "du", "des", "vers", "près", "depuis")
	case "de":
		cues = wordSet("in", "im", "am", "an", "auf", "aus", "nach", "bei", "von", "zu", "zum", "zur", "über")
	case "pt":
		cues = wordSet("em", "no", "na", "nos", "nas", "de", "do", "da", "dos", "das", "para", "perto")
	case "it":
		cues = wordSet("a", "ad", "in", "da", "dal", "dallo", "dalla", "dall'", "dall’", "nei", "nel", "nello", "nella", "nelle", "negli", "sul", "sullo", "sulla", "sulle", "allo", "alla", "alle", "agli", "verso", "presso", "di", "tra", "fra")
	case "es":
		cues = wordSet("a", "en", "desde", "hacia", "hasta", "cerca", "del", "de")
	default:
		cues = wordSet("to", "in", "at", "from", "near", "toward", "towards", "of")
	}
	_, ok := cues[last]
	return ok
}

func wordSet(words ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(words))
	for _, word := range words {
		set[word] = struct{}{}
	}
	return set
}

func hasTurkishLocativeSuffixAt(text string, start int) bool {
	if start < 0 || start >= len(text) {
		return false
	}
	end := start
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if unicode.IsSpace(r) || (unicode.IsPunct(r) && r != '\'' && r != '’') {
			break
		}
		end += size
	}
	token := strings.ToLower(text[start:end])
	suffixes := []string{"'dan", "'den", "'tan", "'ten", "’dan", "’den", "’tan", "’ten", "'da", "'de", "'ta", "'te", "’da", "’de", "’ta", "’te", "'ya", "'ye", "’ya", "’ye", "'a", "'e", "’a", "’e"}
	for _, suffix := range suffixes {
		if strings.HasSuffix(token, suffix) && utf8.RuneCountInString(token[:len(token)-len(suffix)]) >= 2 {
			return true
		}
	}
	return false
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
