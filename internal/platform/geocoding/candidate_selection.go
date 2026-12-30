package geocoding

import (
	"strings"

	capgeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
)

// crossRegionExactBoost prefers the regionally named state boundary over a
// same-name municipality in another state. It stays below ambiguityMargin so it
// decides a near-tie rather than manufacturing a lead.
const crossRegionExactBoost = 0.20

// scoredHit is one accepted-by-name provider candidate with the evidence that
// decided its rank: the grounded-context bonus, the city-level specificity and
// the exact regional identity of the same-name state.
type scoredHit struct {
	hit         searchHit
	score       float64
	matched     string
	ctxDecided  bool
	cityLevel   bool
	regionExact bool
	regionMatch bool
	region      string
}

// scoreCandidateHits rejects the candidates that no context may recover — a
// contradicting country code and a hit that does not carry the queried name —
// and scores the rest.
func scoreCandidateHits(query string, ctx capgeocoding.Context, hits []searchHit, wantRegion string) []scoredHit {
	scoredHits := make([]scoredHit, 0, len(hits))
	queryPlace := normalizePlaceToken(strings.Split(query, ",")[0])
	for _, hit := range hits {
		// A hard country constraint is useful only when the provider supplies
		// the country identity to verify. Missing metadata is not evidence that
		// a candidate belongs to the requested country.
		if strings.TrimSpace(ctx.CountryCode) != "" && strings.TrimSpace(hit.Address["country_code"]) == "" {
			continue
		}
		// The country code is grounded context, not a ranking hint: a single
		// foreign namesake (Pavia, Sweden in an Italian scene) must be
		// refused, never accepted just because it is the only provider hit.
		if contextCountryContradicts(ctx, hit.Address["country_code"]) {
			continue
		}
		// A candidate that does not carry the queried name is not a match at
		// all. Grounded context may choose between namesakes (Paris, Texas vs
		// Paris, France); it must never turn a different place into the pin.
		// Live failure: "Roma" scoped by a scene that also mentions Libia was
		// accepted as a Tripoli street whose Arabic name transliterates to
		// Roma, because the country-context bonus alone cleared the threshold
		// and there was no runner-up.
		if !nameMatches(query, hit) {
			continue
		}
		scoredHits = append(scoredHits, scoreCandidateHit(ctx, hit, wantRegion, queryPlace))
	}
	return scoredHits
}

// scoreCandidateHit scores one accepted-by-name candidate. Every bonus is
// grounded evidence: the exact region, the structural specificity of a city
// boundary, the scene's country and region, the provider importance and the
// place rank.
func scoreCandidateHit(ctx capgeocoding.Context, hit searchHit, wantRegion, queryPlace string) scoredHit {
	s := scoredHit{hit: hit, score: baseScore + nameMatchScore, matched: "name"}
	s.region = normalizePlaceToken(firstNonBlank(hit.Address["state"], hit.Address["region"], hit.Address["province"]))
	s.regionMatch = wantRegion != "" && s.region == wantRegion
	s.regionExact = s.region != "" && s.region == queryPlace &&
		(strings.EqualFold(hit.Addresstype, "state") || strings.EqualFold(hit.Addresstype, "region"))
	// Nominatim often returns both a city's administrative boundary and a
	// same-name county. Prefer the city-level result when the requested name
	// exactly matches it: a structural specificity signal, not a guess based
	// on provider ordering or importance alone.
	if isCityLevelAddresstype(hit.Addresstype) {
		s.score += cityLevelScore
		s.cityLevel = true
	}
	if contextMatchesCountry(ctx, hit) {
		s.score += countryMatchScore
		s.ctxDecided = true
	}
	if contextMatchesRegion(ctx, hit) {
		s.score += regionMatchScore
		s.ctxDecided = true
	}
	if hit.Importance > 0 {
		importance := hit.Importance
		if importance > 1 {
			importance = 1
		}
		s.score += importanceScore * importance
	}
	s.score += placeRankScore(hit.PlaceRank)
	return s
}

