package finaljob

import (
	"testing"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// A one-frame overrun is the muxer's final hold, not a second placement.
// Before 2026-12-08 this split into 120 + 1 frame and the tail started at
// sourceOut-1 frame, which is off the 2s GOP grid: SegmentPreparer rejected it
// with LOCAL_ENCODE_FORBIDDEN/off_gop_grid (r4aa).
func TestFinalJobClipTailSingleFrameOverrunStaysOnePlacement(t *testing.T) {
	const fpsNum, fpsDen = int64(24), int64(1)
	endUS := kerneljob.FrameDurationUSAtFPS(121, fpsNum, fpsDen)
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: endUS,
		SourceInUS: 0, SourceDurationUS: 5_000_000,
		SourceLocked: false, AssetID: "clip", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}}
	segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(base, 0, endUS, nil, 0, fpsNum, fpsDen, nil)
	if err != nil {
		t.Fatal(err)
	}
	if nextFrame != 121 {
		t.Fatalf("next frame = %d, want 121", nextFrame)
	}
	if len(segments) != 1 {
		t.Fatalf("segments = %d, want one placement (120-frame source + held final frame)", len(segments))
	}
	if segments[0].FrameCount != 121 || segments[0].SourceInUS != 0 || segments[0].SourceDurationUS != 5_000_000 {
		t.Fatalf("placement = %+v, want 121 output frames over the 5000000us source window", segments[0])
	}
}
