package finaljob

// Regression tests for the two 2026-12-08 failures:
//   r4aa — a one-frame tail past a whole-frame cut was emitted as a second,
//          off-GOP sub-window segment (LOCAL_ENCODE_FORBIDDEN/off_gop_grid).
//   r4ab — the same SHA used with two windows collapsed to one ref whose
//          duration was the last cut, breaking source-window validation.

import (
	"strings"
	"testing"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

const clipTailSHA = "1111111111111111111111111111111111111111111111111111111111111111"

// r4aa: clip 06 reported 8,458ms (203 frames) but the cut selected 5,000ms
// (120 frames) and the certified audio needs 121 frames.
func TestFinalJobTailOneFrameExtendsWhenSourceHasFrames(t *testing.T) {
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: FinalJobFrameStartUS(121, 24, 1), SourceInUS: 0, SourceDurationUS: 5_000_000,
		AssetID: "clip-06", SHA256: clipTailSHA,
	}}
	physical := map[string]finalJobPhysicalExtent{
		"clip-06": {DurationUS: 8_458_000, FrameCount: 203},
	}
	segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(base, 0, FinalJobFrameStartUS(121, 24, 1), nil, 0, 24, 1, physical)
	if err != nil {
		t.Fatalf("one-frame tail overrun: %v", err)
	}
	if nextFrame != 121 || len(segments) != 1 {
		t.Fatalf("coverage = %d frames across %d segments, want 121 across 1 (no off-GOP sub-window)", nextFrame, len(segments))
	}
	segment := segments[0]
	if segment.SourceInUS != 0 {
		t.Fatalf("source_in_us = %d, want the aligned cut start 0", segment.SourceInUS)
	}
	if want := kerneljob.FrameDurationUSAtFPS(121, 24, 1); segment.SourceDurationUS != want || segment.FrameCount != 121 {
		t.Fatalf("extended window = %d frames / %dus, want 121 / %dus", segment.FrameCount, segment.SourceDurationUS, want)
	}
	if segment.SourceInUS+segment.SourceDurationUS > 8_458_000 {
		t.Fatalf("extended window exceeds the physical file: %d", segment.SourceInUS+segment.SourceDurationUS)
	}
}

// The file ends exactly at the cut: nothing to extend, and the whole-file
// segment keeps its frame count so the documented hold applies.
func TestFinalJobTailOneFrameHoldsWhenSourceExhausted(t *testing.T) {
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: FinalJobFrameStartUS(121, 24, 1), SourceInUS: 0, SourceDurationUS: 5_000_000,
		AssetID: "clip-120", SHA256: clipTailSHA,
	}}
	physical := map[string]finalJobPhysicalExtent{
		"clip-120": {DurationUS: 5_000_000, FrameCount: 120},
	}
	segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(base, 0, FinalJobFrameStartUS(121, 24, 1), nil, 0, 24, 1, physical)
	if err != nil {
		t.Fatalf("exhausted source: %v", err)
	}
	if nextFrame != 121 {
		t.Fatalf("coverage = %d frames, want 121", nextFrame)
	}
	if len(segments) != 1 {
		t.Fatalf("segments = %+v, want a single hold segment", segments)
	}
	if segments[0].FrameCount != 121 || segments[0].SourceDurationUS != 5_000_000 {
		t.Fatalf("hold segment = %d frames / %dus, want 121 frames over the whole 5000000us source", segments[0].FrameCount, segments[0].SourceDurationUS)
	}
}

// A gap larger than one frame is not the muxer's hold: the composer must not
// collapse it into the single-placement extension reserved for a one-frame
// audio tail. The existing split remains (the coverage pass is what refuses a
// genuine multi-frame mismatch), but the window must not grow by two frames.
func TestFinalJobTailMoreThanOneFrameIsNotTreatedAsHold(t *testing.T) {
	base := []FinalJobBaseSegment{{
		StartUS: 0, EndUS: FinalJobFrameStartUS(122, 24, 1), SourceInUS: 0, SourceDurationUS: 5_000_000,
		AssetID: "clip-06", SHA256: clipTailSHA,
	}}
	physical := map[string]finalJobPhysicalExtent{
		"clip-06": {DurationUS: 8_458_000, FrameCount: 203},
	}
	segments, nextFrame, err := finalJobAppendBaseSegmentsWithPhysical(base, 0, FinalJobFrameStartUS(122, 24, 1), nil, 0, 24, 1, physical)
	if err != nil {
		t.Fatalf("compose two-frame overrun: %v", err)
	}
	if nextFrame != 122 {
		t.Fatalf("coverage = %d, want 122", nextFrame)
	}
	if len(segments) == 1 && segments[0].FrameCount == 122 && segments[0].SourceDurationUS == 5_000_000 {
		t.Fatal("a two-frame gap was collapsed into the one-frame hold contract")
	}
}

