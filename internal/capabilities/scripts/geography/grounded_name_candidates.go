package geography

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// groundedCandidateRequest is the immutable scene input of the grounded
// proper-name candidate scan. It is a value, not a pointer: every pass below
// reads the same text and language, so a helper cannot drift on one of them.
type groundedCandidateRequest struct {
	text                         string
	documentText                 string
	language                     string
	allowSentenceInitialFallback bool
}

// languageSubtag is the primary subtag of a BCP-47 language ("pt-BR" → "pt").
func languageSubtag(language string) string {
	return strings.SplitN(strings.TrimSpace(language), "-", 2)[0]
}

// isGeographicScope reports a resolved geocoder scope that can pin a map.
func isGeographicScope(scope string) bool {
	switch scope {
	case "continent", "country", "region", "city":
		return true
	}
	return false
}

// groundedNameSeeds collects the names the semantic extractor has already
// accounted for and the index of each primary entity. A name in the seed set is
// not re-queried, and a later grounding updates the entity in place instead of
// duplicating it.
func groundedNameSeeds(annotation *scriptpkg.SceneAnnotations, language string) (map[string]struct{}, map[string]int) {
	seen := make(map[string]struct{})
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		canonical := strings.ToLower(strings.TrimSpace(entity.CanonicalName))
		// Keep unresolved named places eligible for a context-aware retry:
		// their first annotation lookup may have run before the country
		// entity that disambiguates them.
		if entity.Geo != nil || !isPlaceEntityType(entity.Type) || isGenericPlaceLabel(entity.CanonicalName, language) {
			seen[canonical] = struct{}{}
			seen[strings.ToLower(normalizeGeocodePlaceQuery(entity.CanonicalName, language))] = struct{}{}
		}
		if entity.Geo != nil && isGeographicScope(entity.Geo.Scope) {
			seen[canonical] = struct{}{}
		}
	}
	entityIndexes := make(map[string]int, len(annotation.PrimaryEntities))
	for index, entity := range annotation.PrimaryEntities {
		entityIndexes[strings.ToLower(normalizeGeocodePlaceQuery(entity.CanonicalName, language))] = index
	}
	return seen, entityIndexes
}

// candidateSpanName normalizes one capitalized span into its geocoder query.
// Polish keeps the authored source form unless the entity is exact: its
// normalized name would break the later source-to-audio occurrence match.
func candidateSpanName(match, language string, annotation *scriptpkg.SceneAnnotations) (string, bool) {
	if !strings.EqualFold(languageSubtag(language), "pl") || hasExactPlaceEntity(annotation, match) {
		match = normalizeGeocodePlaceQuery(match, language)
	}
	if match == "" {
		return "", false
	}
	return match, true
}

// candidateNameExcluded applies the rejections that need no locative evidence:
// a generic label, a known non-geographic homonym, an already refused name, a
// fixed non-place fragment, or a curated map-candidate exclusion.
func candidateNameExcluded(req groundedCandidateRequest, exclusions *MapCandidateExclusions, state *enrichState, name, key string, start, end int) bool {
	if spanInsideKnownNonGeographicTitle(req.text, start, end, req.language) {
		return true
	}
	if isGenericPlaceLabel(name, req.language) || isKnownNonGeographicName(name, req.language) {
		return true
	}
	if state.nameRefused(name) || fixedNonPlaceFragment(req.text, start, end) {
		return true
	}
	if IgnoredMapCandidate(exclusions, name, req.language) {
		return true
	}
	_, ignored := exclusions.Words[key]
	return ignored
}

// capitalizedCandidateNeedsGrounding applies the noun-capitalizing languages.
// German capitalizes every noun, so a locative preposition in front of a
// capitalized span is not geographic evidence ("in Erscheinung", "im
// Programm"): a single-token candidate must already be a semantic place entity
// or a curated country/region. Multiword proper names still reach the
// geocoder's classifier.
func capitalizedCandidateNeedsGrounding(language, name string, knownRegion bool, annotation *scriptpkg.SceneAnnotations) bool {
	if !requiresSemanticGroundingForCapitalizedCandidates(language) {
		return false
	}
	words := strings.Fields(name)
	if len(words) > 1 && isGermanArticle(words[0]) {
		words = words[1:]
	}
	return len(words) == 1 && !knownRegion && !hasRecognizedPlaceEntity(annotation, name, language)
}

