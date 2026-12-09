package finaljob

// Property test for the GOP invariant of the final-job base compiler.
//
// The regression tests pin two concrete failures (r4aa, r4ab). This file pins
// the RULE they were instances of: every placement the compiler emits must
// start at the certified cut start of the source window, never at
// sourceOut-chunkDuration, and every placement must stay inside the source.
// A residual tail that starts anywhere else is off the GOP grid by
// construction and SegmentPreparer rejects it with
// LOCAL_ENCODE_FORBIDDEN/off_gop_grid after the whole voiceover stage.
//
// The enumeration is deterministic (fixed seed) so a failure is reproducible
// from the test name alone, and it covers the four classes the audit asks for:
// residual durations, clips shorter than the narration, non-zero source
// offsets and fractional frame rates.

import (
	"math/rand"
	"testing"
)

func TestFinalJobBaseCompilerKeepsEveryPlacementOnTheCertifiedCutStart(t *testing.T) {
	frameRates := []struct {
		name     string
		num, den int64
	}{
		{"24fps", 24, 1},
		{"25fps", 25, 1},
		{"ntsc-30000-1001", 30000, 1001},
	}
	// 0 is the canonical whole-file cut; 2s is a GOP-aligned editorial cut;
	// 1s is a cut that is NOT on the 2s grid, which is exactly the case the
	// compiler must not "fix" by moving the start.
	cutOffsetsUS := []int64{0, 1_000_000, 2_000_000}

	rng := rand.New(rand.NewSource(20261209))
	for _, rate := range frameRates {
		for _, cutIn := range cutOffsetsUS {
			for iteration := 0; iteration < 40; iteration++ {
				frameUS := FinalJobFrameStartUS(1, rate.num, rate.den)
				// Source lengths: whole frames, one microsecond short, one over,
				// and a short clip (1–3 frames) that cannot cover the narration.
				sourceFrames := int64(1 + rng.Intn(120))
				sourceDurationUS := FinalJobFrameStartUS(sourceFrames, rate.num, rate.den)
				switch iteration % 4 {
				case 1:
					sourceDurationUS--
				case 2:
					sourceDurationUS++
				case 3:
					sourceFrames = int64(1 + rng.Intn(3))
					sourceDurationUS = FinalJobFrameStartUS(sourceFrames, rate.num, rate.den)
				}
				if sourceDurationUS <= frameUS {
					sourceDurationUS = frameUS
				}
				// Timeline: sometimes shorter than the source, sometimes longer
				// (the overrun case), never zero.
				timelineFrames := int64(1 + rng.Intn(int(sourceFrames)+30))
				endUS := FinalJobFrameStartUS(timelineFrames, rate.num, rate.den)

				base := []FinalJobBaseSegment{{
					StartUS: 0, EndUS: endUS,
					SourceInUS: cutIn, SourceDurationUS: sourceDurationUS,
					AssetID: "clip-prop", SHA256: clipTailSHA,
				}}
				physical := map[string]finalJobPhysicalExtent{
					"clip-prop": {DurationUS: sourceDurationUS, FrameCount: sourceFrames},
				}

				segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(
					base, 0, endUS, nil, 0, rate.num, rate.den, physical,
				)
				if err != nil {
					t.Fatalf("%s cut=%d src=%d timeline=%d: unexpected error: %v",
						rate.name, cutIn, sourceDurationUS, endUS, err)
				}
				wantFrames := finalJobFramesCoveringUS(endUS, rate.num, rate.den)
				if nextFrame != wantFrames {
					t.Fatalf("%s cut=%d src=%d timeline=%d: coverage=%d, want %d",
						rate.name, cutIn, sourceDurationUS, endUS, nextFrame, wantFrames)
				}
				var covered int64
				for _, segment := range segments {
					if segment.FrameCount <= 0 {
						t.Fatalf("%s cut=%d: segment %s has %d frames",
							rate.name, cutIn, segment.SegmentID, segment.FrameCount)
					}
					if segment.SourceDurationUS <= 0 {
						t.Fatalf("%s cut=%d: segment %s has a non-positive source window %d",
							rate.name, cutIn, segment.SegmentID, segment.SourceDurationUS)
					}
					if segment.SourceInUS < 0 {
						t.Fatalf("%s cut=%d: segment %s starts at a negative source offset %d",
							rate.name, cutIn, segment.SegmentID, segment.SourceInUS)
					}
					if segment.SourceInUS+segment.SourceDurationUS > cutIn+sourceDurationUS {
						t.Fatalf("%s cut=%d src=%d: segment %s window %d+%d exceeds the source",
							rate.name, cutIn, sourceDurationUS, segment.SegmentID,
							segment.SourceInUS, segment.SourceDurationUS)
					}
					// The invariant: a placement starts at the certified cut
					// start. The only documented exception is the clamp of a
					// window that exceeds the source, which cannot happen while
					// the timeline fits inside the source.
					if endUS <= sourceDurationUS && segment.SourceInUS != cutIn {
						t.Fatalf("%s cut=%d src=%d timeline=%d: segment %s starts at %d, off the certified cut start %d",
							rate.name, cutIn, sourceDurationUS, endUS, segment.SegmentID,
							segment.SourceInUS, cutIn)
					}
					covered += segment.FrameCount
				}
				if covered != wantFrames {
					t.Fatalf("%s cut=%d src=%d timeline=%d: segments cover %d frames, want %d",
						rate.name, cutIn, sourceDurationUS, endUS, covered, wantFrames)
				}
			}
		}
	}
}

// TestFinalJobBaseCompilerNeverEmitsAnOffGridResidualTail is the direct
// statement of the r4aa failure: when the narration outlasts the source, the
// residual must be a prefix of the certified window, not a tail computed as
// sourceOut-chunkDuration.
func TestFinalJobBaseCompilerNeverEmitsAnOffGridResidualTail(t *testing.T) {
	const (
		fpsNum = 24
		fpsDen = 1
		cutIn  = 2_000_000
	)
	sourceDurationUS := FinalJobFrameStartUS(120, fpsNum, fpsDen) // 5,000,000us
	for _, timelineFrames := range []int64{121, 130, 240, 241, 250, 251, 480} {
		endUS := FinalJobFrameStartUS(timelineFrames, fpsNum, fpsDen)
		base := []FinalJobBaseSegment{{
			StartUS: 0, EndUS: endUS,
			SourceInUS: cutIn, SourceDurationUS: sourceDurationUS,
			AssetID: "clip-tail", SHA256: clipTailSHA,
		}}
		physical := map[string]finalJobPhysicalExtent{
			"clip-tail": {DurationUS: sourceDurationUS, FrameCount: 120},
		}
		segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(
			base, 0, endUS, nil, 0, fpsNum, fpsDen, physical,
		)
		if err != nil {
			t.Fatalf("timeline=%d: %v", timelineFrames, err)
		}
		if nextFrame != timelineFrames {
			t.Fatalf("timeline=%d: coverage=%d", timelineFrames, nextFrame)
		}
		for _, segment := range segments {
			if segment.SourceInUS != cutIn {
				t.Fatalf("timeline=%d: segment %s starts at %d, want the certified cut start %d (off-GOP residual tail)",
					timelineFrames, segment.SegmentID, segment.SourceInUS, cutIn)
			}
		}
	}
}
