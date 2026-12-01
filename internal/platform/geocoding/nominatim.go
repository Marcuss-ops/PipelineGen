// Package geocoding provides PipelineGen's Nominatim adapter. The public
// Nominatim server is a low-volume shared service: every request is paced to
// at most one per second per adapter instance, carries an identifying
// User-Agent, and positive results are cached on disk before reuse. The caller
// owns explicit opt-in; this adapter does not start background lookups.
package geocoding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	capgeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

const (
	defaultNominatimURL = "https://nominatim.openstreetmap.org/search"
	maxResponseBytes    = 1 << 20
	// negativeCacheTTL bounds how long a certified no-result is reused. Places
	// are static, but a provider outage or a name the extractor will never fix
	// must not poison the cache forever; 15 minutes absorbs the retry frames of
	// one run and back-to-back jobs without delaying a corrected lookup by a
	// day.
	negativeCacheTTL = 15 * time.Minute
)

// NominatimConfig controls the replaceable Nominatim-compatible endpoint.
type NominatimConfig struct {
	// BaseURL is the Search endpoint. It is configurable so an operator can
	// switch to a self-hosted or third-party compatible service without a
	// code change. Empty selects the public OSM endpoint.
	BaseURL string
	// UserAgent must identify the application and provide a contact address
	// or URL for production use; a stock HTTP-library User-Agent is not used.
	UserAgent string
	// CacheDir is a durable local directory. Empty is rejected rather than
	// silently turning repeated requests into shared-service load.
	CacheDir string
	// HTTPClient is an optional test/transport seam. Nil uses a bounded client.
	HTTPClient *http.Client
	// MinimumInterval is configurable for private test endpoints. Public
	// Nominatim's policy requires no more than one request per second.
	MinimumInterval time.Duration
}

// Nominatim implements the neutral Geocoder contract.
type Nominatim struct {
	baseURL         string
	userAgent       string
	cacheDir        string
	client          *http.Client
	minimumInterval time.Duration
	mu              sync.Mutex
	lastRequest     time.Time
	// retryOptions bounds the retries of one search against a transient
	// provider failure. Tests shrink the backoff; production keeps a short,
	// bounded wait so one Nominatim timeout no longer fails an entire job.
	retryOptions retry.Options
}

// NewNominatim validates production identity/cache configuration and creates
// the cache directory. It does not make a network request.
func NewNominatim(cfg NominatimConfig) (*Nominatim, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = defaultNominatimURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, fmt.Errorf("nominatim: base URL must be an absolute http(s) URL")
	}
	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		return nil, fmt.Errorf("nominatim: identifying user agent is required")
	}
	cacheDir := strings.TrimSpace(cfg.CacheDir)
	if cacheDir == "" {
		return nil, fmt.Errorf("nominatim: durable cache directory is required")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("nominatim: create cache directory: %w", err)
	}
	minimumInterval := cfg.MinimumInterval
	if minimumInterval == 0 {
		minimumInterval = time.Second
	}
	if minimumInterval < 0 {
		return nil, fmt.Errorf("nominatim: minimum interval cannot be negative")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &Nominatim{
		baseURL: baseURL, userAgent: userAgent, cacheDir: cacheDir,
		client: client, minimumInterval: minimumInterval,
		retryOptions: retry.Options{
			MaxAttempts:    3,
			InitialBackoff: 300 * time.Millisecond,
			MaxBackoff:     2 * time.Second,
			BackoffFactor:  2,
			JitterFraction: 0.25,
			IsRetryable:    isRetryableNominatimError,
		},
	}, nil
}

var _ capgeocoding.Geocoder = (*Nominatim)(nil)

