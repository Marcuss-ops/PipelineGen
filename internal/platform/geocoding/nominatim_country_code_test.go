package geocoding

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	capgeocoding "github.com/Marcuss-ops/PipelineGen/internal/capabilities/geocoding"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestNominatimPrefersIndianaRegionOverPennsylvaniaNamesake(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "pa-town", Name: "Indiana", Latitude: "40.6229748", Longitude: "-79.1546786", Addresstype: "city", Address: map[string]string{"city": "Indiana", "state": "Pennsylvania", "country": "United States", "country_code": "us"}},
		{PlaceID: "in-state", Name: "Indiana", Latitude: "40.3270127", Longitude: "-86.1746933", Addresstype: "state", Address: map[string]string{"state": "Indiana", "country": "United States", "country_code": "us"}},
	}
	for _, query := range []string{"Indiana", "Indiana, United States"} {
		got, _, _, ok := selectCandidate(query, capgeocoding.Context{CountryCode: "us"}, hits)
		if !ok || got.PlaceID.String() != "in-state" {
			t.Errorf("query %q selected %q (ok=%t), want Indiana state", query, got.PlaceID, ok)
		}
	}
}

func TestNominatimKeepsCityAndBrooklynSpecificity(t *testing.T) {
	newYork := []searchHit{
		{PlaceID: "ny-state", Name: "New York", Addresstype: "state", Address: map[string]string{"state": "New York", "country_code": "us"}},
		{PlaceID: "ny-city", Name: "New York", Addresstype: "city", Address: map[string]string{"city": "New York", "state": "New York", "country_code": "us"}},
	}
	got, _, _, ok := selectCandidate("New York", capgeocoding.Context{CountryCode: "us"}, newYork)
	if !ok || got.PlaceID.String() != "ny-city" {
		t.Fatalf("New York selected %q (ok=%t), want city", got.PlaceID, ok)
	}
	brooklyn := []searchHit{{PlaceID: "brooklyn", Name: "Brooklyn", Addresstype: "borough", Address: map[string]string{"city": "New York", "state": "New York", "country_code": "us"}}}
	got, _, _, ok = selectCandidate("Brooklyn", capgeocoding.Context{CountryCode: "us"}, brooklyn)
	if !ok || got.PlaceID.String() != "brooklyn" {
		t.Fatalf("Brooklyn selected %q (ok=%t), want Brooklyn", got.PlaceID, ok)
	}
}

func TestNominatimUsesPlaceRankToChooseProminentRoma(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "roma-italy", Name: "Roma", Addresstype: "city", Importance: 0.84, PlaceRank: 16, Address: map[string]string{"city": "Roma", "country": "Italia", "country_code": "it"}},
		{PlaceID: "roma-texas", Name: "Roma", Addresstype: "city", Importance: 0.73, PlaceRank: 18, Address: map[string]string{"city": "Roma", "state": "Texas", "country": "United States", "country_code": "us"}},
	}
	got, _, _, ok := selectCandidate("Roma", capgeocoding.Context{}, hits)
	if !ok || got.PlaceID.String() != "roma-italy" {
		t.Fatalf("selected %q (ok=%t), want prominent Roma, Italy", got.PlaceID, ok)
	}
}

func TestNominatimUsesActualRomaPlaceRanksToRejectTexasNamesake(t *testing.T) {
	// Nominatim's live Roma response includes both the Italian city and a
	// Texas town. Their old place-rank bands were identical (15/16), leaving
	// only a 0.038 importance margin and causing a false ambiguity refusal.
	hits := []searchHit{
		{PlaceID: "roma-italy-city", Name: "Roma", Latitude: "41.8933203", Longitude: "12.4829321", Addresstype: "city", Importance: 0.85632479, PlaceRank: 15, Address: map[string]string{"city": "Roma", "state": "Lazio", "country": "Italia", "country_code": "it"}},
		{PlaceID: "roma-italy-county", Name: "Roma", Latitude: "41.8520413", Longitude: "12.6312117", Addresstype: "county", Importance: 0.56861296, PlaceRank: 12, Address: map[string]string{"county": "Roma", "state": "Lazio", "country": "Italia", "country_code": "it"}},
		{PlaceID: "roma-texas", Name: "Roma", Latitude: "26.4094075", Longitude: "-99.0144578", Addresstype: "town", Importance: 0.481683, PlaceRank: 16, Address: map[string]string{"town": "Roma", "state": "Texas", "country": "United States", "country_code": "us"}},
	}
	got, _, _, ok := selectCandidate("Roma", capgeocoding.Context{}, hits)
	if !ok || got.PlaceID.String() != "roma-italy-city" {
		t.Fatalf("selected %q (ok=%t), want Roma, Italy city; a real unqualified lookup must not refuse this prominent result", got.PlaceID, ok)
	}
}

