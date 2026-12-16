package scriptgeneration

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func clipBoundNarrationScene() contract.Scene {
	return contract.Scene{
		ID: "epilogo-finale",
		Clip: &contract.ClipReference{
			ID: "yt_jdr5-Qx479g_592_654_v1", DurationUS: 62_000_000,
		},
		ExecutionMode: scriptpkg.SceneExecutionGenerated,
	}
}

func TestValidateNarrationVisualCoverageRejectsTTSPastClip(t *testing.T) {
	err := validateNarrationVisualCoverage(clipBoundNarrationScene(), ttsDurationMS(724))
	if err == nil {
		t.Fatal("724s narration on a 62s clip must fail")
	}
	for _, want := range []string{"TTS_DURATION_EXCEEDS_CLIP_SOURCE", "epilogo-finale", "yt_jdr5-Qx479g_592_654_v1", "724000ms", "62000ms"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestValidateNarrationVisualCoverageAllowsOneFrameHold(t *testing.T) {
	scene := clipBoundNarrationScene()
	if err := validateNarrationVisualCoverage(scene, 62_000+visualCoverageToleranceMS); err != nil {
		t.Fatalf("single-frame hold rejected: %v", err)
	}
	if err := validateNarrationVisualCoverage(scene, 62_000+visualCoverageToleranceMS+1); err == nil {
		t.Fatal("two-frame overflow must fail closed")
	}
}

func TestValidateNarrationVisualCoverageExemptsStockAndFixedMedia(t *testing.T) {
	folder := "stock-folder"
	stock := clipBoundNarrationScene()
	stock.Stock = &scriptpkg.StockBinding{FolderID: folder}
	if err := validateNarrationVisualCoverage(stock, 724_000); err != nil {
		t.Fatalf("stock-covered scene rejected: %v", err)
	}
	fixed := clipBoundNarrationScene()
	fixed.ExecutionMode = scriptpkg.SceneExecutionFixedMedia
	if err := validateNarrationVisualCoverage(fixed, 724_000); err != nil {
		t.Fatalf("fixed media without TTS rejected: %v", err)
	}
	clipOnlyStock := clipBoundNarrationScene()
	clipOnlyStock.Clip.AsStock = true
	if err := validateNarrationVisualCoverage(clipOnlyStock, 724_000); err != nil {
		t.Fatalf("stock-marked clip scene rejected: %v", err)
	}
}
