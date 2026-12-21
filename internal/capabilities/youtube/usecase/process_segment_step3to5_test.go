// process_segment_step3to5_test.go — pins the pre-cut eligibility tightening:
// a stream copy is only allowed for a segment that starts exactly at the staged
// source's origin (the staged file's opening IDR). Mid-file segments must
// render once, otherwise the copy starts at the nearest preceding keyframe and
// publishes the wrong seconds with a perfectly valid-looking file.
package usecase

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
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

// canonicalStagedFacts is a staged source that fully conforms to the delivery
// profile, i.e. the only shape where a stream copy is ever eligible.
func canonicalStagedFacts() mediaexec.MediaFacts {
	target := mediaexec.VideoProfile{}.WithDefaults()
	return mediaexec.MediaFacts{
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
}

// TestResolveSegmentCutMode_CopyrightForcesRender pins the interaction the
// executor enforces from its side: a copyright treatment is an FFmpeg filter
// chain, so cut_copy is rejected. The Go decision must therefore never
// resolve Copy for a treated segment — not even for the one segment that is
// provably keyframe aligned and would otherwise copy.
func TestResolveSegmentCutMode_CopyrightForcesRender(t *testing.T) {
	facts := canonicalStagedFacts()
	target := mediaexec.VideoProfile{}.WithDefaults()
	base := youtubetypes.ProcessSegmentCommand{
		PreDownloadedPath:      "/tmp/staged.mp4",
		PreDownloadedOffsetSec: 0,
		SourceFacts:            &facts,
	}

	untreated := base
	if got := resolveSegmentCutMode(untreated, target, 0, 30, true); got != mediaexec.CutModeCopy {
		t.Fatalf("untreated origin segment = %q, want %q (fixture must stay copy-eligible)", got, mediaexec.CutModeCopy)
	}

	treated := base
	treated.Copyright = &youtubetypes.CopyrightTransform{ZoomPercent: 5, Mirror: true, OldTVAudio: true}
	if got := resolveSegmentCutMode(treated, target, 0, 30, true); got != mediaexec.CutModeNormalize {
		t.Fatalf("treated origin segment = %q, want %q", got, mediaexec.CutModeNormalize)
	}

	// A present but all-off block is a no-op in the executor: it must not
	// cost a re-encode.
	inert := base
	inert.Copyright = &youtubetypes.CopyrightTransform{}
	if got := resolveSegmentCutMode(inert, target, 0, 30, true); got != mediaexec.CutModeCopy {
		t.Fatalf("inert treatment block = %q, want %q", got, mediaexec.CutModeCopy)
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

// TestResolveSegmentCutModePolicy_CopyFirstCanaryFlag pins the rollback lever:
// with copy-first disabled every segment renders once even when the staged
// source would be copy-eligible, and the target/copyright decision is unchanged.
func TestResolveSegmentCutModePolicy_CopyFirstCanaryFlag(t *testing.T) {
	facts := canonicalStagedFacts()
	target := mediaexec.VideoProfile{}.WithDefaults()
	cmd := youtubetypes.ProcessSegmentCommand{
		PreDownloadedPath:      "/tmp/staged.mp4",
		PreDownloadedOffsetSec: 0,
		SourceFacts:            &facts,
	}
	if got := resolveSegmentCutModePolicy(cmd, target, 0, 30, true, true); got != mediaexec.CutModeCopy {
		t.Fatalf("copy-first enabled = %q, want %q", got, mediaexec.CutModeCopy)
	}
	if got := resolveSegmentCutModePolicy(cmd, target, 0, 30, true, false); got != mediaexec.CutModeNormalize {
		t.Fatalf("copy-first disabled = %q, want %q", got, mediaexec.CutModeNormalize)
	}
}

// Every unproven input must fall back to the certified x264 path: no staged
// facts, a mid-block start (no opening IDR), or no staged file at all.
func TestResolveSegmentCutModePolicy_FallbackOnUnprovenInputs(t *testing.T) {
	facts := canonicalStagedFacts()
	target := mediaexec.VideoProfile{}.WithDefaults()
	cases := []struct {
		name string
		cmd  youtubetypes.ProcessSegmentCommand
		at   int
	}{
		{
			name: "no probed facts",
			cmd: youtubetypes.ProcessSegmentCommand{
				PreDownloadedPath: "/tmp/staged.mp4",
			},
			at: 0,
		},
		{
			name: "no staged source",
			cmd: youtubetypes.ProcessSegmentCommand{
				SourceFacts: &facts,
			},
			at: 0,
		},
		{
			name: "mid-block start without opening IDR",
			cmd: youtubetypes.ProcessSegmentCommand{
				PreDownloadedPath:      "/tmp/staged.mp4",
				PreDownloadedOffsetSec: 120,
				SourceFacts:            &facts,
			},
			at: 140,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveSegmentCutModePolicy(tc.cmd, target, tc.at, tc.at+30, true, true); got != mediaexec.CutModeNormalize {
				t.Fatalf("cut mode = %q, want %q", got, mediaexec.CutModeNormalize)
			}
		})
	}
}

// TestResolveSegmentCutMode_StreamCopiedStageNeverCopies pins the stream-copied
// staged section guard: a section fetched with ForceKeyframes=false carries the
// keyframe pre-roll behind the MP4 edit list, so t=0 presents the requested
// start but a -c copy cut would emit the pre-roll (wrong first seconds and
// longer duration). The canonical accurate-seek render trims it, so the
// resolver must deny copy mode for every segment of a stream-copied block.
func TestResolveSegmentCutMode_StreamCopiedStageNeverCopies(t *testing.T) {
	facts := canonicalStagedFacts()
	target := mediaexec.VideoProfile{}.WithDefaults()
	cmd := youtubetypes.ProcessSegmentCommand{
		PreDownloadedPath:         "/tmp/staged.mp4",
		PreDownloadedOffsetSec:    600,
		PreDownloadedStreamCopied: true,
		SourceFacts:               &facts,
	}
	if got := resolveSegmentCutMode(cmd, target, 600, 630, true); got != mediaexec.CutModeNormalize {
		t.Fatalf("stream-copied origin segment = %q, want %q", got, mediaexec.CutModeNormalize)
	}
	// Control: the same command without the stream-copied marker stays
	// copy-eligible (force-keyframed stage with an IDR at its t=0).
	control := cmd
	control.PreDownloadedStreamCopied = false
	if got := resolveSegmentCutMode(control, target, 600, 630, true); got != mediaexec.CutModeCopy {
		t.Fatalf("force-keyframed origin segment = %q, want %q", got, mediaexec.CutModeCopy)
	}
}
