// Package usecase — extraction_window_bounds_test.go: a segment window that
// asks for seconds past the end of the source must be refused BEFORE any
// download, and a staged block that came back shorter than its window must
// fail with a typed truncation code instead of cutting a short clip.
package usecase

import (
	"errors"
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
)

func TestSegmentWindowsBeyondSource_RefusesWindowPastEOF(t *testing.T) {
	segments := []youtubetypes.Segment{
		{Start: "00:04:00", End: "00:04:20"}, // 240-260: inside a 315.6s source
		{Start: "00:05:06", End: "00:05:18"}, // 306-318: past the 315.6s EOF
		{Start: "00:05:00", End: "00:05:15"}, // 300-315: ends within the margin
	}
	beyond := segmentWindowsBeyondSource(segments, 315.6)
	if len(beyond) != 1 {
		t.Fatalf("refused segments = %d, want 1 (%v)", len(beyond), beyond)
	}
	err, ok := beyond[1]
	if !ok {
		t.Fatalf("segment 1 (306-318) was not refused; got %v", beyond)
	}
	var typed *ExtractionError
	if !errors.As(err, &typed) {
		t.Fatalf("refusal is not a typed ExtractionError: %T", err)
	}
	if typed.Retryable {
		t.Fatalf("an EOF window is terminal: retrying the same seconds cannot extend the source")
	}
	if typed.Code != FailureCodeDurationOutOfRange {
		t.Fatalf("code = %s, want %s", typed.Code, FailureCodeDurationOutOfRange)
	}
}

func TestSegmentWindowsBeyondSource_UnknownDurationDisablesCheck(t *testing.T) {
	segments := []youtubetypes.Segment{{Start: "00:05:06", End: "00:05:18"}}
	if beyond := segmentWindowsBeyondSource(segments, 0); len(beyond) != 0 {
		t.Fatalf("unknown duration must disable the check, got %v", beyond)
	}
}

func TestStagedBlockTruncated_RefusesEOFShortfall(t *testing.T) {
	block := sectionBlock{StartSec: 306, EndSec: 318, SegmentIndexes: []int{1}}
	shortfall, truncated := stagedBlockTruncated(block, 9.6, 12, false)
	if !truncated {
		t.Fatalf("a 9.6s block for a 12s window must be reported as truncated")
	}
	if shortfall < 2.3 || shortfall > 2.5 {
		t.Fatalf("shortfall = %.2f, want ~2.4", shortfall)
	}
	if _, truncated := stagedBlockTruncated(block, 11.9, 12, false); truncated {
		t.Fatalf("a 0.1s shortfall is frame rounding, not truncation")
	}
	if _, truncated := stagedBlockTruncated(block, 9.6, 12, true); truncated {
		t.Fatalf("a whole-source receipt reports the full duration, never a block truncation")
	}
	if _, truncated := stagedBlockTruncated(block, 0, 12, false); truncated {
		t.Fatalf("unknown duration must not be reported as truncation")
	}
}

func TestValidateFFProbeReport_FrameToleranceRejectsEOFShortfall(t *testing.T) {
	base := &youtubeports.FFProbeReport{
		ContainerReadable:  true,
		VideoStreamPresent: true,
		AudioPresent:       true,
		Width:              1920,
		Height:             1080,
		FPS:                30,
	}
	short := *base
	short.DurationSeconds = 9.6
	if err := validateFFProbeReport(&short, "clip.mp4", 12, false); err == nil {
		t.Fatalf("12s expected vs 9.6s real must still fail closed")
	}
	rounding := *base
	rounding.DurationSeconds = 11.7
	if err := validateFFProbeReport(&rounding, "clip.mp4", 12, false); err != nil {
		t.Fatalf("12s expected vs 11.7s real is boundary rounding and must be accepted: %v", err)
	}
}
