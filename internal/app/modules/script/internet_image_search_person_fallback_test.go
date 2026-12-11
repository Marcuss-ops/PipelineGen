package script

import (
	"context"
	"errors"
	"testing"

	imagesrouting "github.com/Marcuss-ops/PipelineGen/internal/capabilities/images"
	adapters "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// These tests pin the PERSON fallback contract: Wikipedia is a prior, not a
// gate. A person without a pageimage, a Wikipedia outage or a worker where the
// provider is not registered must still return the DuckDuckGo candidates,
// otherwise the Commons-first improvement would silently remove coverage for
// non-encyclopedic subjects (Poggi, Stasi, Burry, Ferretti).

type personFallbackSearcher struct {
	results []imagesrouting.ImageSearchResult
	err     error
	queries []string
}

func (s *personFallbackSearcher) Search(_ context.Context, filter imagesrouting.ImageFilter) ([]imagesrouting.ImageSearchResult, error) {
	s.queries = append(s.queries, filter.SubjectID)
	if s.err != nil {
		return nil, s.err
	}
	return s.results, nil
}

type personFallbackResolver struct {
	providers map[string]imagesrouting.ImageSearcher
	errors    map[string]error
}

func (r *personFallbackResolver) Resolve(imagesrouting.ImageSearchTerritory) (imagesrouting.ImageSearcher, error) {
	return nil, errors.New("PERSON routing must resolve explicit providers")
}

func (r *personFallbackResolver) ResolveProvider(name string) (imagesrouting.ImageSearcher, error) {
	if err := r.errors[name]; err != nil {
		return nil, err
	}
	if searcher, ok := r.providers[name]; ok {
		return searcher, nil
	}
	return nil, errors.New("provider not configured: " + name)
}

func personFallbackDuckDuckGoResult() imagesrouting.ImageSearchResult {
	return imagesrouting.ImageSearchResult{
		AssetID:    "ddg-john-cena",
		Provider:   "duckduckgo",
		PreviewURL: "https://images.example/john-cena-ddg.jpg",
		Width:      1200,
		Height:     1200,
	}
}

func runPersonFallbackSearch(t *testing.T, resolver imagesrouting.ImageSearchResolver) {
	t.Helper()
	adapter := NewInternetImageSearchAdapter(resolver, nil)
	got, err := adapter.SearchImages(context.Background(), adapters.InternetImageSearchRequest{
		Entity:     "John Cena",
		Query:      "John Cena",
		QueryClass: "PERSON",
		Limit:      6,
	})
	if err != nil {
		t.Fatalf("SearchImages: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("got no candidates: the DuckDuckGo fallback was dropped")
	}
	for _, candidate := range got {
		if candidate.Provider != "duckduckgo" {
			t.Fatalf("candidate provider = %q, want duckduckgo", candidate.Provider)
		}
	}
	if got[0].SourceURL != "https://images.example/john-cena-ddg.jpg" {
		t.Fatalf("first candidate URL = %q, want the DuckDuckGo hit", got[0].SourceURL)
	}
}

func TestPersonRouteKeepsDuckDuckGoWhenWikipediaHasNoPageImage(t *testing.T) {
	wikipedia := &personFallbackSearcher{}
	resolver := &personFallbackResolver{providers: map[string]imagesrouting.ImageSearcher{
		"wikipedia":         wikipedia,
		"duckduckgo":        &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackDuckDuckGoResult()}},
		"searxng":           &personFallbackSearcher{},
		"wikimedia_commons": &personFallbackSearcher{},
	}}
	runPersonFallbackSearch(t, resolver)

	if len(wikipedia.queries) != 1 || wikipedia.queries[0] != "John Cena" {
		t.Fatalf("wikipedia queries = %v, want the entity name", wikipedia.queries)
	}
}

func TestPersonRouteKeepsDuckDuckGoWhenWikipediaSearchFails(t *testing.T) {
	resolver := &personFallbackResolver{
		providers: map[string]imagesrouting.ImageSearcher{
			"wikipedia":  &personFallbackSearcher{err: errors.New("wikipedia 429")},
			"duckduckgo": &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackDuckDuckGoResult()}},
		},
	}
	runPersonFallbackSearch(t, resolver)
}

func personFallbackProviderResult(provider, slug string) imagesrouting.ImageSearchResult {
	return imagesrouting.ImageSearchResult{
		AssetID:    provider + "-" + slug,
		Provider:   provider,
		PreviewURL: "https://images.example/" + provider + "-" + slug + ".jpg",
		Width:      1200,
		Height:     1200,
	}
}

func personFallbackProviderCounts(candidates []scriptpkg.SegmentAssetCandidate) map[string]int {
	counts := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		counts[candidate.Provider]++
	}
	return counts
}

