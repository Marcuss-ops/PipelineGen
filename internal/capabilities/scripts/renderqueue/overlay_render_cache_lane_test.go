package renderqueue

// Fail-closed lane tests for the overlay cache: an artifact whose avcC does
// not match the key's BitstreamLane is never stored and never served. The
// 2026-12-08 incident was a hit on fee628… where the copy lane expected
// 7201ce…; both passed SHA/size/URL validation.

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func laneTestKey() OverlayRenderCacheKey {
	return OverlayRenderCacheKey{
		RenderKey:   strings.Repeat("1", 64),
		PlanContext: strings.Repeat("2", 64),
		Epoch:       "lane-test",
	}
}

func laneTestArtifact(extradata string) *contract.RenderArtifact {
	return &contract.RenderArtifact{
		SHA256:          strings.Repeat("c", 64),
		SizeBytes:       1024,
		URL:             "https://objects.example/objects/" + strings.Repeat("c", 64),
		ExtradataSHA256: extradata,
	}
}

func TestOverlayRenderCacheStoreRejectsLaneMismatch(t *testing.T) {
	t.Setenv(OverlayRenderCacheKillSwitch, "1")
	cache := &retryReuseCache{}
	enqueuer := &QueueRenderEnqueuer{renderCache: cache}
	key := laneTestKey()
	artifact := laneTestArtifact(strings.Repeat("f", 64))

	_, outcome := enqueuer.storeOverlayRenderCacheTimed(context.Background(), key, artifact)
	if outcome != "skipped_lane_mismatch" {
		t.Fatalf("store outcome = %q, want skipped_lane_mismatch", outcome)
	}
	if cache.stored != 0 {
		t.Fatalf("a mismatched artifact reached the cache (%d stores)", cache.stored)
	}
}

func TestOverlayRenderCacheStoreRejectsUncertifiedExtradata(t *testing.T) {
	t.Setenv(OverlayRenderCacheKillSwitch, "1")
	cache := &retryReuseCache{}
	enqueuer := &QueueRenderEnqueuer{renderCache: cache}
	key := laneTestKey()

	_, outcome := enqueuer.storeOverlayRenderCacheTimed(context.Background(), key, laneTestArtifact(""))
	if outcome != "skipped_lane_mismatch" {
		t.Fatalf("store outcome = %q, want skipped_lane_mismatch", outcome)
	}
}

func TestOverlayRenderCacheLookupInvalidatesLaneMismatch(t *testing.T) {
	t.Setenv(OverlayRenderCacheKillSwitch, "1")
	cache := &retryReuseCache{stored: 1, artifact: *laneTestArtifact(strings.Repeat("f", 64))}
	enqueuer := &QueueRenderEnqueuer{renderCache: cache}
	key := laneTestKey()

	_, hit, timing := enqueuer.lookupOverlayRenderCacheTimed(context.Background(), key)
	if hit {
		t.Fatal("a mismatched-lane artifact was served as a hit")
	}
	if timing.outcome != "invalid" {
		t.Fatalf("lookup outcome = %q, want invalid", timing.outcome)
	}
}

func TestOverlayRenderCacheServesMatchingLane(t *testing.T) {
	t.Setenv(OverlayRenderCacheKillSwitch, "1")
	cache := &retryReuseCache{stored: 1, artifact: *laneTestArtifact(kernelmedia.CanonicalVideoExtradataSHA256)}
	enqueuer := &QueueRenderEnqueuer{renderCache: cache}
	key := laneTestKey()

	_, hit, timing := enqueuer.lookupOverlayRenderCacheTimed(context.Background(), key)
	if !hit || timing.outcome != "hit" {
		t.Fatalf("matching lane = hit:%v outcome:%q, want a hit", hit, timing.outcome)
	}
}

func TestOverlayRenderCacheLaneOverrideAndEpoch(t *testing.T) {
	t.Setenv(OverlayRenderCacheKillSwitch, "1")
	t.Setenv(OverlayRenderCacheBitstreamLaneEnv, strings.Repeat("A", 64))
	if got := OverlayRenderCacheBitstreamLane(); got != strings.Repeat("a", 64) {
		t.Fatalf("lane override = %q, want lower-cased 64-hex value", got)
	}
	// The second certified source lane is a legal explicit override; the cache
	// key includes it, so an NVENC row can never be served to a canonical plan.
	t.Setenv(OverlayRenderCacheBitstreamLaneEnv, kernelmedia.NVENCVideoExtradataSHA256)
	if got := OverlayRenderCacheBitstreamLane(); got != kernelmedia.NVENCVideoExtradataSHA256 {
		t.Fatalf("certified NVENC lane override = %q", got)
	}
	t.Setenv(OverlayRenderCacheBitstreamLaneEnv, "not-a-hash")
	if got := OverlayRenderCacheBitstreamLane(); got != kernelmedia.CanonicalVideoExtradataSHA256 {
		t.Fatalf("malformed lane override accepted: %q", got)
	}

	t.Setenv(OverlayRenderCacheEpochEnv, "epoch-a")
	base := OverlayRenderCacheEpoch()
	t.Setenv(OverlayRenderCacheEncoderPolicyEnv, strings.Repeat("b", 64))
	if withPolicy := OverlayRenderCacheEpoch(); withPolicy == base || !strings.HasSuffix(withPolicy, "+enc:"+strings.Repeat("b", 64)) {
		t.Fatalf("encoder policy not mixed into the epoch: base=%q withPolicy=%q", base, withPolicy)
	}
}
