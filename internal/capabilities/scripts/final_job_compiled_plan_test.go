package scriptgeneration

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestFinalJobCompiledPlanRejectsStockWindowPastSavedFile pins the remaining
// Producer check: the stockpipeline binding must fit the saved file. The
// Producer does not enforce whole-file windows; it rejects only a window that
// runs past the bytes the binding names.
func TestFinalJobCompiledPlanRejectsStockWindowPastSavedFile(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"scene_id":         "scene-0000",
		"duration_seconds": 5.0,
		"kind":             "stock",
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(4979), "start_ms": int64(0),
		},
	}})
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	_, _, err := finalJobCompiledPlanPayloadWithStockPool(scenes, nil, nil, audio, audioRef, 5_000_000, "", map[string]int64{"scene-0000": 5000})
	if err == nil || !strings.Contains(err.Error(), "exceeds saved file duration") {
		t.Fatalf("finalJobCompiledPlanPayload error = %v, want a binding window past the saved stock file", err)
	}
}

// TestFinalJobCompiledPlanKeepsAWholeStockFileExact is the green twin: a 5.000s
// scene backed by a 5.000s stock file produces exactly one whole-file window
// with the real duration and frame count.
func TestFinalJobCompiledPlanKeepsAWholeStockFileExact(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 5.0,
		"kind":             "stock",
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(5000), "start_ms": int64(0),
		},
	}})
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, nil, audio, audioRef, 5_000_000)
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	var plan struct {
		Assets []finalJobPlanAsset `json:"assets"`
		Tracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatal(err)
	}
	var got finalJobPlanAsset
	for _, asset := range plan.Assets {
		if asset.AssetID == "base-video" {
			got = asset
		}
	}
	if got.DurationUS != 5_000_000 {
		t.Fatalf("stock source extent = %d, want the exact 5s file duration", got.DurationUS)
	}
	if len(plan.Tracks) != 1 || len(plan.Tracks[0].Segments) != 1 {
		t.Fatalf("segments = %+v, want one stock segment", plan.Tracks)
	}
	if segment := plan.Tracks[0].Segments[0]; segment.SourceInUS != 0 || segment.SourceDurationUS != 5_000_000 || segment.FrameCount != 120 {
		t.Fatalf("stock segment = %d + %d over %d frames, want 0 + 5000000 over 120", segment.SourceInUS, segment.SourceDurationUS, segment.FrameCount)
	}
}

// TestFinalJobCompiledPlanRendersOnlyTheBoundIntroWindow pins the R36
// demolition: a 60s source certified for a 5s intro must produce a 5s source
// window and 120 frames, never the full 1,440 frames of the file. The saved
// file duration stays available as the asset's physical extent.
func TestFinalJobCompiledPlanRendersOnlyTheBoundIntroWindow(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"scene_id":         "scene-0000",
		"duration_seconds": 5.0,
		"kind":             "stock",
		"stock": map[string]any{
			"asset_id": "intro-60s", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(60_000), "start_ms": int64(0),
		},
	}})
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	raw, _, err := finalJobCompiledPlanPayloadWithStockPool(scenes, nil, nil, audio, audioRef, 5_000_000, "", map[string]int64{"scene-0000": 5000})
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	var plan struct {
		Assets []finalJobPlanAsset `json:"assets"`
		Tracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatal(err)
	}
	var extent int64
	for _, asset := range plan.Assets {
		if asset.AssetID == "intro-60s" {
			extent = asset.DurationUS
		}
	}
	if extent != 60_000_000 {
		t.Fatalf("asset extent = %d, want the physical 60s source", extent)
	}
	if len(plan.Tracks) != 1 || len(plan.Tracks[0].Segments) != 1 {
		t.Fatalf("segments = %+v, want one intro segment", plan.Tracks)
	}
	segment := plan.Tracks[0].Segments[0]
	if segment.SourceInUS != 0 || segment.SourceDurationUS != 5_000_000 || segment.FrameCount != 120 {
		t.Fatalf("intro window = %d + %d over %d frames, want the bound 0 + 5000000 over 120", segment.SourceInUS, segment.SourceDurationUS, segment.FrameCount)
	}
}

