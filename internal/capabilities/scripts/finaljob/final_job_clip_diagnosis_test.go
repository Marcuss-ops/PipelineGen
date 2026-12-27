package finaljob

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestDiagnoseLocalizedRendersExplainsRejectedClipOnlyReceipt(t *testing.T) {
	result := &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{
		{SceneID: "c01", ClipID: "clip-1", Language: "it", SHA256: strings.Repeat("a", 64), DurationMS: 1000, DriveFileID: "drive-1"},
		{SceneID: "c01", ClipID: "clip-2", Language: "en", DurationMS: 900, DriveFileID: "drive-2"},
	}}
	rejections := DiagnoseLocalizedRenders(result, "c01", "en")
	if len(rejections) != 2 {
		t.Fatalf("expected both the language and digest rejections, got %+v", rejections)
	}
	if rejections[0].Code != "language_mismatch" || rejections[1].Code != "sha256_missing" {
		t.Fatalf("unexpected rejection order: %+v", rejections)
	}
	_, _, err := clipSceneRuntimeAsset(nil, nil, result, "en", nil, "c01")
	if err == nil || !strings.Contains(err.Error(), "sha256_missing") || !strings.Contains(err.Error(), "language_mismatch") {
		t.Fatalf("clip-only error must carry both diagnoses: %v", err)
	}
}