func TestNominatimDisambiguationChangeUsesFreshCacheNamespace(t *testing.T) {
	adapter, err := NewNominatim(NominatimConfig{BaseURL: "https://nominatim.openstreetmap.org/search", UserAgent: "PipelineGen-test", CacheDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	req := capgeocoding.Request{Query: "Roma", Language: "it"}
	oldKey := digest.SHA256String("nominatim-disambiguation-v2\x00it\x00roma")
	if got := filepath.Base(adapter.cachePath(req)); got == oldKey+".json" {
		t.Fatal("rank-policy update reused the v2 cache entry, including its stale no-result")
	}
}

// TestNominatimUsesGroundedStateToChooseNamesake pins the narrowing rule: the
// grounded region chooses between same-name places, so an Indianapolis scene
// resolves Canterbury to its Indiana hit. The region does not veto a name: a
// sole same-country place in another region is accepted (see
// TestNominatimAcceptsSoleCityInAnotherRegion), while candidates spread over
// several other regions stay ambiguous (TestNominatimRefusesNamesakeAcrossOtherRegions).
func TestNominatimUsesGroundedStateToChooseNamesake(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "1", Name: "Canterbury", Latitude: "43.337165", Longitude: "-71.565628", DisplayName: "Canterbury, New Hampshire, United States", Address: map[string]string{"state": "New Hampshire", "country": "United States", "country_code": "us"}},
		{PlaceID: "2", Name: "Canterbury", Latitude: "39.768333", Longitude: "-86.158350", DisplayName: "Canterbury, Indianapolis, Indiana, United States", Address: map[string]string{"city": "Indianapolis", "state": "Indiana", "country": "United States", "country_code": "us"}},
	}
	got, _, _, ok := selectCandidate("Canterbury", capgeocoding.Context{CountryCode: "us", Region: "Indiana"}, hits)
	if !ok || got.PlaceID.String() != "2" {
		t.Fatalf("grounded Indiana context selected place %q (ok=%t), want the Indiana candidate 2", got.PlaceID, ok)
	}
}

// TestNominatimRefusesNamesakeAcrossOtherRegions keeps the homonym guard: when
// the same name exists in two regions other than the grounded one, the region
// cannot decide and no candidate is preferred.
func TestNominatimRefusesNamesakeAcrossOtherRegions(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "1", Name: "Canterbury", Latitude: "43.337165", Longitude: "-71.565628", DisplayName: "Canterbury, New Hampshire, United States", Address: map[string]string{"state": "New Hampshire", "country": "United States", "country_code": "us"}},
		{PlaceID: "3", Name: "Canterbury", Latitude: "45.0", Longitude: "-69.0", DisplayName: "Canterbury, Maine, United States", Address: map[string]string{"state": "Maine", "country": "United States", "country_code": "us"}},
	}
	if _, _, _, ok := selectCandidate("Canterbury", capgeocoding.Context{CountryCode: "us", Region: "Indiana"}, hits); ok {
		t.Fatal("accepted a Canterbury namesake spread over other regions with no grounded match")
	}
}

// TestNominatimAcceptsSoleCityInAnotherRegion pins the region-context gap: a
// tour that grounds Lombardia and then names Firenze (Toscana) must resolve
// Firenze. Every candidate agrees on Toscana, so there is no namesake to
// refuse; the region narrows and cannot veto.
func TestNominatimAcceptsSoleCityInAnotherRegion(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "1", Name: "Firenze", Latitude: "43.771", Longitude: "11.254", DisplayName: "Firenze, Toscana, Italia", Addresstype: "county", Importance: 0.72, Address: map[string]string{"county": "Firenze", "state": "Toscana", "country": "Italia", "country_code": "it"}},
		{PlaceID: "2", Name: "Firenze", Latitude: "43.7698", Longitude: "11.2556", DisplayName: "Firenze, Toscana, Italia", Addresstype: "city", Importance: 0.85, Address: map[string]string{"city": "Firenze", "state": "Toscana", "country": "Italia", "country_code": "it"}},
	}
	got, _, rationale, ok := selectCandidate("Firenze", capgeocoding.Context{Country: "Italia", CountryCode: "it", Region: "Lombardia"}, hits)
	if !ok {
		t.Fatalf("refused Firenze in a Lombardia-grounded scene (%s)", rationale)
	}
	if got.PlaceID.String() != "2" {
		t.Fatalf("selected Firenze place %q (%s), want the city 2", got.PlaceID, rationale)
	}
}

