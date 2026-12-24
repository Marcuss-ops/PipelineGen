package script

import (
	"context"
	"fmt"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestBuildFinalJobPrewarmItemsIgnoresNothingWhenNoSourcesExist(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	items := adapter.buildFinalJobPrewarmItems(context.Background(), scriptgen.GenerateRequest{FinalJob: true})
	if len(items) != 0 {
		t.Fatalf("prewarm items = %+v, want none", items)
	}
}

func TestEstimatedStockPoolClipsNeededBoundsToTargetDuration(t *testing.T) {
	req := scriptgen.GenerateRequest{ScriptParams: scriptpkg.ScriptSpec{MaxDurationMS: 180_000}}
	got := estimatedStockPoolClipsNeeded(req)
	// 180s / 4.8s = 38 chunks, +25% = 47. The old code warmed the full 200.
	if got < 38 || got > 50 {
		t.Fatalf("estimated clips = %d, want 38..50 for a 3-minute video", got)
	}
}

func TestSelectPrewarmPoolFilesUsesSceneOffsetsAndDedupes(t *testing.T) {
	files := make([]scriptgen.FinalJobStockFile, 200)
	for i := range files {
		files[i] = scriptgen.FinalJobStockFile{ID: fmt.Sprintf("file-%03d", i)}
	}
	selected := selectPrewarmPoolFiles(files, 20, 8)
	if len(selected) != 20 {
		t.Fatalf("selected = %d files, want 20", len(selected))
	}
	seen := make(map[string]bool, len(selected))
	for _, file := range selected {
		if seen[file.ID] {
			t.Fatalf("duplicate file %q in %+v", file.ID, selected)
		}
		seen[file.ID] = true
	}
	// Scene 0 starts at 0 and scene 1 at (1*7)%200. The old truncation would
	// never offer file-007 for a 3-minute video.
	for _, want := range []string{"file-000", "file-007"} {
		if !seen[want] {
			t.Fatalf("selected set does not contain %q: %+v", want, selected)
		}
	}
}

func TestPrewarmExcludesLocalImagesAndBGM(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	req := scriptgen.GenerateRequest{
		FinalJob: true,
		OverlayImages: []scriptpkg.OverlayImageAsset{{
			AssetID: "local-image", LocalPath: "/tmp/local.png", SHA256: fmt.Sprintf("%064d", 1),
		}},
	}
	items := adapter.buildFinalJobPrewarmItems(context.Background(), req)
	if len(items) != 0 {
		t.Fatalf("prewarm items = %+v, want none for locally rendered images", items)
	}
}

func TestAttachPrewarmMetricsCountsUsedAndMismatch(t *testing.T) {
	const shaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const shaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const shaC = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	batcher := newFinalJobPrewarmBatcher(nil, "run-1", "w1", 0, nil)
	batcher.mu.Lock()
	batcher.recordOfferedLocked(remotejob.AssetPrewarmItem{SHA256: shaA, DriveFileID: "drive-a", SizeBytes: 100})
	batcher.recordOfferedLocked(remotejob.AssetPrewarmItem{SHA256: shaB, DriveFileID: "drive-b", SizeBytes: 200})
	batcher.mu.Unlock()
	adapter := &RemoteFinalJobAdapter{prewarmRuns: map[string]*finalJobPrewarmBatcher{"run-1": batcher}}
	timing := &scriptgen.RemoteFinalJobTiming{}
	adapter.attachPrewarmMetrics("run-1", []kerneljob.RuntimeAssetV1{
		{SHA256: shaA, DriveFileID: "drive-a"},
		{SHA256: shaC, DriveFileID: "drive-b"},
	}, timing)
	if timing.PrewarmOfferedAssets != 2 || timing.PrewarmOfferedBytes != 300 {
		t.Fatalf("offered = %d/%d, want 2/300", timing.PrewarmOfferedAssets, timing.PrewarmOfferedBytes)
	}
	if timing.PrewarmUsedAssets != 1 || timing.PrewarmWastedAssets != 1 || timing.PrewarmWastedBytes != 200 {
		t.Fatalf("used/wasted = %d/%d/%d, want 1/1/200", timing.PrewarmUsedAssets, timing.PrewarmWastedAssets, timing.PrewarmWastedBytes)
	}
	if timing.PrewarmSHAMismatchCount != 1 {
		t.Fatalf("sha mismatches = %d, want 1 for drive-b", timing.PrewarmSHAMismatchCount)
	}
}

func TestPrewarmOverlayArtifactRequiresWorkerPin(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_WORKER_ID", "")
	adapter := &RemoteFinalJobAdapter{}
	// No client is configured; the gate must return before touching the
	// network. The test proves there is no panic and no batcher creation.
	adapter.PrewarmOverlayArtifact(context.Background(), "run-1", scriptgen.RenderArtifact{
		SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SizeBytes: 10, URL: "https://example.test/overlay.mp4",
	})
	if adapter.prewarmRuns != nil {
		t.Fatal("prewarm batcher was created without a client")
	}
}

// TestCollectMediaPlanClipIDsDedupesAndPreservesOrder pins TP-13: explicit
// media-plan clips are offered to the prewarm by identity, while a plan with
// no explicit clips yields none (the stock-pool path stays bounded).
func TestCollectMediaPlanClipIDsDedupesAndPreservesOrder(t *testing.T) {
	req := scriptgen.GenerateRequest{
		FinalJob: true,
	}
	req.MediaPlan.Intro = &mediadomain.VisualSlotPlan{
		Clips: []mediadomain.VisualClip{
			{AssetID: "clip-b"}, {AssetID: "clip-a"}, {AssetID: "clip-b"},
		},
		CandidateAssetIDs: []string{"clip-a", "clip-c"},
	}
	req.MediaPlan.PostSegments = []mediadomain.PostSegmentVisualPlan{{
		SegmentID: "epilogue",
		VisualSlotPlan: mediadomain.VisualSlotPlan{
			Clips: []mediadomain.VisualClip{{AssetID: "clip-d"}},
		},
	}}
	req.MediaPlan.Assignments = []mediadomain.SegmentMediaAssignment{{
		Asset: mediadomain.MediaRef{ClipID: "clip-e", AssetID: "clip-c"},
	}}
	req.MediaPlan.Sources = []mediadomain.SegmentMediaSource{{AssetID: "clip-f"}}

	got := collectMediaPlanClipIDs(req)
	want := []string{"clip-b", "clip-a", "clip-c", "clip-d", "clip-e", "clip-f"}
	if len(got) != len(want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ids[%d] = %q, want %q (all=%v)", i, got[i], want[i], got)
		}
	}
	if empty := collectMediaPlanClipIDs(scriptgen.GenerateRequest{FinalJob: true}); len(empty) != 0 {
		t.Fatalf("empty media plan yielded %v", empty)
	}
}

