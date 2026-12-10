package scriptgeneration

import (
	"encoding/json"
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
	platformfinaljob "github.com/Marcuss-ops/PipelineGen/internal/platform/media/finaljob"
)

// TestAlignFinalJobSegmentSourceWindowsClampsOneFrameShortPreparedSource pins
// the ticket-12 contract: when a prepared source carries one frame fewer than
// its planned output window, runtime is copy-only and cannot clone the tail.
// The placement is clamped to the certified frames and every later placement
// moves back by that frame, so the track stays contiguous and the video is at
// most one frame shorter than the audio master.
func TestAlignFinalJobSegmentSourceWindowsClampsOneFrameShortPreparedSource(t *testing.T) {
	plan := finalJobCompiledPlan{
		DurationUS: 15_000_000,
		Output:     finalJobPlanOutputBlock(),
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{
			{SegmentID: "short-source", AssetID: "short", SHA256: strings.Repeat("a", 64), TimelineStartFrame: 0, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000},
			{SegmentID: "short-source-two", AssetID: "short-two", SHA256: strings.Repeat("b", 64), TimelineStartFrame: 120, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000},
			{SegmentID: "next", AssetID: "next", SHA256: strings.Repeat("c", 64), TimelineStartFrame: 240, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000},
		}}},
		Assets: []finalJobPlanAsset{
			{AssetID: "short", SHA256: strings.Repeat("a", 64), SizeBytes: 1, Kind: "video", DurationUS: 4_958_332, FrameCount: 119},
			{AssetID: "short-two", SHA256: strings.Repeat("b", 64), SizeBytes: 2, Kind: "video", DurationUS: 5_000_000, FrameCount: 120},
			{AssetID: "next", SHA256: strings.Repeat("c", 64), SizeBytes: 3, Kind: "video", DurationUS: 5_000_000, FrameCount: 120},
		},
	}

	if err := alignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("alignFinalJobSegmentSourceWindows: %v", err)
	}
	if err := finalJobValidateVideoCoverage(plan); err != nil {
		t.Fatalf("aligned plan must preserve continuous output coverage: %v", err)
	}
	if err := validateFinalJobPlanBindingRules(plan); err != nil {
		t.Fatalf("one-frame-short prepared source window must remain admissible: %v", err)
	}
	segments := plan.VideoTracks[0].Segments
	if segments[0].FrameCount != 119 || segments[1].FrameCount != 120 || segments[1].TimelineStartFrame != 119 || segments[2].TimelineStartFrame != 239 {
		t.Fatalf("timeline = frames %d/%d with starts %d/%d; want 119/120 with starts 119/239", segments[0].FrameCount, segments[1].FrameCount, segments[1].TimelineStartFrame, segments[2].TimelineStartFrame)
	}
	if segments[0].SourceInUS != 0 || segments[0].SourceDurationUS != 4_958_332 {
		t.Fatalf("source window = %d + %d; want available 119-frame source extent 0 + 4958332", segments[0].SourceInUS, segments[0].SourceDurationUS)
	}
	if err := alignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("second alignment pass: %v", err)
	}
	if got := plan.VideoTracks[0].Segments[0]; got.FrameCount != 119 || got.SourceDurationUS != 4_958_332 {
		t.Fatalf("second alignment changed source/timeline windows: %+v", got)
	}
}

