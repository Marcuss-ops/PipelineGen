// Package geography owns grounded place enrichment for script annotations.
// It accepts kernel annotations and the geocoding port, so orchestration
// remains independent of the scripts Runner and its execution lifecycle.
package geography

import (
	"context"
	"errors"
	"fmt"
	"strings"

	capabilitygeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/linguistics"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/entitytype"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type Options struct {
	SceneTexts map[int]string
	// DocumentText preserves explicit geographic qualifiers from the caller's
	// source material when generated narration omits them. It is used only as a
	// textual geocoding context; coordinates still come from the configured
	// geocoder.
	DocumentText string
	MapsOnly     bool
	// MapLevel is the cartographic level the run asked for. It is forwarded to
	// the provider so a country-level map never resolves a city, and it is
	// applied to places that arrive already geocoded by an earlier surface.
	// Empty keeps the level-agnostic lookup.
	MapLevel string
	// AllowSentenceInitialFallback is set only when a positive map budget asks
	// the pipeline to discover places missing from semantic annotations.
	AllowSentenceInitialFallback bool
}

func IsPlaceEntityType(entityType string) bool { return entitytype.Is(entityType, entitytype.Place) }

func isPlaceEntityType(entityType string) bool { return IsPlaceEntityType(entityType) }

// defaultGeocodeLookupBudget bounds the provider lookups one run may pay for.
// The observed German job issued 33 sequential Nominatim requests (1 req/s)
// from a blind capitalized-noun scan; the map budget is a handful of plates,
// so a small cap removes the storm without dropping a legitimate map.
const defaultGeocodeLookupBudget = 5

// enrichState is the run-scoped geography state: the positive answers already
// paid for and the lookups the requested cartographic level refused. A refusal
// is terminal for the run, so the retry frames never re-ask a provider for a
// place the map cannot use.
type enrichState struct {
	resolved map[string]capabilitygeocoding.Result
	refused_ map[string]struct{}
	// lookups counts provider calls (cache hits behind the adapter included)
	// and is capped per run. maxLookups overrides the default in tests.
	lookups    int
	maxLookups int
	// refusedNames holds the places already known to sit outside the requested
	// level (a place that arrived pre-geocoded at another scale). The level is
	// constant for the run and so is the scope of a name: neither the retry
	// frames nor the grounded-name pass may look it up again.
	refusedNames map[string]struct{}
}

// refusedName is the run-scoped identity of a name refused by the map level.
func refusedName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
}

func (s *enrichState) refuseName(name string) {
	key := refusedName(name)
	if s == nil || key == "" {
		return
	}
	if s.refusedNames == nil {
		s.refusedNames = make(map[string]struct{}, 1)
	}
	s.refusedNames[key] = struct{}{}
}

func (s *enrichState) nameRefused(name string) bool {
	if s == nil || len(s.refusedNames) == 0 {
		return false
	}
	_, ok := s.refusedNames[refusedName(name)]
	return ok
}

func (s *enrichState) refused(key string) bool {
	if s == nil || len(s.refused_) == 0 {
		return false
	}
	_, ok := s.refused_[key]
	return ok
}

// tryLookup reserves one provider lookup for the run. A false result means
// the budget is exhausted; callers skip the candidate instead of failing the
// job, because a missing optional map is not a generation error.
func (s *enrichState) tryLookup() bool {
	budget := defaultGeocodeLookupBudget
	if s != nil && s.maxLookups > 0 {
		budget = s.maxLookups
	}
	if s == nil {
		return true
	}
	if s.lookups >= budget {
		return false
	}
	s.lookups++
	return true
}

func (s *enrichState) refuse(key string) {
	if s == nil {
		return
	}
	if s.refused_ == nil {
		s.refused_ = make(map[string]struct{}, 1)
	}
	s.refused_[key] = struct{}{}
}

