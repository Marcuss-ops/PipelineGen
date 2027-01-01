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

func TestTicket15MeasuredTTSIsBoundByPhysicalClipForCap06AndCap08(t *testing.T) {
	for _, tc := range []struct {
		name            string
		physicalMS      int64
		sceneEstimateMS int64
		windowMS        int64
		measuredTTSMS   int64
		estimated       bool
	}{
		// cap-06's old 14.8s coverage was only a speech estimate. Its
		// certified physical source is 35s and covers the measured 16s TTS.
		{name: "cap-06", physicalMS: 35_000, sceneEstimateMS: 14_800, windowMS: 14_800, measuredTTSMS: 16_000, estimated: true},
		// cap-08's old 11.6s coverage was only a speech estimate; the
		// physical source is 15s and covers its 12s render request.
		{name: "cap-08", physicalMS: 15_000, sceneEstimateMS: 11_600, windowMS: 11_600, measuredTTSMS: 12_000, estimated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clip := &contract.ClipReference{
				ID: tc.name, DurationUS: tc.physicalMS * 1000,
				SourceOutMS: tc.windowMS, SourceWindowEstimated: tc.estimated,
			}
			scene := contract.Scene{
				ID: tc.name, DurationMS: tc.sceneEstimateMS,
				Clip: clip, Clips: []*contract.ClipReference{clip},
				ExecutionMode: scriptpkg.SceneExecutionGenerated,
			}
			if err := validateNarrationVisualCoverage(scene, tc.measuredTTSMS); err != nil {
				t.Fatalf("measured %dms TTS must fit the %dms physical clip despite the %dms speech estimate: %v", tc.measuredTTSMS, tc.physicalMS, tc.sceneEstimateMS, err)
			}
		})
	}
}

func TestValidateNarrationVisualCoverageRejectsRealPhysicalShortfall(t *testing.T) {
	clip := &contract.ClipReference{
		ID: "short-physical-source", DurationUS: 14_800_000,
		SourceOutMS: 14_800, SourceWindowEstimated: true,
	}
	scene := contract.Scene{ID: "cap-06-short-source", DurationMS: 14_800, Clip: clip, Clips: []*contract.ClipReference{clip}}
	if err := validateNarrationVisualCoverage(scene, 16_000); err == nil || !strings.Contains(err.Error(), "TTS_DURATION_EXCEEDS_CLIP_SOURCE") {
		t.Fatalf("16s measured TTS on a genuinely 14.8s source = %v, want source coverage rejection", err)
	}
}

func TestValidateNarrationVisualCoverageRequiresPhysicalDurationForEstimatedWindow(t *testing.T) {
	clip := &contract.ClipReference{ID: "unmeasured", SourceOutMS: 14_800, SourceWindowEstimated: true}
	scene := contract.Scene{ID: "unknown-source", DurationMS: 14_800, Clip: clip, Clips: []*contract.ClipReference{clip}}
	if err := validateNarrationVisualCoverage(scene, 14_000); err == nil || !strings.Contains(err.Error(), "VISUAL_SOURCE_DURATION_UNVERIFIED") {
		t.Fatalf("unmeasured physical source = %v, want fail-closed unverified-duration error", err)
	}
}

func TestResolveEstimatedNarrationWindowUsesMeasuredTTSInsidePhysicalClip(t *testing.T) {
	clip := &contract.ClipReference{
		ID: "cap-06", DurationUS: 35_000_000,
		SourceOutMS: 14_800, SourceWindowEstimated: true,
	}
	scene := contract.Scene{ID: "cap-06", DurationMS: 14_800, Clip: clip, Clips: []*contract.ClipReference{clip}}
	if !resolveEstimatedNarrationWindow(&scene, 16_000) {
		t.Fatal("estimated source window was not resolved")
	}
	if scene.DurationMS != 16_000 || scene.DurationUS != 16_000_000 || clip.SourceOutMS != 16_000 {
		t.Fatalf("resolved scene duration/window = %dms/%dµs/[0,%d), want 16000ms/16000000µs/[0,16000)", scene.DurationMS, scene.DurationUS, clip.SourceOutMS)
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

func TestMeasuredNarrationCoverageRegression(t *testing.T) {
	for _, r := range [][2]int64{
		{49944, 45000},
		{54888, 45000},
		{49944, 45000},
		{15192, 14000},
		{24480, 24000},
		{8616, 8000},
		{13056, 13000},
		{24480, 24000},
		{23616, 23000},
		{11712, 11000},
		{13200, 12000},
		{12552, 12000},
	} {
		scene := clipBoundNarrationScene()
		scene.Clip.DurationUS = r[1] * 1000
		if err := validateNarrationVisualCoverage(scene, r[0]); err == nil || !strings.Contains(err.Error(), "TTS_DURATION_EXCEEDS_CLIP_SOURCE") {
			t.Fatal(r, err)
		} else if deriveErrorCode(err, StageGeneratingVoiceovers) != "TTS_DURATION_EXCEEDS_CLIP_SOURCE" {
			t.Fatal("lost coverage code")
		}
		scene.Clip.DurationUS = r[0] * 1000
		if err := validateNarrationVisualCoverage(scene, r[0]); err != nil {
			t.Fatal(r, err)
		}
	}
}