// TestAlignFinalJobSegmentSourceWindowsCertifiesOffGridClip pins the exact r9
// failure: a 75,010ms container is 1,800 frames at 24 fps, while the scene
// asked for 1,801. The plan must certify the whole-frame extent (75,000ms),
// not ask the copy gate for a frame past the source. The gate that refused job
// 1796850080685967373 with window_past_source is exercised directly.
func TestAlignFinalJobSegmentSourceWindowsCertifiesOffGridClip(t *testing.T) {
	clipSHA := strings.Repeat("f", 64)
	nextSHA := strings.Repeat("a", 64)
	plan := finalJobCompiledPlan{
		DurationUS: 80_010_000,
		Output:     finalJobPlanOutputBlock(),
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{
			{SegmentID: "segment-0055", AssetID: "clip-75010", SHA256: clipSHA, TimelineStartFrame: 0, FrameCount: 1801, SourceInUS: 0, SourceDurationUS: 75_010_000},
			{SegmentID: "segment-0056", AssetID: "next", SHA256: nextSHA, TimelineStartFrame: 1801, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000},
		}}},
		Assets: []finalJobPlanAsset{
			{AssetID: "clip-75010", SHA256: clipSHA, SizeBytes: 1, Kind: "video", DurationUS: 75_010_000, FrameCount: 1800},
			{AssetID: "next", SHA256: nextSHA, SizeBytes: 2, Kind: "video", DurationUS: 5_000_000, FrameCount: 120},
		},
	}

	if err := alignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("alignFinalJobSegmentSourceWindows: %v", err)
	}
	segments := plan.VideoTracks[0].Segments
	if segments[0].FrameCount != 1800 || segments[0].SourceInUS != 0 || segments[0].SourceDurationUS != 75_000_000 {
		t.Fatalf("certified clip window = %+v, want 1,800 frames over 0 + 75000000", segments[0])
	}
	if segments[1].TimelineStartFrame != 1800 {
		t.Fatalf("following placement starts at %d, want 1800: the one-frame clamp must keep the track contiguous", segments[1].TimelineStartFrame)
	}
	if err := finalJobValidateVideoCoverage(plan); err != nil {
		t.Fatalf("one frame of video tail may be held by the muxer: %v", err)
	}
	if err := validateFinalJobPlanBindingRules(plan); err != nil {
		t.Fatalf("certified clip plan violates the binding rules: %v", err)
	}
	// The r9 refusal came from this gate: the prepared 1,800-frame fragment must
	// now be accepted for the exact window the plan certifies.
	source := map[string]any{
		"profile_id":           kernelmedia.AssemblyMediaContractID,
		"extradata_sha256":     kernelmedia.CanonicalVideoExtradataSHA256,
		"copy_eligible":        true,
		"first_frame_keyframe": true,
		"closed_gop":           true,
		"audio_streams":        int64(0),
		"width":                int64(1920),
		"height":               int64(1080),
		"fps_num":              int64(24),
		"fps_den":              int64(1),
		"frame_count":          int64(1800),
	}
	request := segment.VideoSegmentRequest{SourceInUS: segments[0].SourceInUS, FrameCount: segments[0].FrameCount}
	if err := platformfinaljob.FragmentWindowCopyable(source, request, kernelmedia.CanonicalVideoExtradataSHA256); err != nil {
		t.Fatalf("the certified 1,800-frame window must be copyable, got %v", err)
	}
}

// TestAlignFinalJobCompiledPlanRejectsPartialStockWindow pins the r56 closure:
// alignment must not preserve a 5.000s plan window against 4.979s saved stock
// metadata. The Master only packet-copies whole files, so the Producer rejects
// the plan before submit.
func TestAlignFinalJobCompiledPlanRejectsPartialStockWindow(t *testing.T) {
	sha := strings.Repeat("d", 64)
	timelineSHA := strings.Repeat("b", 64)
	plan := finalJobCompiledPlan{
		PlanVersion: 2, TimelineRevision: 1, TimelineSHA256: timelineSHA, DurationUS: 5_000_000,
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{
			{SegmentID: "segment-0002", AssetID: "stock-old", SHA256: sha, TimelineStartFrame: 0, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000},
		}}},
		Assets: []finalJobPlanAsset{{
			AssetID: "stock-old", SHA256: sha, SizeBytes: 2048, Kind: "video", DurationUS: 5_000_000,
		}},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	_, err = alignFinalJobCompiledPlanAssetIDs(string(raw), []any{map[string]any{
		"asset_id": sha, "sha256": sha, "size_bytes": int64(2048),
		"kind": "video", "duration_ms": int64(4979), "role": "stock",
	}})
	if err == nil || !strings.Contains(err.Error(), "exceeds saved file duration") {
		t.Fatalf("alignFinalJobCompiledPlanAssetIDs error = %v, want a stock-window out-of-bounds rejection", err)
	}
}

