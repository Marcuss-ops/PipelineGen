package finaljob

import "testing"

func TestSameFinalJobAssetIdentityAllowsContentAddressedURIAliases(t *testing.T) {
	a := map[string]any{"sha256": "abc123", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	b := map[string]any{"sha256": "ABC123", "source_uri": "https://two.example/clip.mp4", "size_bytes": int64(42)}
	if !sameFinalJobAssetIdentity(a, b) {
		t.Fatal("equal SHA-256 and size should identify the same asset despite URI aliases")
	}
}

// A plan that binds Master-owned stock is a mixed-lane assembly: the Producer
// cannot certify bytes it never sees, so identity negotiation is skipped and the
// handoff stays in the canonical libx264 lane.
func TestFinalJobPlanBindsStock(t *testing.T) {
	plan := FinalJobCompiledPlan{VideoTracks: []FinalJobPlanVideoTrack{{Segments: []FinalJobPlanSegment{{SegmentID: "segment-0000", AssetID: "a"}}}}}
	if finalJobPlanBindsStock(plan, nil) {
		t.Fatal("a plan with no stock placement must not report a stock binding")
	}
	if !finalJobPlanBindsStock(plan, map[int]bool{0: true}) {
		t.Fatal("a stock-backed placement must report a stock binding")
	}
	plan.VideoTracks[0].Segments[0].StockPoolSlot = true
	if !finalJobPlanBindsStock(plan, nil) {
		t.Fatal("an opaque stock-pool slot must report a stock binding")
	}
}

func TestSameFinalJobAssetIdentityRejectsDifferentBytes(t *testing.T) {
	a := map[string]any{"sha256": "abc123", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	b := map[string]any{"sha256": "def456", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	if sameFinalJobAssetIdentity(a, b) {
		t.Fatal("different content hashes must remain conflicting")
	}
}