// r4ab: the same SHA with a 4,800ms and a 4,000ms window must keep the
// physical duration and two distinct placement windows.
func TestSameSHAWithTwoWindowsKeepsPhysicalDuration(t *testing.T) {
	asset := FinalJobPlanAsset{
		AssetID: "post-04", SHA256: strings.Repeat("a", 64), SizeBytes: 10, Kind: "video",
		DurationUS: 8_458_000, FrameCount: 203,
	}
	plan := FinalJobCompiledPlan{
		Assets: []FinalJobPlanAsset{asset},
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "s0", AssetID: "post-04", SHA256: asset.SHA256, TimelineStartFrame: 0, FrameCount: 96, SourceInUS: 0, SourceDurationUS: 4_000_000},
			{SegmentID: "s1", AssetID: "post-04", SHA256: asset.SHA256, TimelineStartFrame: 96, FrameCount: 115, SourceInUS: 0, SourceDurationUS: 4_791_666},
		}}},
	}
	if err := AlignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("two windows of one asset must align: %v", err)
	}
	for _, segment := range plan.VideoTracks[0].Segments {
		if segment.SourceInUS+segment.SourceDurationUS > asset.DurationUS {
			t.Fatalf("segment %s window exceeds the physical duration: %+v", segment.SegmentID, segment)
		}
	}
	if plan.Assets[0].DurationUS != 8_458_000 {
		t.Fatalf("physical duration changed to %d", plan.Assets[0].DurationUS)
	}
}

func TestAlignRejectsConflictingPhysicalMetadata(t *testing.T) {
	plan := FinalJobCompiledPlan{
		Assets: []FinalJobPlanAsset{{
			AssetID: "a", SHA256: strings.Repeat("b", 64), SizeBytes: 10, Kind: "video",
			DurationUS: 4_000_000,
		}},
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "s0", AssetID: "a", SHA256: strings.Repeat("b", 64), FrameCount: 96, SourceDurationUS: 4_000_000},
		}}},
	}
	refs := []any{
		map[string]any{"asset_id": "a", "sha256": strings.Repeat("b", 64), "size_bytes": 10, "duration_us": 4_800_000, "kind": "video", "role": "clip"},
		map[string]any{"asset_id": "a", "sha256": strings.Repeat("b", 64), "size_bytes": 10, "duration_us": 4_000_000, "kind": "video", "role": "clip"},
	}
	_, err := AlignFinalJobCompiledPlanAssetIDs(mustJSON(t, plan), refs)
	if err == nil || !strings.Contains(err.Error(), "conflicting physical metadata") {
		t.Fatalf("error = %v, want a conflicting-metadata refusal", err)
	}
}

// A placement adds fields to its own copy: the shared map keeps the physical
// duration that every other scene and the runtime ref depend on.
// V28-02: the physical extent projection must not overwrite a certified plan
// asset with a discordant scene certificate.
func TestPhysicalExtentProjectionRejectsConflictingCertificate(t *testing.T) {
	assets := &finalJobPlanAssets{items: []FinalJobPlanAsset{{
		AssetID: "asset-1", SHA256: strings.Repeat("a", 64), SizeBytes: 1024, Kind: "video",
		DurationUS: 14_000_000, FrameCount: 336,
	}}}
	scenes := []FinalJobRemoteScene{{SceneID: "scene-7", Stock: map[string]any{
		"asset_id": "asset-1", "duration_us": int64(7_000_000), "frame_count": int64(168),
	}}}
	_, err := finalJobPhysicalAssetsFromRegistry(scenes, assets)
	if err == nil {
		t.Fatal("conflicting scene certificate was projected over the registry")
	}
	if !strings.Contains(err.Error(), "scene:scene-7") || !strings.Contains(err.Error(), "plan_asset_registry") {
		t.Fatalf("error %q must name both provenances", err)
	}
}

func TestCloneFinalJobAssetMapIsolatesPlacement(t *testing.T) {
	shared := map[string]any{"asset_id": "post-01", "duration_ms": int64(8_458), "duration_us": int64(8_458_000)}
	placement := cloneFinalJobAssetMap(shared)
	placement["source_in_ms"] = int64(0)
	placement["source_out_ms"] = int64(4_800)
	placement["duration_ms"] = int64(4_800)
	if got := finalJobInt64(shared["duration_ms"]); got != 8_458 {
		t.Fatalf("shared asset duration_ms mutated to %d", got)
	}
	if _, exists := shared["source_out_ms"]; exists {
		t.Fatal("placement window leaked into the shared asset")
	}
}

func mustJSON(t *testing.T, plan FinalJobCompiledPlan) string {
	t.Helper()
	raw, _, err := marshalFinalJobCompiledPlan(&plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	return raw
}
