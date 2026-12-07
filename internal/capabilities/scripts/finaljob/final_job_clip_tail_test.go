package finaljob

import (
	"testing"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func TestFinalJobClipTailSplitsOverrun(t *testing.T) {
	const fpsNum, fpsDen = int64(24), int64(1)
	endUS := kerneljob.FrameDurationUSAtFPS(121, fpsNum, fpsDen)
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: endUS,
		SourceInUS: 0, SourceDurationUS: 5_000_000,
		SourceLocked: false, AssetID: "clip", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}}
	segments, nextFrame, err := finalJobAppendBaseSegments(base, 0, endUS, nil, 0, fpsNum, fpsDen)
	if err != nil {
		t.Fatal(err)
	}
	if nextFrame != 121 {
		t.Fatalf("next frame = %d, want 121", nextFrame)
	}
	if len(segments) != 2 {
		t.Fatalf("segments = %d, want 2 (120-frame source + 1-frame clip tail)", len(segments))
	}
	if segments[0].FrameCount != 120 || segments[0].SourceInUS != 0 || segments[0].SourceDurationUS != 5_000_000 {
		t.Fatalf("full chunk = %+v, want 120 frames from the source start", segments[0])
	}
	if segments[1].FrameCount != 1 {
		t.Fatalf("tail frames = %d, want 1", segments[1].FrameCount)
	}
	if got := segments[1].SourceInUS + segments[1].SourceDurationUS; got != 5_000_000 {
		t.Fatalf("tail source extent = %d, want the clip source end 5000000", got)
	}
}
