package audiopitch

import (
	"context"
	"strings"
	"testing"
)

// PA §2: pitch and decode are ffmpeg processes and join the same cap as the
// encoders. A cancelled context is rejected before any binary is started.
func TestPitchLaunchersHonourCancelledMediaBudget(t *testing.T) {
	t.Setenv("VELOX_MEDIA_BUDGET_MODE", "shared")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := NormalizePitch(ctx, "in.mp3", "out.mp3", 1.1); err == nil || !strings.Contains(err.Error(), "media budget") {
		t.Fatalf("NormalizePitch error = %v, want media budget cancellation", err)
	}
	if _, err := DecodeMono16k(ctx, "in.mp3"); err == nil || !strings.Contains(err.Error(), "media budget") {
		t.Fatalf("DecodeMono16k error = %v, want media budget cancellation", err)
	}
}