// outOfMapLevel reports whether an already-grounded place belongs to a
// different cartographic level than the requested map. Such a place is dropped
// before the lookup: a country pin on a city frame is not a candidate the
// geocoder could improve.
func outOfMapLevel(geo *scriptpkg.GeoCoordinate, level string) bool {
	if geo == nil || level == "" {
		return false
	}
	return !capabilitygeocoding.ScopeFitsLevel(geo.Scope, level)
}
func StripPersonNameMapCandidates(annotation *scriptpkg.SceneAnnotations, sceneText string) {
	stripPersonNameMapCandidates(annotation, sceneText)
}

// geocodePlaceAnnotations enriches the prepare branch's grounded scene
// annotations with validated WGS84 coordinates after explicit or configured
// automatic activation. Stable scene and
// annotation order makes request ordering deterministic; duplicate place
// spellings in a run share one lookup and the adapter's durable cache shares
// results across jobs. An enabled policy without an adapter, or an invalid
// provider result, fails closed rather than emitting a map from guessed data.
func Enrich(ctx context.Context, geocoder capabilitygeocoding.Geocoder, annotations map[int]*scriptpkg.SceneAnnotations, language string, options ...Options) error {
	if geocoder == nil {
		return fmt.Errorf("geocoding is enabled but no geocoder adapter is wired")
	}
	indices := sortedSceneIndexes(annotations)
	request := enrichRequest{geocoder: geocoder, language: language, personTokens: personNameTokens(annotations)}
	profiles := linguistics.DefaultProfilesOrNil()
	if profiles != nil {
		var err error
		request.exclusions, err = MapCandidateExclusionsFor(profiles, language)
		if err != nil {
			return fmt.Errorf("load map candidate exclusion lexicon: %w", err)
		}
	}
	if len(options) > 0 {
		constraint, err := capabilitygeocoding.ConstraintLevel(options[0].MapLevel)
		if err != nil {
			return fmt.Errorf("map level: %w", err)
		}
		request.level = constraint
		request.mapsOnly = options[0].MapsOnly
		request.allowSentenceInitialFallback = options[0].AllowSentenceInitialFallback
		request.sceneTexts = options[0].SceneTexts
		request.documentText = options[0].DocumentText
		if profiles == nil && request.mapsOnly {
			return fmt.Errorf("load map candidate exclusion lexicon: lexicon registry is not installed")
		}
	}
	state := &enrichState{resolved: make(map[string]capabilitygeocoding.Result)}
	for _, index := range indices {
		annotation := annotations[index]
		if annotation == nil {
			continue
		}
		policy := request.policy(state, annotation, index)
		refuseConflictingCityCountries(annotation, state)
		// The scene's own already-grounded places are the lookup context: a
		// homonymous name is disambiguated by the country/region the scene has
		// already certified, never by invented geography. The context grows as
		// coarse places resolve, so a later city lookup sees them.
		geoContext := sceneGeoContext(annotation)
		clearCityGeoConflictingWithExplicitCountry(annotation, geoContext)
		if err := enrichExplicitFollowingPlaceContext(ctx, geocoder, state, annotation, request.sceneTexts[index], request.documentText, language, index, &geoContext, request.personTokens); err != nil {
			return err
		}
		// Resolve explicit country/region context before rejecting a pre-geocoded
		// homonym by map level. Otherwise an incorrect city result (for example,
		// Nevada in Spain) is terminally refused before the source can correct it.
		policy.prefilterOutOfLevel(annotation)
		if err := request.enrichEntities(ctx, state, policy, annotation.PrimaryEntities, index, &geoContext); err != nil {
			return err
		}
		if err := request.enrichEntities(ctx, state, policy, annotation.SecondaryEntities, index, &geoContext); err != nil {
			return err
		}
		// A scene that grounds more than one country has no single correct
		// frame: "Roma, Torino e Parigi ... Italia ... Francia" resolves Italy
		// first, so the retry of Paris under countrycodes=it fails while Rome
		// is fine under it and lost under an unconstrained lookup. The "latest
		// country" is just the last mention, not a disambiguator: retry every
		// unresolved place against each country the scene already grounded,
		// then once without a constraint. A single-country scene keeps its one
		// frame, which is the disambiguating case (Springfield under the USA).
		retryFrames := sceneLookupFrames(annotation, geoContext)
		// A city can appear before its country in a scene ("Lisbona, in
		// Portogallo"). Its first lookup has no grounded context and may
		// correctly return ErrNoResult. Retry unresolved place annotations
		// after the full pass has adopted any country/region coordinates.
		if err := request.retryEntities(ctx, state, policy, annotation.PrimaryEntities, index, retryFrames, &geoContext); err != nil {
			return err
		}
		if err := request.retryEntities(ctx, state, policy, annotation.SecondaryEntities, index, retryFrames, &geoContext); err != nil {
			return err
		}
		if request.mapsOnly {
			if err := geocodeGroundedPlaceNames(ctx, geocoder, state, annotation, request.sceneTexts[index], request.documentText, language, request.level, index, &geoContext, request.personTokens, request.allowSentenceInitialFallback); err != nil {
				return err
			}
		}
	}
	return nil
}

