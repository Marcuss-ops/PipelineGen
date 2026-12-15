package finaljob

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func placementFixture() *contract.GenerateResult {
	certified := func(assetID string, placement int, in, out int64) contract.LocalizedRenderResult {
		return contract.LocalizedRenderResult{
			SceneID: "intro", Language: "it", ClipID: "clip-1",
			PlacementIndex: placement, SourceInUS: in, SourceOutUS: out,
			AssetID: assetID, DriveFileID: "drive-" + assetID, SHA256: strings.Repeat("f", 64),
			LocalPath: "/tmp/" + assetID + ".mp4", DurationMS: (out - in) / 1000,
		}
	}
	return &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{
		certified("render-a", 0, 0, 28_000_000),
		certified("render-b", 1, 10_000_000, 55_000_000),
	}}
}

func TestCertifiedLocalizedRenderForPlacementSelectsExactWindow(t *testing.T) {
	result := placementFixture()
	a, ok := CertifiedLocalizedRenderForPlacement(result, "intro", "clip-1", "it", 0, 0, 28_000_000)
	if !ok || a.AssetID != "render-a" {
		t.Fatalf("placement 0 = %+v ok=%v, want render-a", a, ok)
	}
	b, ok := CertifiedLocalizedRenderForPlacement(result, "intro", "clip-1", "it", 1, 10_000_000, 55_000_000)
	if !ok || b.AssetID != "render-b" {
		t.Fatalf("placement 1 = %+v ok=%v, want render-b", b, ok)
	}
	if got, ok := CertifiedLocalizedRenderForPlacement(result, "intro", "clip-1", "it", 0, 10_000_000, 55_000_000); ok {
		t.Fatalf("mismatched placement/window reused %+v", got)
	}
}

func TestCertifiedLocalizedRenderForPlacementRejectsLegacyWindowMismatch(t *testing.T) {
	result := &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{{
		SceneID: "intro", Language: "it", ClipID: "clip-1",
		AssetID: "legacy", SHA256: strings.Repeat("f", 64),
		LocalPath: "/tmp/legacy.mp4", DurationMS: 28_000,
	}}}
	if got, ok := CertifiedLocalizedRenderForPlacement(result, "intro", "clip-1", "it", 0, 0, 28_000_000); ok {
		t.Fatalf("legacy render without window matched a bounded placement: %+v", got)
	}
}

type fakeWholeClipResolver struct {
	source FinalJobRuntimeAssetV1
}

func (f fakeWholeClipResolver) ResolveFinalJobAsset(_ context.Context, _ string) (FinalJobRuntimeAssetV1, error) {
	return f.source, nil
}

func (fakeWholeClipResolver) FinalJobPublishedFileSize(_ context.Context, _ string) (int64, error) {
	return 1024, nil
}

func TestResolveFinalJobFixedMediaAssetUsesWholeClipRenderWhenWindowMatchesSource(t *testing.T) {
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "")
	renderSHA := strings.Repeat("a", 64)
	result := &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{{
		SceneID: "clip-28", Language: "it", ClipID: "yt_clip_28",
		AssetID: "rendered-clip-28", DriveFileID: "drive-rendered-28", SHA256: renderSHA,
		DurationMS: 13_000,
	}}}
	resolver := fakeWholeClipResolver{source: FinalJobRuntimeAssetV1{
		AssetID:    "yt_clip_28",
		SHA256:     strings.Repeat("b", 64),
		Additional: map[string]json.RawMessage{"duration_ms": json.RawMessage("13000")},
	}}
	got, err := resolveFinalJobFixedMediaAssetForPlacement(context.Background(), resolver, result, "clip-28", "yt_clip_28", "it", 0, 0, 13_000, 13_000)
	if err != nil {
		t.Fatalf("resolveFinalJobFixedMediaAssetForPlacement: %v", err)
	}
	if got["sha256"] != renderSHA {
		t.Fatalf("sha256 = %v, want rendered %s (fell back to raw source!)", got["sha256"], renderSHA)
	}
}