// TestPersonRouteSupplementsThinPoolWithSearXNG pins the fix for the
// single-pageimage starvation: one Wikipedia portrait must not suppress the
// independent providers while the requested pool is still unfilled.
func TestPersonRouteSupplementsThinPoolWithSearXNG(t *testing.T) {
	wikipedia := &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackProviderResult("wikipedia", "john-cena")}}
	searxng := &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{
		personFallbackProviderResult("searxng", "john-cena-1"),
		personFallbackProviderResult("searxng", "john-cena-2"),
	}}
	resolver := &personFallbackResolver{providers: map[string]imagesrouting.ImageSearcher{
		"wikipedia":         wikipedia,
		"duckduckgo":        &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackDuckDuckGoResult()}},
		"searxng":           searxng,
		"wikimedia_commons": &personFallbackSearcher{},
	}}
	adapter := NewInternetImageSearchAdapter(resolver, nil)
	got, err := adapter.SearchImages(context.Background(), adapters.InternetImageSearchRequest{
		Entity: "John Cena", Query: "John Cena", QueryClass: "PERSON", Limit: 6,
	})
	if err != nil {
		t.Fatalf("SearchImages: %v", err)
	}
	counts := personFallbackProviderCounts(got)
	if counts["searxng"] < 2 {
		t.Fatalf("provider counts = %v, want the two SearXNG candidates in a thin PERSON pool", counts)
	}
	if counts["wikipedia"] < 1 || counts["duckduckgo"] < 1 {
		t.Fatalf("provider counts = %v, want the Wikipedia prior and DuckDuckGo rows preserved", counts)
	}
	if len(searxng.queries) != 1 || searxng.queries[0] != "John Cena" {
		t.Fatalf("searxng queries = %v, want the canonical entity name", searxng.queries)
	}
}

// TestPersonRouteSupplementsThinPoolWithCommons pins the licensed supplement:
// Commons is asked before the broad-web fallback when the person pool is thin.
func TestPersonRouteSupplementsThinPoolWithCommons(t *testing.T) {
	commons := &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{
		personFallbackProviderResult("wikimedia_commons", "john-cena-1"),
		personFallbackProviderResult("wikimedia_commons", "john-cena-2"),
	}}
	resolver := &personFallbackResolver{providers: map[string]imagesrouting.ImageSearcher{
		"wikipedia":         &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackProviderResult("wikipedia", "john-cena")}},
		"duckduckgo":        &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackDuckDuckGoResult()}},
		"searxng":           &personFallbackSearcher{},
		"wikimedia_commons": commons,
	}}
	adapter := NewInternetImageSearchAdapter(resolver, nil)
	got, err := adapter.SearchImages(context.Background(), adapters.InternetImageSearchRequest{
		Entity: "John Cena", Query: "John Cena", QueryClass: "PERSON", Limit: 6,
	})
	if err != nil {
		t.Fatalf("SearchImages: %v", err)
	}
	if got := personFallbackProviderCounts(got)["wikimedia_commons"]; got < 2 {
		t.Fatalf("commons candidates = %d, want 2", got)
	}
	if len(commons.queries) != 1 || commons.queries[0] != "John Cena" {
		t.Fatalf("commons queries = %v, want the canonical entity name", commons.queries)
	}
}

// TestPersonRouteSkipsSupplementalProvidersAtLimit keeps the fan-out bounded:
// once the requested pool is filled, no extra provider is asked.
func TestPersonRouteSkipsSupplementalProvidersAtLimit(t *testing.T) {
	commons := &personFallbackSearcher{}
	searxng := &personFallbackSearcher{}
	resolver := &personFallbackResolver{providers: map[string]imagesrouting.ImageSearcher{
		"wikipedia": &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackProviderResult("wikipedia", "john-cena")}},
		"duckduckgo": &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{
			personFallbackDuckDuckGoResult(),
			personFallbackProviderResult("duckduckgo", "john-cena-2"),
			personFallbackProviderResult("duckduckgo", "john-cena-3"),
		}},
		"searxng":           searxng,
		"wikimedia_commons": commons,
	}}
	adapter := NewInternetImageSearchAdapter(resolver, nil)
	if _, err := adapter.SearchImages(context.Background(), adapters.InternetImageSearchRequest{
		Entity: "John Cena", Query: "John Cena", QueryClass: "PERSON", Limit: 1,
	}); err != nil {
		t.Fatalf("SearchImages: %v", err)
	}
	if len(searxng.queries) != 0 {
		t.Fatalf("searxng was queried %v times after the pool was filled", searxng.queries)
	}
	if len(commons.queries) != 0 {
		t.Fatalf("commons was queried %v times after the pool was filled", commons.queries)
	}
}

func TestPersonRouteKeepsDuckDuckGoWhenWikipediaProviderIsMissing(t *testing.T) {
	resolver := &personFallbackResolver{
		providers: map[string]imagesrouting.ImageSearcher{
			"duckduckgo": &personFallbackSearcher{results: []imagesrouting.ImageSearchResult{personFallbackDuckDuckGoResult()}},
		},
		errors: map[string]error{"wikipedia": errors.New("provider not configured")},
	}
	runPersonFallbackSearch(t, resolver)
}