// enrichExplicitFollowingPlaceContext uses an explicitly written place after
// an ambiguous name as a geocoding frame. For example, "Brooklyn, New York
// City" grounds New York before Brooklyn is looked up, so the provider cannot
// silently select a same-named locality in Ohio. The contextual place itself
// is resolved through the configured geocoder; no coordinates are guessed.
func enrichExplicitFollowingPlaceContext(ctx context.Context, geocoder capabilitygeocoding.Geocoder, state *enrichState, annotation *scriptpkg.SceneAnnotations, text, documentText, language string, sceneIndex int, geoContext *capabilitygeocoding.Context, personTokens map[string]struct{}) error {
	if annotation == nil || (strings.TrimSpace(text) == "" && strings.TrimSpace(documentText) == "") || geoContext == nil {
		return nil
	}
	for _, group := range [][]scriptpkg.AnnotatedEntity{annotation.PrimaryEntities, annotation.SecondaryEntities} {
		for i := range group {
			entity := &group[i]
			if !isPlaceEntityType(entity.Type) {
				continue
			}
			// The source document is authoritative when it has one explicit
			// qualifier. If it names the same homonym with multiple qualifiers,
			// use the qualifier that also appears in this scene; otherwise leave
			// the document-wide ambiguity unresolved instead of leaking the first
			// scene's context into every occurrence.
			documentContexts := explicitFollowingPlaceNames(documentText, entity.CanonicalName)
			contextName := ""
			if len(documentContexts) == 1 {
				contextName = documentContexts[0]
			} else if len(documentContexts) > 1 {
				sceneContext := explicitFollowingPlaceName(text, entity.CanonicalName)
				for _, candidate := range documentContexts {
					if strings.EqualFold(candidate, sceneContext) {
						contextName = candidate
						break
					}
				}
			} else {
				contextName = explicitFollowingPlaceName(text, entity.CanonicalName)
			}
			if contextName == "" {
				continue
			}
			groundedContext, err := resolveExplicitPlaceContext(ctx, geocoder, state, contextName, entity.CanonicalName, language, sceneIndex, *geoContext, personTokens)
			if err != nil {
				return err
			}
			if groundedContext == nil {
				continue
			}
			// Annotation providers may already attach coordinates to a homonym
			// before this explicit context is considered (Nevada, Spain; Brooklyn,
			// Ohio). Keep that point only when its country and region agree with the
			// place explicitly named after it. Otherwise the normal enrichment pass
			// must look the entity up again inside this grounded frame.
			if entity.Geo != nil && !geoMatchesExplicitContext(entity.Geo, groundedContext.Geo) {
				entity.Geo = nil
			}
			AdoptGeoContext(geoContext, groundedContext)
			if strings.TrimSpace(geoContext.Region) != "" || strings.TrimSpace(geoContext.CountryCode) != "" {
				return nil
			}
		}
	}
	return nil
}