func TestFinalJobCompiledPlanSplitsOverlayWindowsOnThe24FPSGrid(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const overlaySHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 5.0,
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(5000), "start_ms": int64(0),
		},
	}})
	overlayManifest := map[string]any{
		"asset": map[string]any{
			"asset_id": "overlay-timeline", "sha256": overlaySHA, "size_bytes": int64(500),
			"duration_ms": int64(5000), "frame_count": int64(120),
		},
		"entries": []any{map[string]any{"item_id": "phrase-1", "in_us": int64(1_000_000), "out_us": int64(2_000_000)}},
	}
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	raw, sha, err := finalJobCompiledPlanPayload(scenes, nil, overlayManifest, audio, audioRef, 5_000_000)
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	if len(sha) != 64 {
		t.Fatalf("compiled plan SHA length = %d, want 64", len(sha))
	}
	var plan struct {
		PlanVersion int `json:"plan_version"`
		VideoTracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
		Assets []finalJobPlanAsset `json:"assets"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	if plan.PlanVersion != 2 || len(plan.VideoTracks) != 1 {
		t.Fatalf("compiled plan version/tracks = %d/%d, want 2/1", plan.PlanVersion, len(plan.VideoTracks))
	}
	segments := plan.VideoTracks[0].Segments
	if len(segments) != 3 {
		t.Fatalf("segments = %+v, want base/overlay/base split", segments)
	}
	want := []struct {
		asset  string
		start  int64
		count  int64
		source int64
	}{
		{"base-video", 0, 24, 0},
		{"overlay-timeline", 24, 24, 1_000_000},
		{"base-video", 48, 72, 2_000_000},
	}
	for i, expected := range want {
		got := segments[i]
		if got.AssetID != expected.asset || got.TimelineStartFrame != expected.start || got.FrameCount != expected.count || got.SourceInUS != expected.source {
			t.Errorf("segment %d = %+v, want asset=%s start=%d frames=%d source=%d", i, got, expected.asset, expected.start, expected.count, expected.source)
		}
	}
	for i := 1; i < len(plan.Assets); i++ {
		if plan.Assets[i-1].AssetID > plan.Assets[i].AssetID {
			t.Fatalf("assets are not canonical-sorted: %q before %q", plan.Assets[i-1].AssetID, plan.Assets[i].AssetID)
		}
	}
}

// r36 sent three overlay windows a few milliseconds past the end of their
// artifact and the Master rejected the whole plan after six minutes of work.
// The plan must clamp them instead of asking the worker for frames that do not
// exist.
func TestFinalJobCompiledPlanClampsOverlayWindowsToArtifactDuration(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const overlaySHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 20.0,
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(20000), "start_ms": int64(0),
		},
	}})
	overlayManifest := map[string]any{
		"asset": map[string]any{
			"asset_id": "overlay-15s", "sha256": overlaySHA, "size_bytes": int64(500),
			"duration_ms": int64(15000), "frame_count": int64(360),
		},
		"entries": []any{map[string]any{
			"item_id": "phrase-late",
			"in_us":   int64(14_000_000), "out_us": int64(15_013_000),
			"artifact_in_us": int64(14_000_000), "artifact_out_us": int64(15_013_000),
		}},
	}
	audio := FinalAudioReference{DurationUS: 20_000_000, DurationMS: 20000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(20000)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, overlayManifest, audio, audioRef, 20_000_000)
	if err != nil {
		t.Fatalf("windows must be clamped, not rejected: %v", err)
	}
	var plan struct {
		VideoTracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
		Assets []finalJobPlanAsset `json:"assets"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	durationByAsset := make(map[string]int64, len(plan.Assets))
	for _, asset := range plan.Assets {
		durationByAsset[asset.AssetID] = asset.DurationUS
	}
	var overlay *finalJobPlanSegment
	for i := range plan.VideoTracks[0].Segments {
		segment := &plan.VideoTracks[0].Segments[i]
		if limit, ok := durationByAsset[segment.AssetID]; ok && segment.SourceInUS+segment.SourceDurationUS > limit {
			t.Fatalf("segment %q = %d + %d exceeds asset duration %d", segment.SegmentID, segment.SourceInUS, segment.SourceDurationUS, limit)
		}
		if segment.AssetID == "overlay-15s" {
			overlay = segment
		}
	}
	if overlay == nil {
		t.Fatal("compiled plan has no overlay segment")
	}
	if overlay.SourceInUS != 14_000_000 || overlay.SourceDurationUS != 1_000_000 {
		t.Fatalf("overlay source window = %d + %d, want 14000000 + 1000000", overlay.SourceInUS, overlay.SourceDurationUS)
	}
	if overlay.TimelineStartFrame != 336 || overlay.FrameCount != 24 {
		t.Fatalf("overlay timeline = frame %d + %d, want 336 + 24", overlay.TimelineStartFrame, overlay.FrameCount)
	}
}

