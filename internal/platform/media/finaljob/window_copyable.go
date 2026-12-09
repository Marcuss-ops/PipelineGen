package finaljob

import (
	"fmt"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// FragmentWindowCopyable reports whether the CERTIFIED SOURCE METADATA proves
// that this exact window can be cut by packet copy under identity, without
// starting FFmpeg.
//
// It exists to decide the handoff lane BEFORE any byte is produced. The byte
// census in the preparer remains the authority on what the container really
// carries; this predicate is deliberately conservative and only answers the
// question the certificate can already answer. A plan that contains one window
// this function rejects is prepared in the canonical libx264 lane from the
// start, instead of discovering the rejection after the copy lane already
// produced (and published) fragments the fallback would throw away.
//
// The window is aligned exactly like the copy lane aligns it: the copy starts
// at the previous GOP boundary, so the predicate must measure the same frames
// the preparer would copy, not the requested offset.
func FragmentWindowCopyable(source map[string]any, request segment.VideoSegmentRequest, identity string) error {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return fmt.Errorf("handoff avcC identity is empty")
	}
	if request.FrameCount <= 0 {
		return fmt.Errorf("window requests %d frames", request.FrameCount)
	}
	if request.SourceInUS < 0 {
		return fmt.Errorf("window source offset is negative")
	}
	profile := strings.TrimSpace(stringValue(source["profile_id"]))
	videoOnly := strings.EqualFold(profile, kernelmedia.OverlayVideoOnlyProfileID)
	if !strings.EqualFold(profile, finalJobSegmentProfile) && !videoOnly {
		return fmt.Errorf("source profile %q is not an assembly input profile", profile)
	}
	if !strings.EqualFold(strings.TrimSpace(stringValue(source["extradata_sha256"])), identity) {
		return fmt.Errorf("source decoder configuration does not match the handoff avcC")
	}
	if !boolFromAny(source["copy_eligible"]) {
		return fmt.Errorf("source is not certified copy-eligible")
	}
	if !boolFromAny(source["first_frame_keyframe"]) {
		return fmt.Errorf("source does not certify a keyframe at its first frame")
	}
	if !boolFromAny(source["closed_gop"]) {
		return fmt.Errorf("source does not certify a closed GOP")
	}
	// The reuse lane republishes the container as-is and therefore needs a
	// declared time base; the copy lane re-times the output, so a foreign base
	// is corrected by the remux and is not a blocker here. Only a DECLARED and
	// unaccepted scale is a fact the certificate cannot repair.
	if timeBase := strings.TrimSpace(stringValue(source["time_base"])); timeBase != "" && !finalJobSourceTimeBaseCertified(timeBase) {
		return fmt.Errorf("source declares time base %q, which the assembler does not accept", timeBase)
	}
	// A fragment stream never carries audio. The video-only profile certifies
	// that by itself; the V1 profile must say it explicitly.
	if !videoOnly {
		if _, declared := source["audio_streams"]; !declared || int64Value(source["audio_streams"]) != 0 {
			return fmt.Errorf("source does not declare a video-only stream")
		}
	}
	if int64Value(source["width"]) != int64(finalJobDelivery.Width) ||
		int64Value(source["height"]) != int64(finalJobDelivery.Height) {
		return fmt.Errorf("source geometry is %dx%d, want %dx%d",
			int64Value(source["width"]), int64Value(source["height"]),
			finalJobDelivery.Width, finalJobDelivery.Height)
	}
	if int64Value(source["fps_num"]) != finalJobSegmentFPS ||
		int64Value(source["fps_den"]) != int64(finalJobDelivery.FPS.Den) {
		return fmt.Errorf("source frame rate is %d/%d, want %d/%d",
			int64Value(source["fps_num"]), int64Value(source["fps_den"]),
			finalJobSegmentFPS, int64(finalJobDelivery.FPS.Den))
	}
	frames := int64Value(source["frame_count"])
	if frames <= 0 {
		return fmt.Errorf("source has no certified frame count")
	}
	// The copy lane starts at the GOP boundary at or before SourceInUS.
	start := (request.SourceInUS / 2_000_000) * finalJobSegmentGOP
	if start+request.FrameCount > frames {
		return fmt.Errorf("window [%d,%d) is past the certified source (%d frames)",
			start, start+request.FrameCount, frames)
	}
	return nil
}