// resolveExplicitPlaceContext geocodes the place written after an ambiguous
// name without applying the map's requested level. It returns a grounded
// entity so callers can apply the result to either shared scene context or a
// query-local copy.
func resolveExplicitPlaceContext(ctx context.Context, geocoder capabilitygeocoding.Geocoder, state *enrichState, contextName, placeName, language string, sceneIndex int, baseContext capabilitygeocoding.Context, personTokens map[string]struct{}) (*scriptpkg.AnnotatedEntity, error) {
	contextName = strings.TrimSpace(contextName)
	if contextName == "" || personNameToken(personTokens, contextName) {
		return nil, nil
	}
	lookupContext := placeLookupContext(contextName, language, &baseContext)
	key := GeocodeCacheKey(language, contextName, lookupContext)
	result, ok := state.resolved[key]
	if !ok {
		var err error
		result, err = geocoder.Geocode(ctx, capabilitygeocoding.Request{Query: contextName, Language: language, Context: lookupContext})
		if errors.Is(err, capabilitygeocoding.ErrNoResult) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("geocode explicit context %q for place %q in scene %d: %w", contextName, placeName, sceneIndex, err)
		}
		if err := result.Validate(); err != nil {
			return nil, fmt.Errorf("geocode explicit context %q returned invalid coordinates: %w", contextName, err)
		}
		if state.resolved == nil {
			state.resolved = make(map[string]capabilitygeocoding.Result)
		}
		state.resolved[key] = result
	}
	return &scriptpkg.AnnotatedEntity{CanonicalName: contextName, Type: "LOCATION", Geo: &scriptpkg.GeoCoordinate{
		Latitude: result.Latitude, Longitude: result.Longitude, DisplayName: result.DisplayName,
		Scope: result.Scope, Country: result.Country, CountryCode: result.CountryCode, AdminRegion: result.AdminRegion,
	}}, nil
}

func geoMatchesExplicitContext(geo, explicit *scriptpkg.GeoCoordinate) bool {
	if geo == nil || explicit == nil {
		return false
	}
	if code := strings.ToLower(strings.TrimSpace(explicit.CountryCode)); code != "" {
		if !strings.EqualFold(strings.TrimSpace(geo.CountryCode), code) {
			return false
		}
	} else if country := strings.TrimSpace(explicit.Country); country != "" {
		if !strings.EqualFold(strings.TrimSpace(geo.Country), country) {
			return false
		}
	}
	if region := strings.TrimSpace(explicit.AdminRegion); region != "" && !strings.EqualFold(strings.TrimSpace(geo.AdminRegion), region) {
		return false
	}
	return true
}

// explicitFollowingPlaceName returns the capitalized place phrase immediately
// after "<ambiguous place>,". The phrase is only a provider query; its result
// must still pass normal geocoder validation before it can affect a lookup.
func explicitFollowingPlaceName(text, place string) string {
	contexts := explicitFollowingPlaceNames(text, place)
	if len(contexts) == 0 {
		return ""
	}
	return contexts[0]
}

