package finaljob

import (
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// copyableWindowSource builds the certified metadata block the preparer reads.
// Values mirror finalJobPreparedRef so the test fails if the predicate and the
// reference writer ever disagree about a key.
func copyableWindowSource(identity string) map[string]any {
	return map[string]any{
		"profile_id":           finalJobSegmentProfile,
		"copy_eligible":        true,
		"first_frame_keyframe": true,
		"closed_gop":           true,
		"extradata_sha256":     identity,
		"frame_count":          int64(480),
		"width":                int64(finalJobDelivery.Width),
		"height":               int64(finalJobDelivery.Height),
		"fps_num":              finalJobSegmentFPS,
		"fps_den":              int64(finalJobDelivery.FPS.Den),
		"audio_streams":        int64(0),
		"time_base":            "1/90000",
	}
}

func copyableWindowRequest(identity string) segment.VideoSegmentRequest {
	return segment.VideoSegmentRequest{
		SegmentID:       "segment-0001",
		SourceInUS:      2_000_000,
		FrameCount:      48,
		ExtradataSHA256: identity,
	}
}

func TestFragmentWindowCopyableAcceptsACertifiedWindow(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	source := copyableWindowSource(identity)
	if err := FragmentWindowCopyable(source, copyableWindowRequest(identity), identity); err != nil {
		t.Fatalf("a certified window must be copyable: %v", err)
	}
}

func TestFragmentWindowCopyableRejectsTheFactThatBlocksTheLane(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"no copy eligibility", func(s map[string]any) { s["copy_eligible"] = false }, "copy-eligible"},
		{"gop not closed", func(s map[string]any) { s["closed_gop"] = false }, "closed GOP"},
		{"first frame is not a keyframe", func(s map[string]any) { s["first_frame_keyframe"] = false }, "keyframe"},
		{"foreign decoder configuration", func(s map[string]any) { s["extradata_sha256"] = strings.Repeat("b", 64) }, "decoder configuration"},
		{"audio declared", func(s map[string]any) { s["audio_streams"] = int64(1) }, "video-only"},
		{"audio not declared on the V1 profile", func(s map[string]any) { delete(s, "audio_streams") }, "video-only"},
		{"foreign time base", func(s map[string]any) { s["time_base"] = "1/24000" }, "time base"},
		{"wrong geometry", func(s map[string]any) { s["width"] = int64(1280) }, "geometry"},
		{"wrong frame rate", func(s map[string]any) { s["fps_num"] = int64(25) }, "frame rate"},
		{"no certified frame count", func(s map[string]any) { delete(s, "frame_count") }, "frame count"},
		{"window past the source", func(s map[string]any) { s["frame_count"] = int64(48) }, "past the certified source"},
		{"unknown profile", func(s map[string]any) { s["profile_id"] = "SOME_OTHER_PROFILE" }, "assembly input profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := copyableWindowSource(identity)
			tc.mutate(source)
			err := FragmentWindowCopyable(source, copyableWindowRequest(identity), identity)
			if err == nil {
				t.Fatalf("metadata %q must reject the copy lane", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to name %q", err, tc.want)
			}
		})
	}
}

// The video-only profile certifies its own stream count: a clip.render output
// carries no audio_streams key, and requiring it would send every V3 artifact
// back to the encoder for a fact its profile already states.
func TestFragmentWindowCopyableAcceptsTheVideoOnlyProfileWithoutStreamDeclaration(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	source := copyableWindowSource(identity)
	delete(source, "audio_streams")
	source["profile_id"] = kernelmedia.OverlayVideoOnlyProfileID
	if err := FragmentWindowCopyable(source, copyableWindowRequest(identity), identity); err != nil {
		t.Fatalf("video-only profile must supply the stream count: %v", err)
	}
}

func TestFragmentWindowCopyableRejectsAnEmptyIdentity(t *testing.T) {
	source := copyableWindowSource("")
	request := copyableWindowRequest("")
	if err := FragmentWindowCopyable(source, request, ""); err == nil {
		t.Fatal("an empty handoff identity must not be treated as copyable")
	}
}

// The window is aligned to the GOP boundary exactly like the copy lane, so a
// request that starts mid-GOP is measured from the earlier boundary. 480
// frames cover 10 GOPs; a request at 2s with 48 frames must fit, one with 49
// must not.
func TestFragmentWindowCopyableMeasuresTheAlignedWindow(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	source := copyableWindowSource(identity)
	source["frame_count"] = int64(48) // 0..47

	exact := copyableWindowRequest(identity)
	exact.SourceInUS = 0 // the window starts at frame 0 and covers all 48 frames
	if err := FragmentWindowCopyable(source, exact, identity); err != nil {
		t.Fatalf("the aligned window fits exactly: %v", err)
	}
	oneTooMany := exact
	oneTooMany.FrameCount = 49
	if err := FragmentWindowCopyable(source, oneTooMany, identity); err == nil {
		t.Fatal("a window one frame past the source must be rejected")
	}
}