// TestNominatimCarriesCountryCodeAndUsesItAsContext pins the fix for the
// observed "La Toscana" mis-resolution: without context the Venezuelan town
// ranked first; a grounded Italian country code must select the Italian hit
// and the returned Result must carry the addressed country for later lookups.
// TestNominatimRefusesLoneForeignNamesake pins the Pavia/Sweden incident: the
// grounded scene was Italy+Lombardy, the provider returned exactly one hit in
// Sweden, and the scoring pass accepted it because nothing contradicted the
// country. Grounded country context is a hard constraint, not a bonus.
// TestNominatimPrefersCityOverSameNameCounty pins the Pavia/Lombardia case:
// the provider returns the county boundary first and the city second. Both
// clamp at 1.00, so provider order used to win and the ambiguity rule refused
// the place entirely (no map pin). Equal scores must prefer the city.
func TestNominatimPrefersCityOverSameNameCounty(t *testing.T) {
	hits := []searchHit{
		{PlaceID: "76412187", Name: "Pavia", Latitude: "45.0368546", Longitude: "9.1378251", DisplayName: "Pavia, Lombardia, Italia", Addresstype: "county", Importance: 0.72, Address: map[string]string{"county": "Pavia", "state": "Lombardia", "country": "Italia", "country_code": "it"}},
		{PlaceID: "76412206", Name: "Pavia", Latitude: "45.1860043", Longitude: "9.1546375", DisplayName: "Pavia, Lombardia, 27100, Italia", Addresstype: "city", Importance: 0.55, Address: map[string]string{"city": "Pavia", "state": "Lombardia", "country": "Italia", "country_code": "it"}},
	}
	got, _, rationale, ok := selectCandidate("Pavia", capgeocoding.Context{Country: "Italia", CountryCode: "it", Region: "Lombardia"}, hits)
	if !ok {
		t.Fatalf("refused a city with an exact name match (%s)", rationale)
	}
	if got.Addresstype != "city" {
		t.Fatalf("selected %q Pavia (%s), want the city boundary", got.Addresstype, rationale)
	}
}

func TestNominatimRefusesLoneForeignNamesake(t *testing.T) {
	hits := []searchHit{{
		PlaceID: "421948660", Name: "Pavia",
		Latitude: "59.3477835", Longitude: "18.0308057",
		DisplayName: "Pavia, Stoccolma, Svezia",
		Address:     map[string]string{"country": "Svezia", "country_code": "se"},
	}}
	if _, _, _, ok := selectCandidate("Pavia", capgeocoding.Context{Country: "Italia", CountryCode: "it", Region: "Lombardia"}, hits); ok {
		t.Fatal("accepted the Swedish Pavia in a grounded Italian scene")
	}
}

func TestNominatimRefusesCandidateWithoutCountryWhenCountryIsRequired(t *testing.T) {
	hit := searchHit{
		PlaceID: "pavia-unknown-country", Name: "Pavia", Latitude: "45.1847", Longitude: "9.1582",
		DisplayName: "Pavia", Addresstype: "city", Address: map[string]string{"city": "Pavia"},
	}
	if _, _, _, ok := selectCandidate("Pavia", capgeocoding.Context{CountryCode: "it"}, []searchHit{hit}); ok {
		t.Fatal("accepted a candidate with no country identity under a hard Italian country constraint")
	}
}

func TestNominatimPaviaItalyWinsRegardlessOfProviderOrder(t *testing.T) {
	italian := searchHit{
		PlaceID: "pavia-it", Name: "Pavia", Latitude: "45.1847", Longitude: "9.1582",
		DisplayName: "Pavia, Lombardia, Italia", Addresstype: "city", Importance: 0.7,
		Address: map[string]string{"city": "Pavia", "state": "Lombardia", "country": "Italia", "country_code": "it"},
	}
	philippine := searchHit{
		PlaceID: "pavia-ph", Name: "Pavia", Latitude: "10.7748057", Longitude: "122.5419293",
		DisplayName: "Pavia, Iloilo, Filippine", Addresstype: "city", Importance: 0.9,
		Address: map[string]string{"city": "Pavia", "state": "Iloilo", "country": "Filippine", "country_code": "ph"},
	}
	context := capgeocoding.Context{Country: "Italia", CountryCode: "it", Region: "Lombardia"}
	for name, hits := range map[string][]searchHit{
		"Italy first":       {italian, philippine},
		"Philippines first": {philippine, italian},
	} {
		t.Run(name, func(t *testing.T) {
			got, _, rationale, ok := selectCandidate("Pavia", context, hits)
			if !ok || got.PlaceID != "pavia-it" {
				t.Fatalf("candidate = %+v, rationale=%q, accepted=%v; want Italian city", got, rationale, ok)
			}
		})
	}
}

