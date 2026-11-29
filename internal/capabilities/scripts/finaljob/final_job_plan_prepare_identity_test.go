package finaljob

import "testing"

func TestSameFinalJobAssetIdentityAllowsContentAddressedURIAliases(t *testing.T) {
	a := map[string]any{"sha256": "abc123", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	b := map[string]any{"sha256": "ABC123", "source_uri": "https://two.example/clip.mp4", "size_bytes": int64(42)}
	if !sameFinalJobAssetIdentity(a, b) {
		t.Fatal("equal SHA-256 and size should identify the same asset despite URI aliases")
	}
}

func TestSameFinalJobAssetIdentityRejectsDifferentBytes(t *testing.T) {
	a := map[string]any{"sha256": "abc123", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	b := map[string]any{"sha256": "def456", "source_uri": "https://one.example/clip.mp4", "size_bytes": int64(42)}
	if sameFinalJobAssetIdentity(a, b) {
		t.Fatal("different content hashes must remain conflicting")
	}
}