// TestAlignFinalJobCompiledPlanAcceptsWholeStockFileAtItsSavedDuration pins
// the green side: a 4.979s whole file keeps exactly 4.979s/119 frames; it is
// never padded to the 5.000s delivery boundary.
func TestAlignFinalJobCompiledPlanAcceptsWholeStockFileAtItsSavedDuration(t *testing.T) {
	sha := strings.Repeat("d", 64)
	timelineSHA := strings.Repeat("b", 64)
	plan := finalJobCompiledPlan{
		PlanVersion: 2, TimelineRevision: 1, TimelineSHA256: timelineSHA, DurationUS: 4_979_000,
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{
			{SegmentID: "segment-0002", AssetID: "stock-old", SHA256: sha, TimelineStartFrame: 0, FrameCount: 119, SourceInUS: 0, SourceDurationUS: 4_979_000},
		}}},
		Assets: []finalJobPlanAsset{{
			AssetID: "stock-old", SHA256: sha, SizeBytes: 2048, Kind: "video", DurationUS: 4_979_000,
		}},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	aligned, err := alignFinalJobCompiledPlanAssetIDs(string(raw), []any{map[string]any{
		"asset_id": sha, "sha256": sha, "size_bytes": int64(2048),
		"kind": "video", "duration_ms": int64(4979), "role": "stock",
	}})
	if err != nil {
		t.Fatalf("alignFinalJobCompiledPlanAssetIDs: %v", err)
	}
	var got finalJobCompiledPlan
	if err := json.Unmarshal([]byte(aligned), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Assets) != 1 || got.Assets[0].DurationUS != 4_979_000 {
		t.Fatalf("source extent = %+v, want the exact 4.979s saved duration", got.Assets)
	}
	segment := got.VideoTracks[0].Segments[0]
	if segment.SourceInUS != 0 || segment.SourceDurationUS != 4_979_000 || segment.FrameCount != 119 {
		t.Fatalf("stock window = %d + %d over %d frames, want 0 + 4979000 over 119", segment.SourceInUS, segment.SourceDurationUS, segment.FrameCount)
	}
}

// TestAlignFinalJobSegmentSourceWindowsHoldsOneFrameAtWholeFileTail pins the
// case where source metadata carries 119 frames while the trailing segment
// asks for 120. The whole-file source window is clamped to the declared
// extent, but the output frame count stays 120: the worker holds the last
// displayed frame instead of the plan inventing a sub-window stock segment.
func TestAlignFinalJobSegmentSourceWindowsHoldsOneFrameAtWholeFileTail(t *testing.T) {
	plan := finalJobCompiledPlan{
		Assets: []finalJobPlanAsset{{
			AssetID: "stock-4990", SHA256: strings.Repeat("d", 64), SizeBytes: 2048,
			Kind: "video", DurationUS: 4_990_000,
		}},
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{{
			SegmentID: "segment-0016", AssetID: "stock-4990", SHA256: strings.Repeat("d", 64),
			TimelineStartFrame: 1614, FrameCount: 120, SourceInUS: 0, SourceDurationUS: 5_000_000,
		}}}},
	}
	if err := alignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("alignFinalJobSegmentSourceWindows: %v", err)
	}
	segment := plan.VideoTracks[0].Segments[0]
	if segment.SourceInUS != 0 || segment.SourceDurationUS != 4_990_000 || segment.FrameCount != 120 {
		t.Fatalf("aligned window = %d + %d over %d frames, want the whole file 0 + 4990000 over 120 with the last frame held", segment.SourceInUS, segment.SourceDurationUS, segment.FrameCount)
	}
}

