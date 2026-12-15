package finaljob

import (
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