func explicitFollowingPlaceNames(text, place string) []string {
	place = strings.TrimSpace(place)
	if place == "" {
		return nil
	}
	lowerText, lowerPlace := strings.ToLower(text), strings.ToLower(place)
	searchFrom := 0
	seen := make(map[string]struct{})
	contexts := make([]string, 0, 2)
	for searchFrom < len(lowerText) {
		relative := strings.Index(lowerText[searchFrom:], lowerPlace)
		if relative < 0 {
			break
		}
		index := searchFrom + relative
		searchFrom = index + len(lowerPlace)
		suffix := strings.TrimLeft(text[searchFrom:], " \t")
		if !strings.HasPrefix(suffix, ",") {
			continue
		}
		suffix = strings.TrimLeft(suffix[1:], " \t")
		// Both editorial forms are common in Italian narration: "Cairo,
		// Egitto" and "Cairo, in Egitto". The locative preposition belongs
		// to the relationship, not to the geocoder query.
		if len(suffix) >= 3 && strings.EqualFold(suffix[:3], "in ") {
			suffix = strings.TrimLeft(suffix[3:], " \t")
		}
		if end := strings.IndexAny(suffix, ".;!?\n\r"); end >= 0 {
			suffix = suffix[:end]
		}
		match := strings.TrimSpace(capitalizedNameRE.FindString(suffix))
		if match != "" && strings.HasPrefix(strings.ToLower(suffix), strings.ToLower(match)) {
			key := strings.ToLower(match)
			if _, duplicate := seen[key]; !duplicate {
				seen[key] = struct{}{}
				contexts = append(contexts, match)
			}
		}
	}
	return contexts
}

// sceneLookupFrames lists the grounded lookup frames a retry may use, in order.
// An empty result means "keep the historical single lookup": a scene with one
// grounded country (or none) has nothing to choose between. Multi-country
// scenes return only their grounded frames; dropping the country constraint
// after those frames fail would turn an unresolved homonym into a guess.
func sceneLookupFrames(annotation *scriptpkg.SceneAnnotations, current capabilitygeocoding.Context) []capabilitygeocoding.Context {
	codes := sceneCountryCodes(annotation)
	if len(codes) <= 1 {
		return nil
	}
	frames := make([]capabilitygeocoding.Context, 0, len(codes)+1)
	for _, code := range codes {
		frame := capabilitygeocoding.Context{}
		if len(code) == 2 {
			frame.CountryCode = code
		} else {
			frame.Country = code
		}
		if frame == current {
			continue
		}
		frames = append(frames, frame)
	}
	return frames
}

// geocodeWithSceneFrames retries one unresolved place through the scene's
// grounded frames and stops at the first resolution. A multi-country scene
// never gets an unconstrained fallback: the selected frame must be supported
// by the scene's geographic evidence.
func geocodeWithSceneFrames(ctx context.Context, geocoder capabilitygeocoding.Geocoder, state *enrichState, entity *scriptpkg.AnnotatedEntity, sceneIndex int, language, level string, frames []capabilitygeocoding.Context, geoContext *capabilitygeocoding.Context) error {
	if len(frames) == 0 {
		return geocodeAnnotatedEntity(ctx, geocoder, state, entity, sceneIndex, language, level, geoContext)
	}
	for _, frame := range frames {
		attempt := frame
		if err := geocodeAnnotatedEntity(ctx, geocoder, state, entity, sceneIndex, language, level, &attempt); err != nil {
			return err
		}
		if entity.Geo != nil {
			AdoptGeoContext(geoContext, entity)
			return nil
		}
	}
	return nil
}

// sceneCountryCodes returns the distinct countries the scene has already
// grounded. Codes are preferred because they are language independent; a hit
// without an ISO code still counts through its country name so a provider that
// omits the code does not hide a multi-country scene.
func sceneCountryCodes(annotation *scriptpkg.SceneAnnotations) []string {
	if annotation == nil {
		return nil
	}
	seen := make(map[string]struct{})
	codes := make([]string, 0, 2)
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		if entity.Geo == nil {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
		if key == "" {
			key = strings.ToLower(strings.Join(strings.Fields(entity.Geo.Country), " "))
		}
		if key == "" {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		codes = append(codes, key)
	}
	return codes
}

// personNameTokens captures grounded people across the whole script. A
// location tag for a surname in a later scene ("Washington filed a
// complaint") must not become Washington, DC when the person was identified
// as Desiree Washington in an earlier scene.
func personNameTokens(annotations map[int]*scriptpkg.SceneAnnotations) map[string]struct{} {
	tokens := make(map[string]struct{})
	for _, annotation := range annotations {
		if annotation == nil {
			continue
		}
		for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
			if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
				continue
			}
			for _, part := range strings.Fields(strings.ToLower(strings.TrimSpace(entity.CanonicalName))) {
				if part != "" {
					tokens[part] = struct{}{}
				}
			}
		}
	}
	return tokens
}