func TestFinalJobComposePlanSegmentsOmitsFullyCoveredBaseVideo(t *testing.T) {
	base := []finalJobBaseSegment{{
		StartUS: 0, EndUS: 5_000_000, SourceInUS: 0, SourceDurationUS: 5_000_000,
		AssetID: "stock-base", SHA256: strings.Repeat("a", 64),
	}}
	overlays := []finalJobOverlayWindow{{
		StartUS: 0, EndUS: 5_000_000, ArtifactInUS: 0, ArtifactDurationUS: 5_000_000,
		AssetID: "replacement", SHA256: strings.Repeat("b", 64),
	}}
	segments, err := finalJobComposePlanSegments(base, overlays, 5_000_000, 24, 1)
	if err != nil {
		t.Fatalf("finalJobComposePlanSegments: %v", err)
	}
	if len(segments) != 1 || segments[0].AssetID != "replacement" || segments[0].FrameCount != 120 {
		t.Fatalf("segments = %+v, want only the 120-frame replacement; covered stock video must be omitted", segments)
	}
}

func TestFinalJobCompiledPlanDropsFullyReplacedBaseFromAssetManifest(t *testing.T) {
	const baseSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const replacementSHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 5.0,
		"kind":             "stock",
		"stock": map[string]any{
			"asset_id": "stock-base", "sha256": baseSHA, "size_bytes": int64(1000),
			"duration_ms": int64(5000), "start_ms": int64(0),
		},
	}})
	manifest := map[string]any{
		"asset": map[string]any{
			"asset_id": "replacement", "sha256": replacementSHA, "size_bytes": int64(900),
			"duration_ms": int64(5000), "frame_count": int64(120),
		},
		"entries": []any{map[string]any{"item_id": "full-replace", "in_us": int64(0), "out_us": int64(5_000_000)}},
	}
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, manifest, audio, audioRef, 5_000_000)
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	var plan finalJobCompiledPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 1 || plan.VideoTracks[0].Segments[0].AssetID != "replacement" {
		t.Fatalf("video segments = %+v, want the replacement only", plan.VideoTracks)
	}
	assetIDs := make(map[string]struct{}, len(plan.Assets))
	for _, asset := range plan.Assets {
		assetIDs[asset.AssetID] = struct{}{}
	}
	if _, exists := assetIDs["stock-base"]; exists {
		t.Fatalf("unused stock source remains in materialization manifest: %+v", plan.Assets)
	}
	if _, exists := assetIDs["replacement"]; !exists {
		t.Fatalf("replacement asset missing from manifest: %+v", plan.Assets)
	}
	if _, exists := assetIDs["final-audio"]; !exists {
		t.Fatalf("final audio missing from manifest: %+v", plan.Assets)
	}
}

