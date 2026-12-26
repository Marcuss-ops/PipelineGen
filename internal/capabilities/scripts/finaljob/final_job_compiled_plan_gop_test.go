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

func TestBaseSegmentAfterMidClipOverlaySnapsToGOPGrid(t *testing.T) {
	// Regression for 2026-12-26 jakepaul_ep02 (segment-0056 at 6.5s) and
	// mayweather_ep01 (segment-0006 at 8.375s): resuming a certified 2s-GOP
	// base clip after a mid-clip overlay must stay on the 2s GOP grid.
	cases := []struct {
		name      string
		startUS   int64
		endUS     int64
		wantInUS  int64
		sourceDur int64
	}{
		{"jakepaul_ep02_6.5s", 6_500_000, 18_500_000, 6_000_000, 30_000_000},
		{"mayweather_ep01_8.375s", 8_375_000, 33_875_000, 8_000_000, 38_000_000},
		{"already_aligned", 6_000_000, 18_000_000, 6_000_000, 30_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := []FinalJobBaseSegment{{
				StartUS: 0, EndUS: tc.sourceDur,
				SourceInUS: 0, SourceDurationUS: tc.sourceDur,
				AssetID: "clip-split", SHA256: clipTailSHA,
			}}
			physical := map[string]finalJobPhysicalExtent{
				"clip-split": {DurationUS: tc.sourceDur, FrameCount: tc.sourceDur * 24 / 1_000_000},
			}
			startFrame := FinalJobFrameAtUS(tc.startUS, 24, 1)
			segments, _, err := finalJobAppendBaseSegmentsWithPhysical(
				base, tc.startUS, tc.endUS, nil, startFrame, 24, 1, physical,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(segments) != 1 {
				t.Fatalf("segments = %d, want 1", len(segments))
			}
			if segments[0].SourceInUS != tc.wantInUS {
				t.Fatalf("SourceInUS = %d, want %d", segments[0].SourceInUS, tc.wantInUS)
			}
			if segments[0].SourceInUS%2_000_000 != 0 {
				t.Fatalf("SourceInUS = %d is off the 2s GOP grid", segments[0].SourceInUS)
			}
		})
	}
}
