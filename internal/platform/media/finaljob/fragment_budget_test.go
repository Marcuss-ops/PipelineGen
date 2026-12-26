package finaljob

import (
	"context"
	"strings"
	"testing"

	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// PA §2: final-job fragment commands are ffmpeg work, not probes. The zero
// preparer is enough because the budget gate runs before any field is read.
func TestFragmentCommandsHonourCancelledMediaBudget(t *testing.T) {
	t.Setenv("VELOX_MEDIA_BUDGET_MODE", "shared")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var p *SegmentPreparer
	err := p.copyCertifiedWindow(ctx, "src.mp4", "out.mp4", segment.VideoSegmentRequest{})
	if err == nil || !strings.Contains(err.Error(), "media budget") {
		t.Fatalf("copyCertifiedWindow error = %v, want media budget cancellation", err)
	}
}
