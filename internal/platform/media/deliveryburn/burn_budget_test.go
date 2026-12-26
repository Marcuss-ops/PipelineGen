package deliveryburn

import (
	"context"
	"strings"
	"testing"
)

// PA §2: every ffmpeg launcher must join the shared media budget and must fail
// while queued when its context is cancelled. This runs before ffmpeg starts.
func TestSampleFrameHonoursCancelledMediaBudget(t *testing.T) {
	t.Setenv("VELOX_MEDIA_BUDGET_MODE", "shared")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := SampleFrame(ctx, "unused.mp4", 0, 16, 16)
	if err == nil || !strings.Contains(err.Error(), "media budget") {
		t.Fatalf("SampleFrame error = %v, want media budget cancellation", err)
	}
}