func TestRetainFinalJobRuntimeAssetsDropsBindingsUnusedByCompiledPlan(t *testing.T) {
	const usedSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const unusedSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	plan := finalJobCompiledPlan{
		FinalAudio: finalJobPlanAudio{AssetID: "audio", SHA256: strings.Repeat("c", 64)},
		Assets:     []finalJobPlanAsset{{AssetID: "replacement", AssetKey: "replacement-key", SHA256: usedSHA}},
	}
	rawPlan, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	bindings := []any{
		map[string]any{"asset_id": "replacement", "sha256": usedSHA},
		map[string]any{"asset_id": "audio", "sha256": strings.Repeat("c", 64)},
		map[string]any{"asset_id": "covered-stock", "sha256": unusedSHA, "drive_file_id": "drive-covered"},
	}
	got, err := retainFinalJobRuntimeAssets(string(rawPlan), bindings)
	if err != nil {
		t.Fatalf("retainFinalJobRuntimeAssets: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("retained runtime assets = %#v, want replacement and audio only", got)
	}
}

// Exact replay of the three ranges the Master rejected in r36: every window
// ends 4-20 ms past the artifact and must be trimmed to the certified length
// instead of failing the whole plan after the local handoff has been paid for.
func TestFinalJobCompiledPlanClampsTheThreeR36Windows(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 1200.0,
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(1_200_000), "start_ms": int64(0),
		},
	}})
	cases := []struct {
		id       string
		sha      string
		assetUS  int64
		inUS     int64
		windowUS int64
		startUS  int64
	}{
		{"overlay-15s", strings.Repeat("1", 64), 15_000_000, 14_000_000, 1_013_000, 100_000_000},
		{"overlay-26625ms", strings.Repeat("2", 64), 26_625_000, 20_000_000, 6_645_000, 400_000_000},
		{"overlay-25209ms", strings.Repeat("3", 64), 25_209_000, 24_000_000, 1_213_000, 800_000_000},
	}
	manifests := make([]any, 0, len(cases))
	for _, c := range cases {
		manifests = append(manifests, map[string]any{
			"asset": map[string]any{
				"asset_id": c.id, "sha256": c.sha, "size_bytes": int64(500),
				"duration_ms": c.assetUS / 1000,
			},
			"entries": []any{map[string]any{
				"item_id": c.id + "-entry",
				"in_us":   c.startUS, "out_us": c.startUS + c.windowUS,
				"artifact_in_us": c.inUS, "artifact_out_us": c.inUS + c.windowUS,
			}},
		})
	}
	overlayManifest := map[string]any{"schema_version": "pipelinegen.overlay-manifest-set.v1", "manifests": manifests}
	audio := FinalAudioReference{DurationUS: 1_200_000_000, DurationMS: 1_200_000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(1_200_000)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, overlayManifest, audio, audioRef, 1_200_000_000)
	if err != nil {
		t.Fatalf("r36 windows must be clamped, not rejected: %v", err)
	}
	var plan struct {
		VideoTracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
		Assets []finalJobPlanAsset `json:"assets"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	durationByAsset := make(map[string]int64, len(plan.Assets))
	for _, asset := range plan.Assets {
		durationByAsset[asset.AssetID] = asset.DurationUS
	}
	clamped := make(map[string]int64, len(cases))
	for _, segment := range plan.VideoTracks[0].Segments {
		if limit := durationByAsset[segment.AssetID]; limit > 0 && segment.SourceInUS+segment.SourceDurationUS > limit {
			t.Fatalf("segment %q = %d + %d exceeds asset duration %d", segment.SegmentID, segment.SourceInUS, segment.SourceDurationUS, limit)
		}
		clamped[segment.AssetID] = segment.SourceDurationUS
	}
	for _, c := range cases {
		want := finalJobFrameStartUS(finalJobFrameAtUS(c.assetUS, 24, 1), 24, 1) - finalJobFrameStartUS(finalJobFrameAtUS(c.inUS, 24, 1), 24, 1)
		if got := clamped[c.id]; got != want {
			t.Fatalf("%s source duration = %d, want %d (trimmed to the artifact)", c.id, got, want)
		}
	}
}

// Older renderer manifests carry neither duration_ms nor frame_count. The
// artifact's own entries are then the only admissible evidence: the declared
// length is the furthest point an entry claims, never the whole timeline.
func TestFinalJobCompiledPlanDerivesOverlayDurationFromEntryTiming(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const overlaySHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 5.0,
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(5000), "start_ms": int64(0),
		},
	}})
	overlayManifest := map[string]any{
		"asset":   map[string]any{"asset_id": "overlay-legacy", "sha256": overlaySHA, "size_bytes": int64(500)},
		"entries": []any{map[string]any{"item_id": "phrase", "in_us": int64(1_000_000), "out_us": int64(2_000_000)}},
	}
	audio := FinalAudioReference{DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true, PlanSHA256: strings.Repeat("d", 64)}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(5000)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, overlayManifest, audio, audioRef, 5_000_000)
	if err != nil {
		t.Fatalf("entry timing must make a legacy manifest projectable: %v", err)
	}
	var plan struct {
		VideoTracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	for _, segment := range plan.VideoTracks[0].Segments {
		if segment.AssetID == "overlay-legacy" {
			if segment.SourceInUS != 1_000_000 || segment.SourceDurationUS != 1_000_000 {
				t.Fatalf("legacy overlay window = %d + %d, want 1000000 + 1000000", segment.SourceInUS, segment.SourceDurationUS)
			}
			return
		}
	}
	t.Fatal("compiled plan has no legacy overlay segment")
}

// TestFinalJobCompiledPlanRepeatsWholeFileStockForTheAacTail pins the P06
// contract where AAC packet padding (12 ms here, within the 65 ms tolerance)
// does not set the plan duration: the plan stays on the certified 4.979 s video
// window while the video still covers its ceil(4.979 s * 24 fps) = 120 frames
// by repeating one frame-exact pass of the whole-file stock window. The
// Producer still never downloads, cuts or re-encodes the bytes, and no segment
// may ask for source outside the saved file.
func TestFinalJobCompiledPlanRepeatsWholeFileStockForTheAacTail(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 4.979,
		"kind":             "stock",
		"stock": map[string]any{
			"asset_id": "stock-4979", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(4979), "start_ms": int64(0),
		},
	}})
	audio := FinalAudioReference{
		DurationUS: 4_991_000, DurationMS: 4991, CopyEligible: true, FinalMix: true,
		PlanSHA256: strings.Repeat("d", 64),
	}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(4991)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, nil, audio, audioRef, 4_979_000)
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	var plan finalJobCompiledPlan
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.DurationUS != 4_979_000 {
		t.Fatalf("plan duration = %d, want the canonical video timeline 4979000", plan.DurationUS)
	}
	if audio.DurationUS-plan.DurationUS > 65_000 {
		t.Fatalf("audio padding = %d us, want <= 65000 us", audio.DurationUS-plan.DurationUS)
	}
	if len(plan.VideoTracks) != 1 || len(plan.VideoTracks[0].Segments) != 2 {
		t.Fatalf("video segments = %+v, want the whole-file pass and the one-frame repeat for the 120-frame video timeline", plan.VideoTracks)
	}
	base := plan.VideoTracks[0].Segments[0]
	if base.FrameCount != 119 || base.TimelineStartFrame != 0 {
		t.Fatalf("stock segment = %+v, want the 119 frames the file carries", base)
	}
	if base.SourceInUS != 0 || base.SourceDurationUS != 4_958_333 {
		t.Fatalf("stock source window = %d + %d, want the frame-exact 0 + 4958333", base.SourceInUS, base.SourceDurationUS)
	}
	tail := plan.VideoTracks[0].Segments[1]
	if tail.FrameCount != 1 || tail.TimelineStartFrame != 119 {
		t.Fatalf("held frame = %+v, want one frame at timeline 119", tail)
	}
	if tail.AssetID != base.AssetID || tail.SourceInUS != 0 || tail.SourceDurationUS != 41_666 {
		t.Fatalf("held frame = %+v, want a frame-exact repetition of the bound window", tail)
	}
	if covered := base.FrameCount + tail.FrameCount; covered != 120 {
		t.Fatalf("video covers %d frames, want the 120-frame canonical video timeline", covered)
	}
	for _, segment := range plan.VideoTracks[0].Segments {
		for _, asset := range plan.Assets {
			if asset.AssetID == "stock-4979" && segment.SourceInUS+segment.SourceDurationUS > asset.DurationUS {
				t.Fatalf("stock window %d + %d exceeds stock duration %d", segment.SourceInUS, segment.SourceDurationUS, asset.DurationUS)
			}
		}
	}
}

func TestFinalJobCompiledPlanAlignsDurationToCertifiedAudio(t *testing.T) {
	const videoSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const audioSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	scenes := typedRemoteScenes([]map[string]any{{
		"duration_seconds": 19.704,
		"stock": map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(19800), "start_ms": int64(0),
		},
	}})
	audio := FinalAudioReference{
		DurationUS: 19_709_000, DurationMS: 19_709, CopyEligible: true, FinalMix: true,
		PlanSHA256: strings.Repeat("d", 64),
	}
	audioRef := map[string]any{"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200), "duration_ms": int64(19709)}
	raw, _, err := finalJobCompiledPlanPayload(scenes, nil, nil, audio, audioRef, 19_704_000)
	if err != nil {
		t.Fatalf("finalJobCompiledPlanPayload: %v", err)
	}
	var plan struct {
		DurationUS int64 `json:"duration_us"`
		FinalAudio struct {
			DurationUS int64 `json:"duration_us"`
		} `json:"final_audio"`
		Tracks []struct {
			Segments []finalJobPlanSegment `json:"segments"`
		} `json:"video_tracks"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		t.Fatalf("decode compiled plan: %v", err)
	}
	if plan.DurationUS != 19_704_000 {
		t.Fatalf("plan duration = %d, want the canonical video timeline 19704000", plan.DurationUS)
	}
	if plan.FinalAudio.DurationUS != audio.DurationUS {
		t.Fatalf("final audio duration = %d, want the certified container duration %d", plan.FinalAudio.DurationUS, audio.DurationUS)
	}
	if audio.DurationUS-plan.DurationUS > 65_000 {
		t.Fatalf("audio padding = %d us, want <= 65000 us", audio.DurationUS-plan.DurationUS)
	}
	if len(plan.Tracks) != 1 || len(plan.Tracks[0].Segments) == 0 {
		t.Fatalf("video tracks = %+v, want a main track with source frames", plan.Tracks)
	}
	var timelineEnd int64
	for _, segment := range plan.Tracks[0].Segments {
		if end := segment.TimelineStartFrame + segment.FrameCount; end > timelineEnd {
			timelineEnd = end
		}
	}
	if timelineEnd != 473 {
		t.Fatalf("video timeline ends at frame %d, want 473 frames for the canonical video duration", timelineEnd)
	}
}