// Geocode searches one grounded place name. Ambiguous names are resolved
// against the request's grounded geographic context and refused (ErrNoResult)
// when no candidate passes the disambiguation criteria. Validated positive
// hits and certified no-results are cached, keyed by normalized (language,
// query, context, level); transport/HTTP failures are never cached, so a
// retry after an outage remains possible. A no-result entry expires after
// negativeCacheTTL because it is an answer about the provider's data, not a
// permanent fact about the name.
func (n *Nominatim) Geocode(ctx context.Context, request capgeocoding.Request) (capgeocoding.Result, error) {
	if n == nil {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: adapter is nil")
	}
	req, err := capgeocoding.NormalizeRequest(request)
	if err != nil {
		return capgeocoding.Result{}, err
	}
	cachePath := n.cachePath(req)
	cached, classified, noResult, ok, err := readCached(cachePath)
	if err != nil {
		return capgeocoding.Result{}, err
	}
	if ok && noResult {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: cached no-result for %q: %w", req.Query, capgeocoding.ErrNoResult)
	}
	if ok && (cached.Scope != "" || classified) && !(cached.Scope == "city" && strings.TrimSpace(cached.AdminRegion) == "") {
		// A cached answer that contradicts the grounded country is a stale
		// homonym ("Pavia" cached as the Stockholm locality in an Italian
		// scene). Treat it as a miss and re-resolve instead of pinning the
		// map on the wrong country forever.
		if !contextCountryContradicts(req.Context, cached.CountryCode) {
			return cached, nil
		}
	}
	// Pre-scope cache entries predate geographic-level zooms. Refresh them
	// once so city/country/region classification reaches the map planner.
	// Entries the classifier has already inspected keep their Scope-less value
	// (an endpoint may legitimately omit addresstype), so the refresh happens
	// once per entry instead of on every read.

	query, err := url.Parse(n.baseURL)
	if err != nil {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: parse endpoint: %w", err)
	}
	values := query.Query()
	values.Set("q", req.Query)
	values.Set("format", "jsonv2")
	// Fetch SEVERAL candidates: with limit=1 the adapter cannot see that a
	// name is ambiguous, and the first provider hit silently becomes the map.
	values.Set("limit", fmt.Sprintf("%d", nominatimCandidateLimit))
	values.Set("accept-language", req.Language)
	values.Set("addressdetails", "1")
	// Grounded country context narrows the provider itself, so a namesake in
	// another country never enters the candidate set. The scoring filter below
	// remains the fail-closed backstop for adapters/endpoints that ignore it.
	if code := strings.ToLower(strings.TrimSpace(req.Context.CountryCode)); code != "" {
		values.Set("countrycodes", code)
	}
	// The requested map level narrows the provider itself: a country-level map
	// asks for featureType=country, so a city name never comes back and no
	// downstream stage has to discard a coordinate the map could not use.
	// Nominatim owns the parameter name (camelCase) and the value vocabulary.
	if featureType := nominatimFeatureType(req.Level); featureType != "" {
		values.Set("featureType", featureType)
	}
	query.RawQuery = values.Encode()
	// A transient provider failure (timeout, 429, 5xx) is retried with bounded
	// backoff INSIDE this lookup: the alternative is losing an entire render job
	// to one unanswerable HTTP request (measured on r106, 2026-11-03). The
	// cache is still written only for a validated positive hit, so an outage
	// never poisons the cache.
	body, err := retry.DoWithValue(ctx, func() ([]byte, error) {
		return n.fetchSearch(ctx, query.String())
	}, n.retryOptions)
	if err != nil {
		return capgeocoding.Result{}, err
	}
	var hits []searchHit
	if err := json.Unmarshal(body, &hits); err != nil {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: decode response: %w", err)
	}
	if len(hits) == 0 {
		if cacheErr := writeNegativeCached(cachePath, req.Context); cacheErr != nil {
			return capgeocoding.Result{}, cacheErr
		}
		return capgeocoding.Result{}, fmt.Errorf("nominatim: no result for grounded place %q: %w", req.Query, capgeocoding.ErrNoResult)
	}
	best, score, rationale, ok := selectCandidate(req.Query, req.Context, hits)
	if !ok {
		// Ambiguous and no grounded context resolves it: refuse rather than
		// silently pin the map on an arbitrary namesake.
		if cacheErr := writeNegativeCached(cachePath, req.Context); cacheErr != nil {
			return capgeocoding.Result{}, cacheErr
		}
		return capgeocoding.Result{}, fmt.Errorf("nominatim: grounded place %q is ambiguous across %d candidates and no grounded context resolves it: %w",
			req.Query, len(hits), capgeocoding.ErrNoResult)
	}
	var result capgeocoding.Result
	if _, err := fmt.Sscan(best.Latitude, &result.Latitude); err != nil {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: invalid latitude: %w", err)
	}
	if _, err := fmt.Sscan(best.Longitude, &result.Longitude); err != nil {
		return capgeocoding.Result{}, fmt.Errorf("nominatim: invalid longitude: %w", err)
	}
	result.DisplayName = best.DisplayName
	result.Scope = classifyScope(req.Query, best.Category, best.Type, best.Addresstype, best.Address)
	// Fail closed when the endpoint ignored featureType (self-hosted builds and
	// compatible proxies differ): an answer at another scale is not a usable
	// pin, and it must not be cached as one either.
	if req.Level != "" && !capgeocoding.ScopeFitsLevel(result.Scope, req.Level) {
		if cacheErr := writeNegativeCached(cachePath, req.Context); cacheErr != nil {
			return capgeocoding.Result{}, cacheErr
		}
		return capgeocoding.Result{}, fmt.Errorf("nominatim: grounded place %q resolves at scope %q, outside the requested %s level: %w",
			req.Query, result.Scope, req.Level, capgeocoding.ErrNoResult)
	}
	result.Country = strings.TrimSpace(best.Address["country"])
	result.CountryCode = strings.ToLower(strings.TrimSpace(best.Address["country_code"]))
	result.AdminRegion = firstNonBlank(best.Address["state"], best.Address["region"], best.Address["province"])
	result.Provider = n.providerIdentity()
	result.PlaceID = best.PlaceID.String()
	result.Score = score
	result.Rationale = rationale
	if err := result.Validate(); err != nil {
		return capgeocoding.Result{}, err
	}
	if err := writeCached(cachePath, result, req.Context); err != nil {
		return capgeocoding.Result{}, err
	}
	return result, nil
}

