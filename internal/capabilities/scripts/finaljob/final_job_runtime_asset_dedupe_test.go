package finaljob

import (
	"strings"
	"testing"

	finaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func TestAppendFinalJobRuntimeAssetDedupesByAssetIDAndSHA(t *testing.T) {
	shaA := strings.Repeat("a", 64)
	shaB := strings.Repeat("b", 64)
	var assets []finaljob.RuntimeAssetV1
	seen := map[string]bool{}
	ref := func(assetID, sha string) map[string]any {
		return map[string]any{
			"asset_id":   assetID,
			"sha256":     sha,
			"size_bytes": int64(100),
			"kind":       "video",
		}
	}
	appendAsset := func(assetID, sha string) {
		t.Helper()
		if err := appendFinalJobRuntimeAssetTyped(&assets, seen, "clip", ref(assetID, sha)); err != nil {
			t.Fatalf("append %s/%s: %v", assetID, sha[:4], err)
		}
	}
	appendAsset("variant", shaA)
	appendAsset("variant", shaA) // same identity: deduped
	appendAsset("variant", shaB) // same id, new bytes: kept as a second asset
	if len(assets) != 2 {
		t.Fatalf("assets = %d, want 2 (same asset_id with different SHA must not collapse)", len(assets))
	}
	if !strings.EqualFold(assets[0].SHA256, shaA) || !strings.EqualFold(assets[1].SHA256, shaB) {
		t.Fatalf("asset SHAs = %q, %q; want %q, %q", assets[0].SHA256, assets[1].SHA256, shaA, shaB)
	}
}
