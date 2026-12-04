package finaljob

import (
	"context"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	finaljobdto "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// fixedClipDurationResolver reports a catalog duration that is rounded UP
// compared with the physical bytes (106000ms for a 105549ms clip), which is
// exactly the metadata shape that rejected the v2f render (ticket 33).
type fixedClipDurationResolver struct{ catalogDurationMS int64 }

func (r fixedClipDurationResolver) ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error) {
	return finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": "clip-13", "drive_file_id": "clip-13", "url": "velox-drive://clip-13",
		"sha256": strings.Repeat("a", 64), "size_bytes": int64(10), "duration_ms": r.catalogDurationMS,
	})
}

func (fixedClipDurationResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 12_345, nil
}

func fixedClipDurationResult(renderedDurationMS int64) *contract.GenerateResult {
	return &contract.GenerateResult{
		Scenes: []contract.Scene{{ID: "clip-originale-13"}},
		LocalizedRenders: []contract.LocalizedRenderResult{{
			SceneID: "clip-originale-13", Language: "it", ClipID: "clip-13", Status: "UPLOADED",
			AssetID: "render-clip-13", DriveFileID: "render-drive-13",
			SHA256: strings.Repeat("e", 64), DurationMS: renderedDurationMS,
		}},
	}
}

// TestResolveFinalJobFixedMediaAssetComparesTheRequestedWindow pins the ticket
// 33 catch-22: the render is asserted against the playback window the scene
// asked for, never against the catalog's rounded whole-asset duration.
func TestResolveFinalJobFixedMediaAssetComparesTheRequestedWindow(t *testing.T) {
	resolver := fixedClipDurationResolver{catalogDurationMS: 106_000}
	asset, err := resolveFinalJobFixedMediaAsset(context.Background(), resolver, fixedClipDurationResult(105_541), "clip-originale-13", "clip-13", "it", 105_549)
	if err != nil {
		t.Fatalf("a render that matches the requested window must be accepted: %v", err)
	}
	if got := finalJobInt64(asset["duration_ms"]); got != 105_541 {
		t.Fatalf("duration_ms = %d, want the certified render duration 105541", got)
	}
}

// TestResolveFinalJobFixedMediaAssetRejectsATrimmedRender keeps the protective
// half of the assertion: a render that really shortened the requested window is
// still refused.
func TestResolveFinalJobFixedMediaAssetRejectsATrimmedRender(t *testing.T) {
	resolver := fixedClipDurationResolver{catalogDurationMS: 106_000}
	_, err := resolveFinalJobFixedMediaAsset(context.Background(), resolver, fixedClipDurationResult(90_000), "clip-originale-13", "clip-13", "it", 105_549)
	if err == nil || !strings.Contains(err.Error(), "changed the requested 105549ms window") {
		t.Fatalf("error = %v, want a refusal naming the requested window", err)
	}
}

// TestAppendFixedSegmentUsesTheAuthoredPlaybackWindowForASilentOutro pins the
// ticket 41 follow-up: a silent fixed segment can carry the physical asset
// duration (53s) because it has no audio intent to clamp it, but the authored
// 12s window is what the certified localized render was bounded to. The final
// job must request the authored window instead of rejecting the render.
func TestAppendFixedSegmentUsesTheAuthoredPlaybackWindowForASilentOutro(t *testing.T) {
	const clipID = "outro-clip"
	scene := contract.Scene{
		ID:            "scene-outro",
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		DurationMS:    53_000,
		DurationUS:    53_000_000,
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
			AudioMode: scriptpkg.FixedPlaybackSilence, SourceInMS: 0, SourceOutMS: 12_000,
		},
		Clip: &contract.ClipReference{ID: clipID, SourceInMS: 0, SourceOutMS: 53_000},
	}
	result := &contract.GenerateResult{
		Scenes: []contract.Scene{scene},
		LocalizedRenders: []contract.LocalizedRenderResult{{
			SceneID: "scene-outro", Language: "it", ClipID: clipID, Status: "UPLOADED",
			AssetID: "render-outro", DriveFileID: "render-drive-outro",
			SHA256: strings.Repeat("e", 64), DurationMS: 12_000,
		}},
	}
	builder := &finalJobSceneBuilder{
		ctx: context.Background(), result: result,
		resolver:          fixedClipDurationResolver{catalogDurationMS: 53_000},
		renderLanguage:    "it",
		scenesByID:        map[string]contract.Scene{"scene-outro": scene},
		seenRuntimeAssets: map[string]bool{},
	}
	segment := capabilityaudio.TimelineSegment{
		ID: "scene-outro", DurationUS: 53_000_000, FixedMedia: true,
		AudioIntents: []capabilityaudio.AudioIntent{{
			Mode: capabilityaudio.AudioSilence, TimelineDurationUS: 53_000_000,
		}},
	}
	if err := builder.appendFixedSegment(segment, scene); err != nil {
		t.Fatalf("a 12s authored outro cut from a 53s source must be accepted: %v", err)
	}
	if len(builder.remoteScenes) != 1 || builder.plannedDurationMS != 12_000 {
		t.Fatalf("planned scenes = %d duration = %dms, want one 12000ms outro", len(builder.remoteScenes), builder.plannedDurationMS)
	}
}

// TestResolveFinalJobFixedMediaAssetFallsBackToTheCompleteClip covers the
// complete-clip sentinel (requested == 0): the catalog duration remains the
// comparison target only when the caller carried no window at all.
func TestResolveFinalJobFixedMediaAssetFallsBackToTheCompleteClip(t *testing.T) {
	resolver := fixedClipDurationResolver{catalogDurationMS: 106_000}
	asset, err := resolveFinalJobFixedMediaAsset(context.Background(), resolver, fixedClipDurationResult(106_004), "clip-originale-13", "clip-13", "it", 0)
	if err != nil {
		t.Fatalf("complete-clip render within tolerance must be accepted: %v", err)
	}
	if got := finalJobInt64(asset["duration_ms"]); got != 106_004 {
		t.Fatalf("duration_ms = %d, want the certified render duration", got)
	}
}
