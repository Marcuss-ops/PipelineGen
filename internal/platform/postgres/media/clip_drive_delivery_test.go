package media

import "testing"

// TestBuildClipDriveDeliveryEventKey_ContentScoped pins the identity of the
// deferred delivery obligation: the same clip+bytes collapse into ONE event
// (no competing uploads on retry), while a re-extract with different bytes is
// a fresh delivery that must replace the archived object.
func TestBuildClipDriveDeliveryEventKey_ContentScoped(t *testing.T) {
	base := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "abc")
	if base != "youtube-drive:yt_x_0_30_v1:abc:v1" {
		t.Fatalf("key = %q", base)
	}
	if again := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "abc"); again != base {
		t.Fatalf("key is not stable: %q vs %q", base, again)
	}
	if other := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "def"); other == base {
		t.Fatal("a different content hash must produce a different delivery key")
	}
	if got := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", ""); got != "youtube-drive:yt_x_0_30_v1:nocontent:v1" {
		t.Fatalf("empty hash key = %q", got)
	}
}
