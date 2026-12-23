// Package usecase — extraction_window_bounds.go: refuse a segment window that
// asks for seconds past the end of the source BEFORE any download starts.
//
// Observed live (2026-12-23, 18 jobs): a segment 306–318 on a source that ends
// at ~315.6s. yt-dlp truncates the section at EOF, the local cut produces a
// 9.6s file while the requested window is 12s, and step5a_FFProbeValidate fails
// the job with ffprobe_validation_failed after the download and the cut were
// already paid for. The Python payload builder already refuses such windows
// (ops/tools/clips_payload_builder.py); the Go extraction path did not.
package usecase

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// sourceDurationMarginSec is the tolerance applied when comparing a requested
// segment window with the probed source duration. Video metadata rounds the
// duration to whole seconds while the container is sub-second precise, so a
// window ending within this margin of EOF is legitimate.
const sourceDurationMarginSec = 1.0

// sourceDurationForWindowCheck resolves the real source duration for the
// window check. Best effort by design: a nil callbacks seam, an unwired
// metadata port or a failed metadata fetch returns 0, which disables the
// pre-download check (the staged-block truncation guard still fires after
// download, so the clip is never published). The metadata call is served from
// the search service L1/L2 cache in practice. It NEVER blocks or fails the
// extraction: this is a pre-download saving, not a new hard dependency.
func (s *ExtractionService) sourceDurationForWindowCheck(ctx context.Context, req *youtubetypes.ExtractRequest, videoID string) float64 {
	if s == nil || s.callbacks == nil || req == nil || strings.TrimSpace(req.URL) == "" {
		return 0
	}
	meta, err := s.callbacks.GetVideoInfo(ctx, req.URL)
	if err != nil || meta == nil || meta.Duration <= 0 {
		if s.log != nil {
			s.log.Debug("youtube window check skipped: source duration unavailable",
				zap.String("video_id", videoID), zap.Error(err))
		}
		return 0
	}
	return meta.Duration
}

// segmentWindowsBeyondSource returns the per-index typed error for every
// segment whose requested window ends past the probed source duration. A
// non-positive sourceDuration disables the check (unknown duration).
func segmentWindowsBeyondSource(segments []youtubetypes.Segment, sourceDuration float64) map[int]*ExtractionError {
	if sourceDuration <= 0 {
		return nil
	}
	var out map[int]*ExtractionError
	for i, seg := range segments {
		start, startErr := textutil.ParseTimestamp(seg.Start)
		if startErr != nil {
			continue
		}
		end, endErr := textutil.ParseTimestamp(seg.End)
		if endErr != nil || end <= start {
			continue
		}
		limit := sourceDuration + sourceDurationMarginSec
		if float64(end) <= limit {
			continue
		}
		if out == nil {
			out = make(map[int]*ExtractionError)
		}
		out[i] = NewExtractionError(
			FailureCodeDurationOutOfRange, false,
			fmt.Sprintf("segment window %s-%s ends past the source duration (%.1fs): refusing to truncate a clip at EOF",
				seg.Start, seg.End, sourceDuration), nil)
	}
	return out
}

// stagedBlockTruncated reports whether the probed duration of a staged section
// is shorter than the requested window beyond tolerance: the source ended
// before the window did (EOF truncation). A zero/unknown duration or a
// whole-source receipt never reports truncation.
func stagedBlockTruncated(block sectionBlock, factsDuration, expectedSeconds float64, wholeSource bool) (float64, bool) {
	if wholeSource || factsDuration <= 0 || expectedSeconds <= 0 {
		return 0, false
	}
	shortfall := expectedSeconds - factsDuration
	if shortfall <= stagedTruncationTolerance(expectedSeconds) {
		return 0, false
	}
	return shortfall, true
}

// stagedTruncationTolerance is the frame-scale slack accepted between the
// requested window and the staged bytes: one keyframe interleave plus rounding
// of the whole-second section boundaries.
func stagedTruncationTolerance(expectedSeconds float64) float64 {
	tolerance := expectedSeconds * 0.02
	if tolerance < 0.5 {
		tolerance = 0.5
	}
	return tolerance
}
