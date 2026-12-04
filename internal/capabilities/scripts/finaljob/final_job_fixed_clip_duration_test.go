package finaljob

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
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
