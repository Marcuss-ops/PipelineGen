package media

import (
	"strings"
	"testing"
)

// TestBuildClipDriveDeliveryEventKey_ContentAndDestinationScoped pins the
// identity of the deferred delivery obligation: the same clip+bytes+intent
// collapse into ONE event (no competing uploads on retry), while a re-extract
// with different bytes OR a different destination is a fresh delivery.
//
// The live 2026-12-10 failure: identical bytes re-extracted into a different
// folder reused the completed content-only key, the outbox suppressed the new
// intent, and the asset stayed without a drive_file_id until the barrier timed
// out.
func TestBuildClipDriveDeliveryEventKey_ContentAndDestinationScoped(t *testing.T) {
	const payload = `{"folder_id":"folder-a","filename":"clip.mp4"}`
	base := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "abc", payload)
	if !strings.HasPrefix(base, "youtube-drive:yt_x_0_30_v1:abc:") || !strings.HasSuffix(base, ":v1") {
		t.Fatalf("key = %q", base)
	}
	if again := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "abc", payload); again != base {
		t.Fatalf("key is not stable: %q vs %q", base, again)
	}
	if other := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "def", payload); other == base {
		t.Fatal("a different content hash must produce a different delivery key")
	}
	if other := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "abc", `{"folder_id":"folder-b"}`); other == base {
		t.Fatal("a different destination must produce a different delivery key")
	}
	empty := BuildClipDriveDeliveryEventKey("yt_x_0_30_v1", "", "")
	if !strings.HasSuffix(empty, ":nocontent:nopayload:v1") {
		t.Fatalf("empty key = %q", empty)
	}
}