func personNameToken(tokens map[string]struct{}, candidate string) bool {
	name := strings.ToLower(strings.TrimSpace(candidate))
	if name == "" || strings.Contains(name, " ") {
		return false
	}
	_, ok := tokens[name]
	return ok
}

// sceneGeoContext derives the lookup context from the scene's own grounded
// places: the country and region names already carrying certified coordinates
// in this annotation. Nothing is inferred or invented — an entity without Geo
// contributes no hint.
func sceneGeoContext(annotation *scriptpkg.SceneAnnotations) capabilitygeocoding.Context {
	var ctx capabilitygeocoding.Context
	if annotation == nil {
		return ctx
	}
	entities := append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...)
	// Explicit country/region annotations outrank the countries attached to
	// city lookups. A stale city cache hit must not become the scene's frame
	// before an independently grounded country mention is considered.
	for _, entity := range entities {
		if entity.Geo == nil || !strings.EqualFold(strings.TrimSpace(entity.Geo.Scope), "country") {
			continue
		}
		countryCode := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
		if ctx.CountryCode != "" && countryCode != "" && ctx.CountryCode != countryCode {
			return capabilitygeocoding.Context{}
		}
		if ctx.CountryCode == "" {
			ctx.CountryCode = countryCode
			ctx.Country = strings.TrimSpace(entity.Geo.Country)
			if ctx.Country == "" {
				ctx.Country = strings.TrimSpace(entity.CanonicalName)
			}
		}
	}
	if ctx.CountryCode != "" || ctx.Country != "" {
		return ctx
	}
	cityCountries := make(map[string]struct{})
	for _, entity := range entities {
		if entity.Geo != nil && strings.EqualFold(strings.TrimSpace(entity.Geo.Scope), "city") {
			code := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
			if code != "" {
				cityCountries[code] = struct{}{}
			}
		}
	}
	if len(cityCountries) > 1 {
		return capabilitygeocoding.Context{}
	}
	for _, entity := range entities {
		if entity.Geo == nil {
			continue
		}
		// A grounded city also grounds its country: use the provider's
		// addressed country as context for the namesakes that follow, even
		// when the scene never spelled the country out.
		if ctx.CountryCode == "" && strings.TrimSpace(entity.Geo.CountryCode) != "" {
			ctx.CountryCode = strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
		}
		if ctx.Country == "" && strings.TrimSpace(entity.Geo.Country) != "" {
			ctx.Country = strings.TrimSpace(entity.Geo.Country)
		}
		if ctx.Region == "" && strings.TrimSpace(entity.Geo.AdminRegion) != "" {
			ctx.Region = strings.TrimSpace(entity.Geo.AdminRegion)
		}
		name := strings.TrimSpace(entity.CanonicalName)
		if name == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(entity.Geo.Scope)) {
		case "country":
			if strings.TrimSpace(ctx.Country) == "" {
				ctx.Country = name
			}
		case "region":
			if strings.TrimSpace(ctx.Region) == "" {
				ctx.Region = name
			}
		}
	}
	return ctx
}