// isCityLevelAddresstype reports the addresstypes that identify a city
// boundary rather than a same-name county or province.
func isCityLevelAddresstype(addresstype string) bool {
	return strings.EqualFold(addresstype, "city") ||
		strings.EqualFold(addresstype, "town") ||
		strings.EqualFold(addresstype, "municipality")
}

// placeRankScore rewards broader, more prominent place identities. Rank 15
// identifies the Italian capital; rank 16 includes town-level namesakes such as
// Roma, Texas. The bands stay separated enough that the actual Roma response
// is not rejected as a near-tie, while candidates within one band still need
// context or a meaningful importance lead.
func placeRankScore(rank int) float64 {
	switch {
	case rank > 0 && rank <= 15:
		return 0.30
	case rank > 0 && rank <= 16:
		return 0.15
	case rank > 0 && rank <= 18:
		return 0.05
	}
	return 0
}

// hasCrossRegionCityNamesake reports a same-name municipality in another
// region next to an exactly named regional boundary.
func hasCrossRegionCityNamesake(scoredHits []scoredHit) bool {
	for _, candidate := range scoredHits {
		if !candidate.cityLevel || candidate.region == "" {
			continue
		}
		for _, regional := range scoredHits {
			if regional.regionExact && candidate.region != regional.region {
				return true
			}
		}
	}
	return false
}

// narrowScoredByGroundedRegion keeps the namesakes inside the grounded region.
// When none is inside it, one other region is the answer (that region is the
// only place with this name) and several other regions are a genuine homonym,
// which is reported as a refusal through decided=false.
func narrowScoredByGroundedRegion(scoredHits []scoredHit, wantRegion string) ([]scoredHit, bool) {
	if wantRegion == "" {
		return scoredHits, true
	}
	inRegion := make([]scoredHit, 0, len(scoredHits))
	for _, candidate := range scoredHits {
		if candidate.regionMatch {
			inRegion = append(inRegion, candidate)
		}
	}
	if len(inRegion) > 0 {
		// The grounded region says which namesake the scene means.
		return inRegion, true
	}
	regions := make(map[string]struct{}, len(scoredHits))
	for _, candidate := range scoredHits {
		if candidate.region != "" {
			regions[candidate.region] = struct{}{}
		}
	}
	if len(regions) > 1 {
		// Same-name places in several other regions and none in the grounded
		// one: a genuine homonym, so refuse rather than pick.
		return nil, false
	}
	// Every candidate agrees on one other region: that region is the only
	// place with this name, so it must not be vetoed.
	return scoredHits, true
}

// scoredHitSortLess is the stable ranking: score first, then the exact
// regional name against a cross-region city namesake, then the more specific
// city boundary over the same-name county. Without the city tie-break the
// clamp at 1.0 leaves provider order to decide (Pavia county precedes Pavia
// city) and the ambiguity rule then refuses a place that can be pinned.
func scoredHitSortLess(a, b scoredHit, hasCrossRegionCityNamesake bool) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if hasCrossRegionCityNamesake && a.regionExact != b.regionExact {
		return a.regionExact
	}
	return a.cityLevel && !b.cityLevel
}

// ambiguousRunnerUp reports a near-tie the runner-up still earns: a clear
// score lead decides, otherwise grounded context or a more specific city-level
// result may decide. Two equally specific namesakes with no context are
// refused, not guessed.
func ambiguousRunnerUp(top, runnerUp scoredHit, margin float64, hasCrossRegionCityNamesake bool) bool {
	if margin >= ambiguityMargin {
		return false
	}
	if top.ctxDecided && !runnerUp.ctxDecided {
		return false
	}
	if top.cityLevel && !runnerUp.cityLevel {
		return false
	}
	if hasCrossRegionCityNamesake && top.regionExact && !runnerUp.regionExact {
		return false
	}
	return true
}
