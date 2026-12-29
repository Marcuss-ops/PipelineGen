package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestCachedInternetImageResolutionCacheOnlyStopsProviderMiss(t *testing.T) {
	miss, stop := cachedInternetImageResolution(entityImageCatalogCacheResolution{}, "Maria De Filippi", true)
	if !stop {
		t.Fatal("cache_only miss must stop before provider search")
	}
	if !miss.fromCache || len(miss.candidates) != 0 {
		t.Fatalf("cache-only miss = %#v, want empty cache result", miss)
	}

	if _, stop := cachedInternetImageResolution(entityImageCatalogCacheResolution{}, "Maria De Filippi", false); stop {
		t.Fatal("normal search mode must continue to provider on cache miss")
	}
}

func TestCachedInternetImageResolutionCacheOnlyKeepsCatalogFallback(t *testing.T) {
	fallback := []scriptpkg.SegmentAssetCandidate{{AssetID: "verified-maria-portrait"}}
	got, stop := cachedInternetImageResolution(entityImageCatalogCacheResolution{CatalogFallback: fallback}, "Maria De Filippi", true)
	if !stop {
		t.Fatal("cache_only must stop before provider search")
	}
	if len(got.candidates) != 1 || got.candidates[0].AssetID != fallback[0].AssetID {
		t.Fatalf("cache-only fallback = %#v, want verified catalog candidate", got.candidates)
	}
}