// candidateLacksGrounding reports a capitalized span with no locative cue, no
// explicit map-request context, no curated region identity and no nearby
// geographic anchor: it is prose rather than a place. A grounded multiword name
// is recovered by the geocoder's own place classifier, which is why a clear
// cue, an introduced anchor or a coordinated place still reaches it.
func candidateLacksGrounding(req groundedCandidateRequest, start int, name string, knownRegion, sentenceInitial bool) bool {
	if hasGeographicCueBefore(req.text, start, req.language) || knownRegion || sentenceInitial {
		return false
	}
	if explicitFollowingPlaceName(req.documentText, name) != "" {
		return false
	}
	return !hasKnownGeoAnchorBefore(req.text, start, req.language) && !hasCoordinatedGeographicCue(req.text, start, req.language)
}

// candidateIsWeakEvidence reports the shapes capitalization alone cannot
// justify: a very short single-token name, and an uppercase organization
// ("ANSA") that a homonymous town must not turn into a map pin.
func candidateIsWeakEvidence(name string) bool {
	if len(strings.Fields(name)) == 1 && utf8.RuneCountInString(name) < 3 {
		return true
	}
	return len(name) > 1 && name == strings.ToUpper(name)
}

// candidateHasPersonConflict reports a candidate that is already person-name
// evidence in this scene and has no explicit geographic use.
func candidateHasPersonConflict(req groundedCandidateRequest, annotation *scriptpkg.SceneAnnotations, personTokens map[string]struct{}, name string) bool {
	if personNameToken(personTokens, name) && !hasExplicitGeographicUse(req.text, name, req.language) {
		return true
	}
	return groundedPersonName(annotation, name)
}

// groundedCandidateQueries scans one scene for capitalized proper names that
// the semantic extractor can mislabel as people or omit (for example, a town
// named in a journey narration) and returns the geocoder queries to run.
func groundedCandidateQueries(req groundedCandidateRequest, annotation *scriptpkg.SceneAnnotations, state *enrichState, exclusions *MapCandidateExclusions, personTokens map[string]struct{}, seen map[string]struct{}) []string {
	queries := make([]string, 0, 8)
	for _, span := range capitalizedNameRE.FindAllStringIndex(req.text, -1) {
		name, ok := candidateSpanName(req.text[span[0]:span[1]], req.language, annotation)
		if !ok {
			continue
		}
		key := strings.ToLower(name)
		if candidateNameExcluded(req, exclusions, state, name, key, span[0], span[1]) {
			continue
		}
		knownRegion := isKnownAdministrativeRegion(name, req.language)
		if capitalizedCandidateNeedsGrounding(req.language, name, knownRegion, annotation) {
			continue
		}
		// Sentence capitalization is punctuation, not geographic evidence: a
		// lone sentence-initial token can use the map-request fallback only
		// when semantic extraction already identified that exact place.
		sentenceInitial := req.allowSentenceInitialFallback && isSentenceInitial(span[0], req.text)
		if sentenceInitial && len(strings.Fields(name)) == 1 && !hasRecognizedPlaceEntity(annotation, name, req.language) {
			sentenceInitial = false
		}
		if candidateLacksGrounding(req, span[0], name, knownRegion, sentenceInitial) {
			continue
		}
		if candidateIsWeakEvidence(name) || candidateHasPersonConflict(req, annotation, personTokens, name) {
			continue
		}
		if _, accounted := seen[key]; accounted {
			continue
		}
		seen[key] = struct{}{}
		queries = append(queries, name)
		if len(queries) >= 8 {
			break
		}
	}
	return queries
}

