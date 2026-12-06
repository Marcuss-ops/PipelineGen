package timeline

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// Ticket 10/11: a clip with no explicit editorial window and no clip-audio
// intent means "use the complete source". The physical duration is the only
// authoritative bound; a missing duration still fails closed.
func TestClipVisualWindowFallsBackToPhysicalDuration(t *testing.T) {
	clip := &contract.ClipReference{ID: "yt_abc_1_2_v1", DurationUS: 60_000_000, DurationSource: "probe"}
	inUS, durationUS := clipVisualWindowUS(clip, nil)
	if inUS != 0 || durationUS != 60_000_000 {
		t.Fatalf("window = [%d,%d], want the full 60,000,000us source", inUS, durationUS)
	}

	// An explicit cut still wins over the complete source.
	cut := &contract.ClipReference{ID: "yt_abc_1_2_v1", DurationUS: 60_000_000, SourceInMS: 5_000, SourceOutMS: 25_000}
	inUS, durationUS = clipVisualWindowUS(cut, nil)
	if inUS != 5_000_000 || durationUS != 20_000_000 {
		t.Fatalf("explicit cut = [%d,%d], want [5000000,20000000]", inUS, durationUS)
	}

	// Unknown duration without a window stays unusable (fail closed).
	unknown := &contract.ClipReference{ID: "yt_unknown_1_2_v1"}
	inUS, durationUS = clipVisualWindowUS(unknown, nil)
	if inUS != 0 || durationUS != 0 {
		t.Fatalf("unknown clip window = [%d,%d], want zero", inUS, durationUS)
	}
}
