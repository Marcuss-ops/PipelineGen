package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/timeline"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestNarratedRenderWindowIsSealedAndGOPAligned pins Ticket 02: a 6.2s context
// beat over a 50s source renders 8.0s (192 frames at 24fps, one 48-frame GOP
// boundary), never the full 1,200 frames.
func TestNarratedRenderWindowIsSealedAndGOPAligned(t *testing.T) {
	scene := contract.Scene{ID: "contesto-01", DurationUS: 6_200_000}
	if got := timeline.NarratedRenderWindowMS(scene); got != 8_000 {
		t.Fatalf("render window = %dms, want 8000ms (192 frames, GOP aligned)", got)
	}
	if got := timeline.NarratedRenderUnitWindowMS(scene, 1); got != 8_000 {
		t.Fatalf("single-unit window = %dms, want 8000ms", got)
	}
	// A multi-clip scene has no single window to bound.
	if got := timeline.NarratedRenderUnitWindowMS(scene, 2); got != 0 {
		t.Fatalf("multi-unit window = %dms, want unbounded", got)
	}
}

// TestNarratedRenderWindowSkipsFixedMedia pins that cutaways keep playing the
// complete source: their duration is not narration.
func TestNarratedRenderWindowSkipsFixedMedia(t *testing.T) {
	fixed := contract.Scene{
		ID: "clip-originale-01", DurationUS: 50_000_000,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
	}
	if got := timeline.NarratedRenderWindowMS(fixed); got != 0 {
		t.Fatalf("fixed-media window = %dms, want unbounded", got)
	}
	native := contract.Scene{ID: "clip-originale-02", DurationUS: 50_000_000, NativeClip: true}
	if got := timeline.NarratedRenderWindowMS(native); got != 0 {
		t.Fatalf("native-clip window = %dms, want unbounded", got)
	}
}