// geocodeGroundedCandidate resolves one grounded candidate and attaches its
// coordinates to the matching primary entity, appending a LOCATION entity when
// the extractor had not annotated the name. It reports stop when the run budget
// is exhausted (the caller then leaves the remaining names unlooked-up) and
// fails closed on a provider or coordinate error.
func geocodeGroundedCandidate(ctx context.Context, geocoder capabilitygeocoding.Geocoder, state *enrichState, annotation *scriptpkg.SceneAnnotations, name, documentText, language, level string, sceneIndex int, geoContext *capabilitygeocoding.Context, personTokens map[string]struct{}, entityIndexes map[string]int) (stop bool, err error) {
	// Keep explicit source context local to this candidate. The context may
	// not appear in the scene annotation (for example, Nevada is mislabeled as
	// an organization while United States is omitted entirely).
	lookupFrame := capabilitygeocoding.Context{}
	if geoContext != nil {
		lookupFrame = *geoContext
	}
	if contextName := explicitFollowingPlaceName(documentText, name); contextName != "" {
		grounded, resolveErr := resolveExplicitPlaceContext(ctx, geocoder, state, contextName, name, language, sceneIndex, lookupFrame, personTokens)
		if resolveErr != nil {
			return false, resolveErr
		}
		if grounded != nil {
			AdoptGeoContext(&lookupFrame, grounded)
		}
	}
	lookupContext := placeLookupContext(name, language, &lookupFrame)
	lookupLevel := placeLookupLevel(name, language, level)
	cacheKey := GeocodeCacheKey(language, name, lookupContext) + "\x00level:" + lookupLevel
	if state.refused(cacheKey) {
		return false, nil
	}
	result, cached := state.resolved[cacheKey]
	if !cached {
		if !state.tryLookup() {
			return true, nil
		}
		result, err = geocodeWithCountryQualifiedFallback(ctx, geocoder, capabilitygeocoding.Request{
			Query: name, Language: language, Context: lookupContext, Level: lookupLevel,
		})
		if errors.Is(err, capabilitygeocoding.ErrNoResult) {
			// The same normalized span appears in every scene that names the
			// place; refuse the key for the rest of the run instead of asking
			// the provider once per scene.
			state.refuse(cacheKey)
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("geocode named map candidate %q in scene %d: %w", name, sceneIndex, err)
		}
		if err := result.Validate(); err != nil {
			return false, fmt.Errorf("geocode named map candidate %q returned invalid coordinates: %w", name, err)
		}
		state.resolved[cacheKey] = result
	}
	if !isGeographicScope(result.Scope) {
		return false, nil
	}
	// The requested level decides what this map may pin. A provider that
	// ignores the hint (or a cached answer from before the level existed) must
	// not slip a city onto a country-level plate here either.
	if !capabilitygeocoding.ScopeFitsLevel(result.Scope, lookupLevel) ||
		(isKnownAdministrativeRegion(name, language) && capabilitygeocoding.CanonicalScope(result.Scope) != "region") {
		state.refuse(cacheKey)
		return false, nil
	}
	geo := &scriptpkg.GeoCoordinate{
		Latitude: result.Latitude, Longitude: result.Longitude,
		DisplayName: result.DisplayName, Scope: result.Scope,
		Country: result.Country, CountryCode: result.CountryCode,
		AdminRegion: result.AdminRegion,
	}
	if index, exists := entityIndexes[strings.ToLower(name)]; exists {
		annotation.PrimaryEntities[index].Geo = geo
		// Keep the source form and entity type. The normalized name is only a
		// geocoder query; rewriting "Rzymem" to "Rzym" here breaks the later
		// source-to-audio occurrence match used to build map pins.
		return false, nil
	}
	annotation.PrimaryEntities = append(annotation.PrimaryEntities, scriptpkg.AnnotatedEntity{
		ID:   "map-place-" + strings.ToLower(strings.ReplaceAll(strings.Fields(name)[0], "'", "")),
		Text: name, CanonicalName: name, Type: "LOCATION", Confidence: 0.85,
		Geo: geo,
	})
	return false, nil
}

// Keep every grounded scope: a city, its region and its country are distinct
// map candidates, and collapsing them here silently lost regional maps such as
// "La Toscana" whenever the same scene named a city. The planner groups the
// candidates by certified plate and the run budget bounds how many maps are
// admitted.