func TestNominatimAcceptsPaviaIloiloWhenPhilippinesIsGrounded(t *testing.T) {
	hit := searchHit{
		PlaceID: "pavia-ph", Name: "Pavia", Latitude: "10.7748057", Longitude: "122.5419293",
		DisplayName: "Pavia, Iloilo, Filippine", Addresstype: "city", Importance: 0.7,
		Address: map[string]string{"city": "Pavia", "state": "Iloilo", "country": "Filippine", "country_code": "ph"},
	}
	got, _, rationale, ok := selectCandidate("Pavia", capgeocoding.Context{Country: "Filippine", CountryCode: "ph", Region: "Iloilo"}, []searchHit{hit})
	if !ok || got.PlaceID != "pavia-ph" {
		t.Fatalf("candidate = %+v, rationale=%q, accepted=%v; want Pavia, Iloilo", got, rationale, ok)
	}
}

// TestNominatimNarrowsProviderByGroundedCountry proves the adapter sends the
// grounded code to the provider (countrycodes=it) so foreign namesakes never
// enter the candidate set, and that a contradicting cached answer is healed by
// one fresh lookup instead of being returned forever.
func TestNominatimNarrowsProviderByGroundedCountryAndHealsCache(t *testing.T) {
	var mu sync.Mutex
	var requestedCountryCodes string
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		requestedCountryCodes = r.URL.Query().Get("countrycodes")
		mu.Unlock()
		_, _ = w.Write([]byte(`[{"place_id":2,"lat":"45.1847","lon":"9.1582","name":"Pavia","display_name":"Pavia, Lombardia, Italia","addresstype":"city","address":{"city":"Pavia","state":"Lombardia","country":"Italia","country_code":"it"}}]`))
	}))
	defer server.Close()
	adapter, err := NewNominatim(NominatimConfig{
		BaseURL: server.URL, UserAgent: "PipelineGen-test", CacheDir: t.TempDir(),
		HTTPClient: server.Client(), MinimumInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := capgeocoding.Request{
		Query: "Pavia", Language: "it",
		Context: capgeocoding.Context{Country: "Italia", CountryCode: "it", Region: "Lombardia"},
	}
	// Reproduce the poisoned, prewarmed cache from the incident: the same
	// context key already holds Pavia, Iloilo, so a naive cache read would keep
	// the Philippine coordinates for an Italian scene.
	if err := writeCached(adapter.cachePath(request), capgeocoding.Result{
		Latitude: 10.7748057, Longitude: 122.5419293, DisplayName: "Pavia, Iloilo, Filippine",
		Country: "Filippine", CountryCode: "ph", Provider: "nominatim", Score: 0.5,
	}, request.Context); err != nil {
		t.Fatal(err)
	}

	result, err := adapter.Geocode(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.CountryCode != "it" || result.PlaceID != "2" {
		t.Fatalf("healed result = %+v, want the Italian Pavia", result)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("provider calls = %d, want the contradicting cache to be refreshed once", calls)
	}
	if requestedCountryCodes != "it" {
		t.Fatalf("countrycodes sent to provider = %q, want it", requestedCountryCodes)
	}
}

func TestNominatimCarriesCountryCodeAndUsesItAsContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{"place_id":1,"lat":"9.8035041","lon":"-63.3290673","name":"La Toscana","display_name":"La Toscana, Monagas, Venezuela","importance":0.9,"address":{"town":"La Toscana","state":"Monagas","country":"Venezuela","country_code":"ve"}},
			{"place_id":2,"lat":"42.0385912","lon":"11.9167771","name":"La Toscana","display_name":"La Toscana, Santa Marinella, Lazio, Italia","importance":0.4,"address":{"beach":"La Toscana","state":"Lazio","country":"Italia","country_code":"it"}}
		]`))
	}))
	defer server.Close()
	adapter, err := NewNominatim(NominatimConfig{
		BaseURL: server.URL, UserAgent: "PipelineGen-test", CacheDir: t.TempDir(),
		HTTPClient: server.Client(), MinimumInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := adapter.Geocode(context.Background(), capgeocoding.Request{
		Query: "La Toscana", Language: "it",
		Context: capgeocoding.Context{Country: "Italia", CountryCode: "it"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.PlaceID != "2" {
		t.Fatalf("country-code context selected place %q, want the Italian hit 2: %+v", result.PlaceID, result)
	}
	if result.Country != "Italia" || result.CountryCode != "it" {
		t.Fatalf("result country provenance = (%q,%q), want (Italia,it)", result.Country, result.CountryCode)
	}
}