// TestFinalJobPrewarmPoolNeededSkipsClipOnly pins the v21 waste: a clip_only
// plan binds explicit clips and never expands the stock pool, yet the prewarm
// offered 21 speculative pool assets (all wasted, 262 MB). The pool expansion
// must be skipped for clip_only and kept for stock_only/mixed.
func TestFinalJobPrewarmPoolNeededSkipsClipOnly(t *testing.T) {
	if finalJobPrewarmPoolNeeded(scriptgen.GenerateRequest{MediaMode: scriptpkg.MediaModeClipOnly}) {
		t.Fatal("clip_only must not expand the speculative stock pool")
	}
	for _, mode := range []scriptpkg.MediaMode{scriptpkg.MediaModeStockOnly, scriptpkg.MediaModeMixed, ""} {
		if !finalJobPrewarmPoolNeeded(scriptgen.GenerateRequest{MediaMode: mode}) {
			t.Fatalf("mode %q must keep the stock-pool prewarm", mode)
		}
	}
}

func TestBuildFinalJobPrewarmItemsPrefersDriveIDOverSourceURI(t *testing.T) {
	const clip = "clip-drive-id"
	sha := fmt.Sprintf("%064d", 7)
	adapter := &RemoteFinalJobAdapter{
		media: &pgmedia.MediaSearcher{},
		resolved: map[string]map[string]any{
			"objectstore:" + clip: {
				"asset_id":      clip,
				"sha256":        sha,
				"size_bytes":    int64(4096),
				"role":          "primary",
				"kind":          "video",
				"source_uri":    "https://media.example/clip.mp4",
				"drive_file_id": "drive-clip-1",
			},
		},
	}
	req := scriptgen.GenerateRequest{FinalJob: true}
	req.MediaPlan.Assignments = []mediadomain.SegmentMediaAssignment{{
		Asset: mediadomain.MediaRef{ClipID: clip, AssetID: clip},
	}}
	items := adapter.buildFinalJobPrewarmItems(context.Background(), req)
	if len(items) != 1 {
		t.Fatalf("items = %+v, want 1", items)
	}
	if items[0].DriveFileID != "drive-clip-1" || items[0].SourceURI != "" {
		t.Fatalf("locator = drive:%q source:%q, want drive-clip-1 and empty source_uri", items[0].DriveFileID, items[0].SourceURI)
	}
}