func TestAlignFinalJobCompiledPlanAssetIDsUsesRuntimeIdentity(t *testing.T) {
	sha := strings.Repeat("a", 64)
	timelineSHA := strings.Repeat("b", 64)
	plan := finalJobCompiledPlan{
		PlanVersion: 2, TimelineRevision: 1, TimelineSHA256: timelineSHA,
		FinalAudio: finalJobPlanAudio{AssetID: "audio-old", SHA256: strings.Repeat("c", 64), SizeBytes: 10},
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{{
			SegmentID: "segment-0000", AssetID: "final-fragment-old", SHA256: sha,
			TimelineStartFrame: 12, FrameCount: 48, SourceInUS: 500, SourceDurationUS: 1_999_500,
		}}}},
		Assets: []finalJobPlanAsset{{
			AssetID: "final-fragment-old", SHA256: sha, SizeBytes: 10,
			Kind: "video", DurationUS: 2_000_000, FrameCount: 48,
		}},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	aligned, err := alignFinalJobCompiledPlanAssetIDs(string(raw), []any{map[string]any{
		"asset_id": sha, "sha256": sha, "size_bytes": int64(10),
		"kind": "video", "mime": "video/mp4", "duration_us": int64(2_000_000),
		"width": 1920, "height": 1080, "profile_id": kernelmedia.OverlayVideoOnlyProfileID,
		"frame_count": int64(48), "timeline_revision": int64(1), "timeline_sha256": timelineSHA,
		"timeline_start_frame": int64(12), "first_frame_keyframe": true, "closed_gop": true,
	}})
	if err != nil {
		t.Fatalf("alignFinalJobCompiledPlanAssetIDs: %v", err)
	}
	var got finalJobCompiledPlan
	if err := json.Unmarshal([]byte(aligned), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Assets) != 1 || got.Assets[0].AssetID != sha || got.Assets[0].AssetKey != sha || got.Assets[0].ProfileID != kernelmedia.AssemblyMediaContractID || got.Assets[0].TimelineStartFrame != 12 {
		t.Fatalf("assets = %+v, want canonical SHA asset/key with V1 profile and segment timeline start", got.Assets)
	}
	segment := got.VideoTracks[0].Segments[0]
	if segment.AssetID != sha || segment.SHA256 != sha || segment.SourceInUS != 500 || segment.SourceDurationUS != 1_999_500 || segment.TimelineStartFrame != 12 {
		t.Fatalf("segment = %+v, want SHA id, preserved source offset and exact runtime metadata", segment)
	}
}

// TestAlignFinalJobCompiledPlanAssetIDsClampsRuntimeDurationRounding pins the
// r41c boundary: 98 frames at 24 fps end at 4,083,333us on the frame grid, but
// the encoded artifact reports 4,083,332us. The manifest-aligned plan passes,
// then the runtime ref replaces the duration. The rebinding must clamp the
// source window by the one-microsecond container rounding tick, keeping all 98
// output frames, instead of failing the whole handoff.
func TestAlignFinalJobCompiledPlanAssetIDsClampsRuntimeDurationRounding(t *testing.T) {
	sha := strings.Repeat("e", 64)
	timelineSHA := strings.Repeat("b", 64)
	plan := finalJobCompiledPlan{
		PlanVersion: 2, TimelineRevision: 1, TimelineSHA256: timelineSHA, DurationUS: 4_083_333,
		VideoTracks: []finalJobPlanVideoTrack{{TrackID: "main-video", Segments: []finalJobPlanSegment{{
			SegmentID: "segment-0020", AssetID: "overlay-old", SHA256: sha,
			TimelineStartFrame: 2060, FrameCount: 98, SourceInUS: 0, SourceDurationUS: 4_083_333,
		}}}},
		Assets: []finalJobPlanAsset{{
			AssetID: "overlay-old", SHA256: sha, SizeBytes: 369521, Kind: "video",
			DurationUS: 4_083_333, FrameCount: 98,
		}},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	aligned, err := alignFinalJobCompiledPlanAssetIDs(string(raw), []any{map[string]any{
		"asset_id": sha, "sha256": sha, "size_bytes": int64(369521),
		"kind": "video", "mime": "video/mp4", "duration_us": int64(4_083_332),
		"width": 1920, "height": 1080, "profile_id": kernelmedia.OverlayVideoOnlyProfileID,
		"frame_count": int64(98), "timeline_revision": int64(1), "timeline_sha256": timelineSHA,
		"timeline_start_frame": int64(2060), "role": "overlay",
	}})
	if err != nil {
		t.Fatalf("alignFinalJobCompiledPlanAssetIDs: %v", err)
	}
	var got finalJobCompiledPlan
	if err := json.Unmarshal([]byte(aligned), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Assets) != 1 || got.Assets[0].DurationUS != 4_083_332 {
		t.Fatalf("assets = %+v, want the runtime duration 4083332", got.Assets)
	}
	segment := got.VideoTracks[0].Segments[0]
	if segment.SourceInUS != 0 || segment.SourceDurationUS != 4_083_332 || segment.FrameCount != 98 {
		t.Fatalf("segment = %+v, want 0 + 4083332 over 98 frames", segment)
	}
	if err := validateFinalJobPlanBindingRules(got); err != nil {
		t.Fatalf("runtime-aligned plan must satisfy binding rules: %v", err)
	}
}