// refuseConflictingCityCountries omits city pins when pre-geocoded city
// results in one scene disagree on country and the scene has no explicit
// country annotation to resolve the conflict. Provider order and cache order
// are not geographic evidence, so none of these points is safe to render.
func refuseConflictingCityCountries(annotation *scriptpkg.SceneAnnotations, state *enrichState) {
	if annotation == nil || state == nil {
		return
	}
	explicitCountries := make(map[string]struct{})
	cityCountries := make(map[string]struct{})
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), annotation.PrimaryEntities...), annotation.SecondaryEntities...) {
		if entity.Geo == nil {
			continue
		}
		code := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
		switch strings.ToLower(strings.TrimSpace(entity.Geo.Scope)) {
		case "country":
			if code != "" {
				explicitCountries[code] = struct{}{}
			}
		case "city":
			if code != "" {
				cityCountries[code] = struct{}{}
			}
		}
	}
	if len(explicitCountries) != 0 || len(cityCountries) < 2 {
		return
	}
	for _, entities := range [][]scriptpkg.AnnotatedEntity{annotation.PrimaryEntities, annotation.SecondaryEntities} {
		for index := range entities {
			entity := &entities[index]
			if entity.Geo == nil || !strings.EqualFold(strings.TrimSpace(entity.Geo.Scope), "city") {
				continue
			}
			state.refuseName(entity.CanonicalName)
			entity.Geo = nil
		}
	}
}

// clearCityGeoConflictingWithExplicitCountry removes a cached/provider city
// point that contradicts the one explicit country grounded in the scene. The
// normal enrichment pass then performs a country-scoped lookup; if that lookup
// cannot establish the identity, the place stays unlocated and cannot produce
// a map pin.
func clearCityGeoConflictingWithExplicitCountry(annotation *scriptpkg.SceneAnnotations, context capabilitygeocoding.Context) {
	if annotation == nil || strings.TrimSpace(context.CountryCode) == "" {
		return
	}
	for _, entities := range [][]scriptpkg.AnnotatedEntity{annotation.PrimaryEntities, annotation.SecondaryEntities} {
		for index := range entities {
			entity := &entities[index]
			if entity.Geo == nil || !strings.EqualFold(strings.TrimSpace(entity.Geo.Scope), "city") {
				continue
			}
			countryCode := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
			if countryCode != "" && countryCode != strings.ToLower(strings.TrimSpace(context.CountryCode)) {
				entity.Geo = nil
			}
		}
	}
}

// adoptGeoContext lets a freshly resolved coarse place (country/region)
// disambiguate the finer lookups that follow it in the same scene.
func AdoptGeoContext(ctx *capabilitygeocoding.Context, entity *scriptpkg.AnnotatedEntity) {
	if ctx == nil || entity == nil || entity.Geo == nil {
		return
	}
	// Any resolved place carries a grounded country. Adopt the LATEST one:
	// a scene can name several countries ("Italia, poi la Francia"), and
	// keeping the first would constrain every later lookup to the wrong
	// country. A country change also invalidates the previous region.
	country := strings.TrimSpace(entity.Geo.Country)
	countryCode := strings.ToLower(strings.TrimSpace(entity.Geo.CountryCode))
	countryChanged := country != "" && ctx.Country != "" && !strings.EqualFold(strings.TrimSpace(ctx.Country), country)
	if ctx.CountryCode != "" && countryCode != "" && ctx.CountryCode != countryCode {
		countryChanged = true
	}
	if countryChanged {
		ctx.Region = ""
	}
	if country != "" {
		ctx.Country = country
	}
	if countryCode != "" {
		ctx.CountryCode = countryCode
	}
	if region := strings.TrimSpace(entity.Geo.AdminRegion); region != "" {
		ctx.Region = region
	}
	name := strings.TrimSpace(entity.CanonicalName)
	if name == "" {
		return
	}
	switch strings.ToLower(strings.TrimSpace(entity.Geo.Scope)) {
	case "country":
		// A country result is the frame for the finer names that follow.
		if country == "" {
			ctx.Country = name
		}
		ctx.Region = ""
	case "region":
		ctx.Region = name
	}
}

// geocodeCacheKey identifies one lookup INCLUDING its grounded context: the
// same name under two different contexts must never share one cached answer.
func GeocodeCacheKey(language, name string, geoContext capabilitygeocoding.Context) string {
	key := strings.ToLower(strings.TrimSpace(language)) + "\x00" + strings.ToLower(name)
	if !geoContext.IsZero() {
		key += "\x00" + geoContext.Key()
	}
	return key
}
