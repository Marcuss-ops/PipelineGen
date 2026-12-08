// process_segment_step3to5_test.go — pins the pre-cut eligibility tightening:
// a stream copy is only allowed for a segment that starts exactly at the staged
// source's origin (the staged file's opening IDR). Mid-file segments must
// render once, otherwise the copy starts at the nearest preceding keyframe and
// publishes the wrong seconds with a perfectly valid-looking file.
package usecase

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func TestStagedBoundaryKeyframeAligned(t *testing.T) {
	cases := []struct {
		name   string
		start  int
		offset float64
		want   bool
	}{
		{"segment at whole-source origin", 0, 0, true},
		{"segment at block origin", 120, 120, true},
		{"segment mid-block", 140, 120, false},
		{"segment before staged origin", 100, 120, false},
		{"fractional offset within tolerance", 90, 90.0000001, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stagedBoundaryKeyframeAligned(tc.start, tc.offset); got != tc.want {
				t.Fatalf("stagedBoundaryKeyframeAligned(%d, %v) = %v, want %v", tc.start, tc.offset, got, tc.want)
			}
		})
	}
}

// TestStagedCutMode_MidFileSegmentNeverCopies is the end-to-end intent of the
// rule: even a fully canonical staged source must not be stream-copied for a
// segment that starts mid-file.
func TestStagedCutMode_MidFileSegmentNeverCopies(t *testing.T) {
	target := mediaexec.VideoProfile{}.WithDefaults()
	facts := mediaexec.MediaFacts{
		VideoCodec:           "h264",
		PixelFormat:          "yuv420p",
		VideoExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		Width:                target.Width,
		Height:               target.Height,
		FPSNum:               target.FPSNum,
		FPSDen:               target.FPSDen,
		HasAudio:             true,
		AudioCodec:           "aac",
		SampleRate:           target.SampleRate,
		Channels:             target.Channels,
	}

	cases := []struct {
		name   string
		start  int
		offset float64
		want   mediaexec.CutMode
	}{
		{"origin segment copies", 0, 0, mediaexec.CutModeCopy},
		{"mid-file segment renders", 260, 0, mediaexec.CutModeNormalize},
		{"block-origin segment copies", 600, 600, mediaexec.CutModeCopy},
		{"mid-block segment renders", 620, 600, mediaexec.CutModeNormalize},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mediaexec.ResolveCutMode(mediaexec.CutEligibilityInput{
				Source:         facts,
				Target:         target,
				StartSec:       float64(tc.start),
				EndSec:         float64(tc.start + 30),
				KeepAudio:      true,
				StreamCopySafe: stagedBoundaryKeyframeAligned(tc.start, tc.offset),
			})
			if got != tc.want {
				t.Fatalf("cut mode for start=%d offset=%v = %q, want %q", tc.start, tc.offset, got, tc.want)
			}
		})
	}
}
