package finaljob

// Regression for job_1796802452861979722_5259c8b7 (2026-12-09): a residual
// chunk after a full source pass was emitted at sourceOut-chunkDuration
// (1,083,333us), which is off the 2s GOP grid, so SegmentPreparer refused the
// segment with LOCAL_ENCODE_FORBIDDEN/off_gop_grid after the whole voiceover
// stage had already been spent.

import "testing"

func TestResidualChunkStaysOnGOPGrid(t *testing.T) {
	// 120 frames at 24fps = exactly 5,000,000us: the whole source window.
	// The timeline needs 250 frames, so the composer emits 120 + 120 + 10.
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: FinalJobFrameStartUS(250, 24, 1),
		SourceInUS: 0, SourceDurationUS: 5_000_000,
		AssetID: "clip-06", SHA256: clipTailSHA,
	}}
	physical := map[string]finalJobPhysicalExtent{
		"clip-06": {DurationUS: 5_000_000, FrameCount: 120},
	}

	segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(
		base, 0, FinalJobFrameStartUS(250, 24, 1), nil, 0, 24, 1, physical,
	)
	if err != nil {
		t.Fatalf("residual overrun: %v", err)
	}
	if nextFrame != 250 {
		t.Fatalf("coverage = %d frames, want 250", nextFrame)
	}
	if len(segments) != 3 {
		t.Fatalf("segments = %d (%+v), want 3 (two full passes + residual)", len(segments), segments)
	}
	for _, segment := range segments {
		if segment.SourceInUS%2_000_000 != 0 {
			t.Fatalf("segment %s starts at source_in_us=%d, off the 2s GOP grid", segment.SegmentID, segment.SourceInUS)
		}
		if segment.SourceInUS+segment.SourceDurationUS > 5_000_000 {
			t.Fatalf("segment %s window %d+%d exceeds the source", segment.SegmentID, segment.SourceInUS, segment.SourceDurationUS)
		}
	}
	last := segments[len(segments)-1]
	if last.FrameCount != 10 || last.SourceInUS != 0 {
		t.Fatalf("residual = %d frames from %dus, want 10 frames from the aligned cut start 0", last.FrameCount, last.SourceInUS)
	}
}