// fetchSearch performs one paced search request. Transient transport and HTTP
// failures keep their type so Geocode's retry loop can tell them apart from a
// terminal client error; the request is rebuilt per attempt because a Request
// is single-use.
func (n *Nominatim) fetchSearch(ctx context.Context, endpoint string) ([]byte, error) {
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("nominatim: build request: %w", err)
	}
	httpRequest.Header.Set("User-Agent", n.userAgent)
	httpRequest.Header.Set("Accept", "application/json")

	if err := n.waitForPermit(ctx); err != nil {
		return nil, err
	}
	response, err := n.client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("nominatim: request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, &nominatimHTTPError{StatusCode: response.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("nominatim: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("nominatim: response exceeds %d bytes", maxResponseBytes)
	}
	return body, nil
}

// nominatimHTTPError carries the status code so retryability is a property of
// the response, not of its message string.
type nominatimHTTPError struct{ StatusCode int }

func (e *nominatimHTTPError) Error() string {
	return fmt.Sprintf("nominatim: search returned HTTP %d", e.StatusCode)
}

// IsRetryable marks only the statuses a later attempt can plausibly fix:
// request timeout, throttling and server-side failures. 400/404 and the rest
// of the client-error family are terminal.
func (e *nominatimHTTPError) IsRetryable() bool {
	switch {
	case e.StatusCode == http.StatusRequestTimeout, e.StatusCode == http.StatusTooEarly:
		return true
	case e.StatusCode == http.StatusTooManyRequests:
		return true
	case e.StatusCode >= 500:
		return true
	default:
		return false
	}
}

// isRetryableNominatimError classifies a failed fetch for the bounded retry
// loop. It is fully typed: a RetryableError (the HTTP status carrier) or a
// net.Error that reports a timeout/temporary transport failure. A canceled
// caller context is not retryable.
func isRetryableNominatimError(err error) bool {
	if err == nil {
		return false
	}
	var retryable retry.RetryableError
	if errors.As(err, &retryable) {
		return retryable.IsRetryable()
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout() || netErr.Temporary()
	}
	return false
}

