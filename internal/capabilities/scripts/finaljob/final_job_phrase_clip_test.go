package finaljob

import (
	"context"
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestFinalJobPhraseOverlayClipUsesCertifiedStandaloneItemArtifact(t *testing.T) {
	const sceneID = "scene-01-origini-maria"
	const phraseID = "phrase-01"
	sha := strings.Repeat("a", 64)
	result := &contract.GenerateResult{
		OverlayPlan: &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
			ID: phraseID, SceneID: sceneID, Kind: "text_phrase",
		}}},
		OverlayRender: &contract.RenderReference{Items: []contract.OverlayItemRenderReference{{
			ItemID: phraseID,
			Artifact: &contract.RenderArtifact{
				ID: "rendered-phrase", DriveFileID: "drive-phrase", SHA256: sha,
				MimeType: "video/mp4", SizeBytes: 8192, DurationUS: 3_500_000,
				CopyEligible: true,
			},
		}}},
	}

	asset, durationMS, overlayID, ok, err := finalJobPhraseOverlayClip(context.Background(), result, sceneID)
	if err != nil {
		t.Fatalf("finalJobPhraseOverlayClip: %v", err)
	}
	if !ok || overlayID != phraseID {
		t.Fatalf("phrase fallback = (ok=%t, overlayID=%q), want certified phrase %q", ok, overlayID, phraseID)
	}
	if durationMS != 3500 || asset["duration_ms"] != int64(3500) {
		t.Fatalf("phrase asset duration = %d ms / %v, want 3500 ms", durationMS, asset["duration_ms"])
	}
	if asset["sha256"] != sha {
		t.Fatalf("phrase asset SHA = %v, want %s", asset["sha256"], sha)
	}
}
