package cliprender

import (
	"strings"
	"testing"
)

// clearRendererEpoch pins the default epoch for one test and restores the
// previous value afterwards. Tests in this package are not parallel, but the
// epoch is process-global state: leaking a build digest into another test would
// change every fingerprint it computes.
func clearRendererEpoch(t *testing.T) {
	t.Helper()
	previous, err := SetRendererBuildSHA256("")
	if err != nil {
		t.Fatalf("clear renderer epoch: %v", err)
	}
	t.Cleanup(func() {
		if _, err := SetRendererBuildSHA256(previous); err != nil {
			t.Fatalf("restore renderer epoch: %v", err)
		}
	})
}

// TestRendererEpoch_DefaultsToLoweringVersion pins the compatibility rule: an
// unwired deployment keeps the historical fingerprint, so the fix does not
// invalidate every cache entry merely by existing.
func TestRendererEpoch_DefaultsToLoweringVersion(t *testing.T) {
	clearRendererEpoch(t)
	if got := RendererEpoch(); got != RendererLoweringVersion {
		t.Fatalf("epoch without a build digest = %q, want %q", got, RendererLoweringVersion)
	}
}

// TestRendererEpoch_ChangesFingerprint is the ticket-11 acceptance in unit
// form: installing a new renderer build changes the render identity, so the
// same payload produces a new child/artifact instead of the old cache hit.
// It also pins the other half: with the SAME renderer the fingerprint is
// stable, so deduplication is not weakened.
func TestRendererEpoch_ChangesFingerprint(t *testing.T) {
	clearRendererEpoch(t)
	req := &RenderRequest{SourceAssetID: "asset-epoch"}
	req.Normalize()

	before, err := req.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint before: %v", err)
	}

	sha := strings.Repeat("a", 64)
	if _, err := SetRendererBuildSHA256(sha); err != nil {
		t.Fatalf("set renderer build sha: %v", err)
	}
	after, err := req.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint after: %v", err)
	}
	if before == after {
		t.Fatalf("a renderer build change must change the fingerprint (%q)", before)
	}
	if !strings.Contains(RendererEpoch(), "sha256:"+sha) {
		t.Fatalf("epoch %q does not name the build digest", RendererEpoch())
	}
	if !strings.Contains(RendererEpoch(), RendererABIVersion) {
		t.Fatalf("epoch %q does not pin the backend ABI %q", RendererEpoch(), RendererABIVersion)
	}

	// Same renderer + same request → same identity (no regression on dedupe).
	again, err := req.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint again: %v", err)
	}
	if again != after {
		t.Fatalf("stable renderer must keep one fingerprint: %q vs %q", after, again)
	}
}

// TestSetRendererBuildSHA256_RejectsMalformed fails closed: an unparsable
// digest must not silently become "no epoch", which would re-open ticket 11
// exactly when an operator believes the invalidation is active.
func TestSetRendererBuildSHA256_RejectsMalformed(t *testing.T) {
	for _, bad := range []string{"deadbeef", strings.Repeat("z", 64), strings.Repeat("a", 63)} {
		if _, err := SetRendererBuildSHA256(bad); err == nil {
			t.Fatalf("SetRendererBuildSHA256(%q) must reject a malformed digest", bad)
		}
	}
}