// nominatimCandidateLimit is how many provider candidates the adapter fetches
// to SEE an ambiguity. It bounds the disambiguation input only; exactly one
// result is ever accepted.
const nominatimCandidateLimit = 5

// searchHit is one provider candidate. PlaceID and Importance are optional in
// compatible endpoints, so both tolerate absence.
type searchHit struct {
	PlaceID     json.Number       `json:"place_id"`
	Name        string            `json:"name"`
	Latitude    string            `json:"lat"`
	Longitude   string            `json:"lon"`
	DisplayName string            `json:"display_name"`
	Category    string            `json:"category"`
	Type        string            `json:"type"`
	Addresstype string            `json:"addresstype"`
	Importance  float64           `json:"importance"`
	PlaceRank   int               `json:"place_rank"`
	Address     map[string]string `json:"address"`
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// Disambiguation scoring. A candidate must clear acceptanceScore to be
// eligible at all; between candidates the winner must either lead by
// ambiguityMargin or win on grounded context the runner-up lacks.
const (
	baseScore         = 0.50
	nameMatchScore    = 0.25
	countryMatchScore = 0.15
	regionMatchScore  = 0.10
	cityLevelScore    = 0.12
	importanceScore   = 0.10
	acceptanceScore   = 0.50
	ambiguityMargin   = 0.08
)

// selectCandidate scores every provider hit and returns the accepted one.
// ok is false when the name is ambiguous and neither score margin nor the
// grounded geographic context decides it — that is a certified refusal, not a
// guess.
//
// The grounded region NARROWS the candidate set among same-name places; it
// does not veto a name outright. Once a city in a state has grounded the
// scene, a same-country namesake from another state is not an acceptable
// fallback ("Canterbury" in an Indianapolis scene stays in Indiana). But a
// scene can legitimately name a second city in another region ("Milano …
// Firenze"): when every candidate for that name agrees on a region other than
// the grounded one, there is no namesake to choose between, so the sole
// region is the answer instead of a refusal that would drop the place.
func selectCandidate(query string, ctx capgeocoding.Context, hits []searchHit) (searchHit, float64, string, bool) {
	type scored struct {
		hit         searchHit
		score       float64
		matched     string
		ctxDecided  bool
		cityLevel   bool
		regionExact bool
		regionMatch bool
		region      string
	}
	wantRegion := normalizePlaceToken(ctx.Region)
	scoredHits := make([]scored, 0, len(hits))
	for _, hit := range hits {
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
		s := scored{hit: hit, score: baseScore}
		s.score += nameMatchScore
		s.matched = "name"
		s.region = normalizePlaceToken(firstNonBlank(hit.Address["state"], hit.Address["region"], hit.Address["province"]))
		s.regionMatch = wantRegion != "" && s.region == wantRegion
		queryPlace := normalizePlaceToken(strings.Split(query, ",")[0])
		s.regionExact = s.region != "" && s.region == queryPlace &&
			(strings.EqualFold(hit.Addresstype, "state") || strings.EqualFold(hit.Addresstype, "region"))
		// Nominatim often returns both a city's administrative boundary and a
		// same-name county. Prefer the city-level result when the requested
		// name exactly matches it; this is a structural specificity signal,
		// not a guess based on provider ordering or importance alone.
		if strings.EqualFold(hit.Addresstype, "city") ||
			strings.EqualFold(hit.Addresstype, "town") ||
			strings.EqualFold(hit.Addresstype, "municipality") {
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
		// Lower Nominatim place_rank values represent broader, more prominent
		// place identities. Rank 15 identifies the Italian capital; rank 16
		// includes town-level namesakes such as Roma, Texas. Keep the bands
		// separate enough that the actual Roma response is not rejected as a
		// near-tie, while candidates within the same rank still need context or
		// a meaningful importance lead.
		if hit.PlaceRank > 0 && hit.PlaceRank <= 15 {
			s.score += 0.30
		} else if hit.PlaceRank <= 16 && hit.PlaceRank > 0 {
			s.score += 0.15
		} else if hit.PlaceRank <= 18 && hit.PlaceRank > 0 {
			s.score += 0.05
		}
		scoredHits = append(scoredHits, s)
	}
	if len(scoredHits) == 0 {
		return searchHit{}, 0, "", false
	}
	// A same-name municipality in a different state can outrank a state
	// boundary by Nominatim importance (Indiana, PA vs Indiana, US). When the
	// query itself names that state, prefer its regional result. Cities within
	// their own state (New York, NY) retain the normal city preference.
	hasCrossRegionCityNamesake := false
	for _, candidate := range scoredHits {
		if !candidate.cityLevel || candidate.region == "" {
			continue
		}
		for _, regional := range scoredHits {
			if regional.regionExact && candidate.region != regional.region {
				hasCrossRegionCityNamesake = true
				break
			}
		}
	}
	if hasCrossRegionCityNamesake {
		for i := range scoredHits {
			if scoredHits[i].regionExact {
				scoredHits[i].score += 0.20
			}
		}
	}
	if wantRegion != "" {
		inRegion := make([]scored, 0, len(scoredHits))
		for _, candidate := range scoredHits {
			if candidate.regionMatch {
				inRegion = append(inRegion, candidate)
			}
		}
		if len(inRegion) > 0 {
			// The grounded region says which namesake the scene means.
			scoredHits = inRegion
		} else {
			regions := make(map[string]struct{}, len(scoredHits))
			for _, candidate := range scoredHits {
				if candidate.region != "" {
					regions[candidate.region] = struct{}{}
				}
			}
			if len(regions) > 1 {
				// Same-name places in several other regions and none in the
				// grounded one: a genuine homonym, so refuse rather than pick.
				return searchHit{}, 0, "", false
			}
			// Every candidate agrees on one other region: that region is the
			// only place with this name, so it must not be vetoed.
		}
	}
	// Stable ranking: ties keep provider order, so the decision is
	// deterministic for identical responses.
	sort.SliceStable(scoredHits, func(i, j int) bool {
		if scoredHits[i].score != scoredHits[j].score {
			return scoredHits[i].score > scoredHits[j].score
		}
		if hasCrossRegionCityNamesake && scoredHits[i].regionExact != scoredHits[j].regionExact {
			return scoredHits[i].regionExact
		}
		// Equal scores: the city boundary of a name is strictly more specific
		// than the county/province of the same name. Without this tie-break the
		// clamp at 1.0 leaves provider order to decide (Pavia county precedes
		// Pavia city), and the ambiguity rule then refuses a place we can pin.
		return scoredHits[i].cityLevel && !scoredHits[j].cityLevel
	})
	top := scoredHits[0]
	if top.score < acceptanceScore {
		return searchHit{}, 0, "", false
	}
	margin := 0.0
	if len(scoredHits) > 1 {
		margin = top.score - scoredHits[1].score
		// A clear lead decides; otherwise grounded context or a more specific
		// city-level result may decide. Two equally specific namesakes with no
		// context are refused.
		if margin < ambiguityMargin &&
			(!top.ctxDecided || scoredHits[1].ctxDecided) &&
			(!top.cityLevel || scoredHits[1].cityLevel) &&
			(!hasCrossRegionCityNamesake || !top.regionExact || scoredHits[1].regionExact) {
			return searchHit{}, 0, "", false
		}
	}
	rationale := fmt.Sprintf("candidates=%d score=%.2f margin=%.2f match=%s context_decided=%t",
		len(scoredHits), top.score, margin, orNone(top.matched), top.ctxDecided)
	confidence := top.score
	if confidence > 1 {
		confidence = 1
	}
	return top.hit, confidence, rationale, true
}

// contextCountryContradicts reports whether a resolved country code disagrees
// with the grounded country context. Empty values never contradict: absence is
// "no hint", not evidence against the candidate.
func contextCountryContradicts(ctx capgeocoding.Context, countryCode string) bool {
	want := normalizePlaceToken(ctx.CountryCode)
	got := normalizePlaceToken(countryCode)
	if want == "" || got == "" {
		return false
	}
	return want != got
}

func orNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

func normalizePlaceToken(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

func nameMatches(query string, hit searchHit) bool {
	want := normalizePlaceToken(query)
	if want == "" {
		return false
	}
	if normalizePlaceToken(hit.Name) == want {
		return true
	}
	parts := strings.SplitN(query, ",", 2)
	if len(parts) == 2 && normalizePlaceToken(hit.Name) == normalizePlaceToken(parts[0]) {
		qualifier := normalizePlaceToken(parts[1])
		for _, value := range []string{hit.Address["state"], hit.Address["region"], hit.Address["province"], hit.Address["country"], hit.Address["country_code"]} {
			if qualifier != "" && normalizePlaceToken(value) == qualifier {
				return true
			}
		}
	}
	// The display name's most specific component is the place's own name.
	first := strings.SplitN(hit.DisplayName, ",", 2)[0]
	return normalizePlaceToken(first) == want
}

func contextMatchesCountry(ctx capgeocoding.Context, hit searchHit) bool {
	if wantCode := normalizePlaceToken(ctx.CountryCode); wantCode != "" &&
		normalizePlaceToken(hit.Address["country_code"]) == wantCode {
		return true
	}
	want := normalizePlaceToken(ctx.Country)
	if want == "" {
		return false
	}
	return normalizePlaceToken(hit.Address["country"]) == want ||
		normalizePlaceToken(hit.Address["country_code"]) == want
}

func contextMatchesRegion(ctx capgeocoding.Context, hit searchHit) bool {
	want := normalizePlaceToken(ctx.Region)
	if want == "" {
		return false
	}
	for _, key := range []string{"state", "region", "province", "county"} {
		if normalizePlaceToken(hit.Address[key]) == want {
			return true
		}
	}
	return false
}

// providerIdentity records which adapter and endpoint produced a cached hit,
// so a cache entry can always be traced back to its provider.
func (n *Nominatim) providerIdentity() string {
	return "nominatim(" + n.baseURL + ")"
}

func classifyScope(query, category, typ, addressType string, address map[string]string) string {
	query = strings.ToLower(strings.TrimSpace(query))
	category = strings.ToLower(category)
	typ = strings.ToLower(typ)
	addressType = strings.ToLower(addressType)
	if typ == "continent" || strings.EqualFold(address["continent"], query) {
		return "continent"
	}
	if typ == "country" || addressType == "country" || strings.EqualFold(address["country"], query) {
		return "country"
	}
	if typ == "state" || typ == "region" || typ == "province" || addressType == "state" || addressType == "region" || strings.EqualFold(address["state"], query) || strings.EqualFold(address["region"], query) || strings.EqualFold(address["province"], query) {
		return "region"
	}
	if typ == "city" || typ == "town" || typ == "village" || typ == "municipality" || typ == "administrative" || addressType == "city" || addressType == "town" || addressType == "village" {
		return "city"
	}
	if category == "place" {
		return "city"
	}
	return ""
}

// waitForPermit serializes public-service requests from this adapter and
// spaces them by the configured interval. The lock stays held while waiting
// and until lastRequest is updated so concurrent callers cannot burst.
func (n *Nominatim) waitForPermit(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.lastRequest.IsZero() {
		n.lastRequest = time.Now()
		return nil
	}
	remaining := n.minimumInterval - time.Since(n.lastRequest)
	if remaining > 0 {
		timer := time.NewTimer(remaining)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	n.lastRequest = time.Now()
	return nil
}

// nominatimFeatureType maps a canonical cartographic level to Nominatim's
// featureType vocabulary. A continent has no featureType of its own, so an
// empty return means "send no hint"; the scope gate above still applies.
func nominatimFeatureType(level string) string {
	switch level {
	case capgeocoding.LevelCountry:
		return "country"
	case capgeocoding.LevelRegion:
		return "state"
	case capgeocoding.LevelMunicipality:
		return "city"
	default:
		return ""
	}
}

func (n *Nominatim) cachePath(req capgeocoding.Request) string {
	// Version the key whenever disambiguation semantics change, so stale
	// positive and negative answers cannot mask the new resolver.
	key := "nominatim-disambiguation-v3\x00" + strings.ToLower(req.Language) + "\x00" + strings.ToLower(strings.Join(strings.Fields(req.Query), " "))
	// A level-scoped answer is a different lookup: the same name can be a city
	// and a state, and a cached country hit must never satisfy a municipality
	// map. The empty level keeps the historical key.
	if req.Level != "" {
		key += "\x00level=" + req.Level
	}
	// The cache must distinguish the geographic context used: the same name
	// resolved inside two different countries must never share one answer.
	// The empty context keeps the historical key so existing caches stay valid.
	if !req.Context.IsZero() {
		key += "\x00" + req.Context.Key()
	}
	// The cache key digest goes through the canonical digest SSOT rather than
	// importing crypto/sha256 here (percheck_digest_sha256_ban).
	return filepath.Join(n.cacheDir, digest.SHA256String(key)+".json")
}

// readCached returns the cached answer, whether the scope was classified, and
// whether the entry is a certified no-result. A stale no-result is a miss: it
// is re-asked rather than served past its TTL.
func writeNegativeCached(path string, ctx capgeocoding.Context) error {
	data, err := json.Marshal(cacheEntry{NoResult: true, ContextKey: ctx.Key(), CachedAt: time.Now()})
	if err != nil {
		return fmt.Errorf("nominatim: encode negative cache: %w", err)
	}
	return writeAtomic(path, data)
}

func readCached(path string) (capgeocoding.Result, bool, bool, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return capgeocoding.Result{}, false, false, false, nil
	}
	if err != nil {
		return capgeocoding.Result{}, false, false, false, fmt.Errorf("nominatim: read cache: %w", err)
	}
	var entry cacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return capgeocoding.Result{}, false, false, false, fmt.Errorf("nominatim: decode cache %q: %w", path, err)
	}
	if entry.NoResult {
		if entry.CachedAt.IsZero() || time.Since(entry.CachedAt) > negativeCacheTTL {
			return capgeocoding.Result{}, false, false, false, nil
		}
		return capgeocoding.Result{}, false, true, true, nil
	}
	if err := entry.Validate(); err != nil {
		return capgeocoding.Result{}, false, false, false, fmt.Errorf("nominatim: invalid cached result: %w", err)
	}
	return entry.Result, entry.ScopeClassified, false, true, nil
}

// cacheEntry is the on-disk cache record. ScopeClassified records that
// classifyScope already inspected the source response, so a Scope-less hit
// from an endpoint that omits addresstype is served instead of refetched on
// every read. Legacy records without the flag are refreshed once and
// rewritten with it set. The selection identity (provider, coordinates,
// rationale) rides inside the embedded Result.
type cacheEntry struct {
	capgeocoding.Result
	ScopeClassified bool `json:"scope_classified,omitempty"`
	// NoResult marks a certified refusal (no hit, unresolved ambiguity, or a
	// hit outside the requested level). It is stored instead of a Result so a
	// repeated lookup is answered locally; CachedAt bounds its lifetime.
	NoResult bool      `json:"no_result,omitempty"`
	CachedAt time.Time `json:"cached_at,omitempty"`
	// ContextKey is the grounded geographic context the answer was selected
	// under. A cache file is only ever keyed by that context (see cachePath);
	// recording it makes the provenance auditable from the entry itself.
	ContextKey string `json:"context_key,omitempty"`
}

func writeCached(path string, result capgeocoding.Result, ctx capgeocoding.Context) error {
	data, err := json.Marshal(cacheEntry{Result: result, ScopeClassified: true, ContextKey: ctx.Key(), CachedAt: time.Now()})
	if err != nil {
		return fmt.Errorf("nominatim: encode cache: %w", err)
	}
	return writeAtomic(path, data)
}

// writeAtomic writes one cache record through a synced temp file so a reader
// never sees a half-written entry. Both positive and negative records share it.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nominatim-*.tmp")
	if err != nil {
		return fmt.Errorf("nominatim: create cache temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("nominatim: write cache: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("nominatim: sync cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("nominatim: close cache: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("nominatim: promote cache: %w", err)
	}
	return nil
}
