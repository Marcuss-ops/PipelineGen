package finaljob

import (
	"strings"
	"testing"
)

// A repeated asset id with the same bytes may appear in several scenes: only
// the longest declared source span is retained, and the reference is accepted.
func TestPlanAssetsRepeatIdentityExtendsDuration(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID:   "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SHA256:    "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SizeBytes: 1024, Kind: "video", DurationUS: 5_000_000,
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	second := base
	second.DurationUS = 9_000_000
	if err := assets.add(second); err != nil {
		t.Fatalf("repeat add: %v", err)
	}
	if got := assets.items[0].DurationUS; got != 9_000_000 {
		t.Fatalf("duration = %d, want the longest span 9000000", got)
	}
}

// A same-id reference with different bytes, size or kind is rejected, and the
// error names both identities so the operator can find the stale row without a
// debugger.
func TestPlanAssetsConflictNamesBothIdentities(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID:   "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SHA256:    "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SizeBytes: 1024, Kind: "video", AssetKey: "stock:scene-34", DurationUS: 5_000_000,
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	conflict := base
	conflict.SizeBytes = 2048
	conflict.AssetKey = "overlay:manifest-7"
	err := assets.add(conflict)
	if err == nil {
		t.Fatal("conflicting identity was accepted")
	}
	for _, want := range []string{
		"size_bytes=1024", "size_bytes=2048",
		"key=stock:scene-34", "key=overlay:manifest-7",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}
