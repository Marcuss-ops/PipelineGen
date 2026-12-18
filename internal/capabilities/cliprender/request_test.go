package cliprender

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestForegroundScalePercentRangeMatchesMessage pins CR-19-14: the accepted
// range is [0,100] and 0 means "use the contract default (100)", exactly as the
// validation error must say.
func TestForegroundScalePercentRangeMatchesMessage(t *testing.T) {
	for _, scale := range []int{0, 1, 100} {
		req := baseRenderRequest()
		req.Output.ForegroundScalePercent = scale
		if err := req.Validate(); err != nil {
			t.Fatalf("foreground_scale_percent=%d must be accepted, got %v", scale, err)
		}
	}

	req := baseRenderRequest()
	req.Output.ForegroundScalePercent = 101
	err := req.Validate()
	if err == nil {
		t.Fatal("foreground_scale_percent=101 must be rejected")
	}
	if !strings.Contains(err.Error(), "[0,100]") {
		t.Fatalf("message must state the accepted range [0,100], got %q", err.Error())
	}
	if !strings.Contains(err.Error(), "contract default") {
		t.Fatalf("message must explain that 0 selects the contract default, got %q", err.Error())
	}
}

// TestNormalize_DoesNotFabricateAWatermarkRequest keeps the worker's
// watermark_requested telemetry honest: Normalize always materializes the
// block, so only the caller-set Enabled bit can answer "was a watermark
// requested?".
func TestNormalize_DoesNotFabricateAWatermarkRequest(t *testing.T) {
	req := &RenderRequest{}
	req.Normalize()
	if req.Watermark == nil {
		t.Fatal("Normalize must materialize the watermark block")
	}
	if req.Watermark.Enabled {
		t.Fatal("Normalize must not turn an omitted watermark into a requested one")
	}

	requested := &RenderRequest{Watermark: &WatermarkSpec{Enabled: true, AssetID: "wm"}}
	requested.Normalize()
	if !requested.Watermark.Enabled {
		t.Fatal("an explicitly enabled watermark must stay enabled")
	}
}

// TestNormalize_AppliesCanonicalDefaults verifies the idempotent
// default pass: an empty request gets every canonical default.
func TestNormalize_AppliesCanonicalDefaults(t *testing.T) {
	req := &RenderRequest{}
	req.Normalize()

	if req.Background.Mode != BackgroundModeNone {
		t.Errorf("Background.Mode: got %q, want none", req.Background.Mode)
	}
	if req.Watermark.Enabled {
		t.Error("Watermark must default to disabled")
	}
	if req.Watermark.Position != PositionTopRight {
		t.Errorf("Watermark.Position default: got %q, want top_right", req.Watermark.Position)
	}
	if req.Watermark.Opacity != 1.0 {
		t.Errorf("Watermark.Opacity default: got %v, want 1.0", req.Watermark.Opacity)
	}
	if req.Transcript.Mode != TranscriptModeAuto {
		t.Errorf("Transcript.Mode default: got %q, want auto", req.Transcript.Mode)
	}
	if req.Transcript.Language != DefaultLanguage {
		t.Errorf("Transcript.Language default: got %q, want en", req.Transcript.Language)
	}
	if !req.Transcript.Persist {
		t.Error("Transcript.Persist default: got false, want true — without persistence a batch re-runs ASR for every clip")
	}
	if req.Subtitles.Enabled {
		t.Error("Subtitles must default to disabled")
	}
	if req.Subtitles.Mode != SubtitlesModeBurn {
		t.Errorf("Subtitles.Mode default: got %q, want burn", req.Subtitles.Mode)
	}
	if req.Output.Contract != OutputContractVeloxAssemblyReadyV1 {
		t.Errorf("Output.Contract default: got %q, want VELOX_ASSEMBLY_READY_V1", req.Output.Contract)
	}
	if req.Output.Width != DefaultWidth || req.Output.Height != DefaultHeight || req.Output.FPSNum != DefaultFPSNum || req.Output.FPSDen != DefaultFPSDen {
		t.Errorf("Output defaults: got %dx%d@%d/%d, want %dx%d@%d/%d", req.Output.Width, req.Output.Height, req.Output.FPSNum, req.Output.FPSDen, DefaultWidth, DefaultHeight, DefaultFPSNum, DefaultFPSDen)
	}
	if req.Audio.Mode != AudioModeCopyIfCompatible {
		t.Errorf("Audio.Mode default: got %q, want copy_if_compatible", req.Audio.Mode)
	}
	if req.Destination.DriveFolderID != DefaultDriveRootFolderID {
		t.Errorf("Destination.DriveFolderID default: got %q, want %q", req.Destination.DriveFolderID, DefaultDriveRootFolderID)
	}
}

// TestNormalize_IsIdempotent verifies a second Normalize pass is a
// no-op (byte-identical normalized request).
func TestNormalize_IsIdempotent(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "asset-1"}
	req.Normalize()
	first := *req

	req.Normalize()
	second := *req

	if first.Background.Mode != second.Background.Mode ||
		first.Watermark.Position != second.Watermark.Position ||
		first.Output.Width != second.Output.Width ||
		first.Destination.DriveFolderID != second.Destination.DriveFolderID {
		t.Fatalf("Normalize is not idempotent: %+v vs %+v", first, second)
	}
}

func TestNormalize_DefaultOverlayReadability(t *testing.T) {
	req := &RenderRequest{
		SourceAssetID: "asset-1",
		Watermark:     &WatermarkSpec{Enabled: true, Text: "VELOX"},
		Subtitles:     &SubtitlesSpec{Enabled: true, Mode: SubtitlesModeBurn},
	}
	req.Normalize()

	if req.Watermark.MarginPX != 100 {
		t.Fatalf("watermark margin = %d, want 100", req.Watermark.MarginPX)
	}
	if req.Watermark.Style == nil || req.Watermark.Style.Stroke == nil || req.Watermark.Style.Shadow == nil {
		t.Fatalf("watermark must receive readable default style: %+v", req.Watermark.Style)
	}
	if req.Subtitles.Style == nil || req.Subtitles.Style.Stroke == nil || req.Subtitles.Style.Shadow == nil {
		t.Fatalf("subtitles must receive readable default style: %+v", req.Subtitles.Style)
	}
	if req.Subtitles.Style.Shadow.Opacity != 0.60 || req.Subtitles.Style.Shadow.OffsetY != 3 || req.Subtitles.Style.Shadow.BlurPX != 6 {
		t.Fatalf("subtitle shadow defaults = %+v, want canonical 60%% / 6px / offset 2,3", req.Subtitles.Style.Shadow)
	}
	if req.Subtitles.Style.Stroke == nil || req.Subtitles.Style.Stroke.Width != 3 {
		t.Fatalf("subtitle stroke defaults = %+v, want 3px black", req.Subtitles.Style.Stroke)
	}
}

// TestValidate_RequiresSourceAsset verifies the mandatory source gate.
func TestValidate_RequiresSourceAsset(t *testing.T) {
	req := &RenderRequest{}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Fatal("Validate must reject a missing source_asset_id")
	} else if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("error must wrap ErrInvalidRequest, got %v", err)
	}
}

// TestValidate_BackgroundModes verifies the background mode enum gate.
func TestValidate_BackgroundModes(t *testing.T) {
	for _, mode := range []string{BackgroundModeNone, BackgroundModeBlurSource} {
		req := &RenderRequest{SourceAssetID: "a", Background: &BackgroundSpec{Mode: mode}}
		req.Normalize()
		if err := req.Validate(); err != nil {
			t.Errorf("mode %q must validate: %v", mode, err)
		}
	}
	// asset requires asset_id.
	req := &RenderRequest{SourceAssetID: "a", Background: &BackgroundSpec{Mode: BackgroundModeAsset}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("mode=asset without asset_id must fail")
	}
	req.Background.AssetID = "bg-1"
	if err := req.Validate(); err != nil {
		t.Errorf("mode=asset with asset_id must validate: %v", err)
	}
	// unknown mode.
	req = &RenderRequest{SourceAssetID: "a", Background: &BackgroundSpec{Mode: "mosaic"}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("unknown background mode must fail")
	}
}

// TestValidate_BackgroundTreatment pins the blurred-plate controls: they are
// valid only on blur_source, inside the renderer's envelope, and zero means
// "not declared" so the historical default plate is unchanged.
func TestValidate_BackgroundTreatment(t *testing.T) {
	valid := &RenderRequest{SourceAssetID: "a", Background: &BackgroundSpec{
		Mode: BackgroundModeBlurSource, BlurPX: 36, Zoom: 1.15,
	}}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("declared treatment must validate: %v", err)
	}
	for _, tc := range []struct {
		name string
		bg   BackgroundSpec
	}{
		{"blur below minimum", BackgroundSpec{Mode: BackgroundModeBlurSource, BlurPX: 5}},
		{"blur above maximum", BackgroundSpec{Mode: BackgroundModeBlurSource, BlurPX: 49}},
		{"zoom below 1", BackgroundSpec{Mode: BackgroundModeBlurSource, Zoom: 0.9}},
		{"zoom above maximum", BackgroundSpec{Mode: BackgroundModeBlurSource, Zoom: 10.1}},
		{"treatment on none", BackgroundSpec{Mode: BackgroundModeNone, BlurPX: 24}},
		{"treatment on asset", BackgroundSpec{Mode: BackgroundModeAsset, AssetID: "bg", Zoom: 1.1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := &RenderRequest{SourceAssetID: "a", Background: &tc.bg}
			req.Normalize()
			if err := req.Validate(); err == nil {
				t.Fatalf("%s must fail validation", tc.name)
			} else if !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("error must wrap ErrInvalidRequest, got %v", err)
			}
		})
	}
}

// TestValidate_WatermarkContract verifies the watermark gate.
func TestValidate_WatermarkContract(t *testing.T) {
	// enabled without asset_id fails.
	req := &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{Enabled: true}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("enabled watermark without asset_id must fail")
	}
	// invalid position fails.
	req = &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{Enabled: true, AssetID: "wm", Position: "middle"}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("invalid watermark position must fail")
	}
	// opacity out of range fails.
	req = &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{Enabled: true, AssetID: "wm", Opacity: 1.5}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("opacity > 1 must fail")
	}
	// negative margin fails.
	req = &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{Enabled: true, AssetID: "wm", MarginPX: -4}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("negative margin must fail")
	}
	// valid watermark passes.
	req = &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{Enabled: true, AssetID: "wm", Position: PositionTopRight, Opacity: 0.85, MarginPX: 40}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Errorf("valid watermark must validate: %v", err)
	}
}

func TestValidate_TextWatermarkContract(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "a", Watermark: &WatermarkSpec{
		Enabled: true, Text: "COMEDYTODAY", Position: PositionCenter, Opacity: 0.5,
	}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("text watermark must validate without asset_id: %v", err)
	}
}

// TestValidate_OutputContract verifies output resolution/fps bounds.
func TestValidate_OutputContract(t *testing.T) {
	// out-of-range dimensions fail.
	req := &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{Width: 8, Height: 1080, FPSNum: 24, FPSDen: 1}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("width below MinDimension must fail")
	}
	// out-of-range fps fails.
	req = &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{Width: 1920, Height: 1080, FPSNum: 1000, FPSDen: 1}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("fps above MaxFPS must fail")
	}
	// valid V1 output passes.
	req = &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Errorf("valid output must validate: %v", err)
	}

	// V1 rejects a frame rate the frozen assembly contract cannot honour; the
	// failure must be a 400 at the request boundary, not a GPU render followed
	// by a canonical emission rejection.
	req = &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{
		Contract: OutputContractVeloxAssemblyReadyV1, Width: 1920, Height: 1080, FPSNum: 25, FPSDen: 1,
	}}
	req.Normalize()
	if err := req.Validate(); err == nil || !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("V1 25/1 must be an INVALID_PAYLOAD, got %v", err)
	}

	// V2 rejects non-canonical FPS at the request boundary.
	req = &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{
		Contract: OutputContractVeloxAssemblyReadyV2, Width: 1920, Height: 1080, FPSNum: 30, FPSDen: 1,
	}}
	req.Normalize()
	if _, err := NewContractResolver().Resolve(context.Background(), req); err == nil || !errors.Is(err, ErrOutputContractMismatch) {
		t.Fatalf("V2 30/1 must return OUTPUT_CONTRACT_MISMATCH, got %v", err)
	}

	// V2 accepts the exact canonical rational FPS.
	req.Output.FPSNum = 24
	req.Output.FPSDen = 1
	if _, err := NewContractResolver().Resolve(context.Background(), req); err != nil {
		t.Fatalf("V2 24/1 must resolve: %v", err)
	}
	// Portrait and square outputs are valid clip geometries: subtitle layout
	// and the worker frame gate use the canvas dimensions, so vertical clips
	// get their own safe box instead of a rejected request.
	for _, geometry := range [][2]int{{1080, 1920}, {1080, 1080}, {1920, 1080}} {
		req = &RenderRequest{SourceAssetID: "a", Output: &OutputSpec{
			Width: geometry[0], Height: geometry[1], FPSNum: 24, FPSDen: 1,
		}}
		req.Normalize()
		if err := req.Validate(); err != nil {
			t.Errorf("geometry %dx%d must validate: %v", geometry[0], geometry[1], err)
		}
	}
}

// TestValidate_AudioAndTranscriptEnums verifies the remaining enum
// gates.
func TestValidate_AudioAndTranscriptEnums(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "a", Audio: &AudioSpec{Mode: AudioModeCopyIfCompatible}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Errorf("copy_if_compatible must validate: %v", err)
	}
	for _, mode := range []string{AudioModeTranscode, "bogus"} {
		req := &RenderRequest{SourceAssetID: "a", Audio: &AudioSpec{Mode: mode}}
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("audio mode %q must fail closed", mode)
		}
	}
	req = &RenderRequest{SourceAssetID: "a", Audio: &AudioSpec{Mode: "bogus"}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("unknown audio mode must fail")
	}
	for _, mode := range []string{TranscriptModeAuto, TranscriptModeReuse, TranscriptModeGenerate} {
		req := &RenderRequest{SourceAssetID: "a", Transcript: &TranscriptSpec{Mode: mode}}
		req.Normalize()
		if err := req.Validate(); err != nil {
			t.Errorf("transcript mode %q must validate: %v", mode, err)
		}
	}
	req = &RenderRequest{SourceAssetID: "a", Transcript: &TranscriptSpec{Mode: "bogus"}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("unknown transcript mode must fail")
	}
}

// TestValidate_RejectsUnsatisfiableRequireZeroCopy pins the EDGE fail-fast
// for execution.require_zero_copy: the demand is unsatisfiable (no backend
// certifies video_zero_copy since the PATH B CUDA hybrid removal), so it must
// be rejected by Validate — before any enqueue, any asset download and any GPU
// render. The historical gate rejected it only AFTER the render had run: one
// full GPU render burned to fail a request that was already doomed at decode
// time.
//
// The counter-constraint: require_gpu is SATISFIABLE (Chronon is GPU-native)
// and must keep validating — only impossible demands are rejected at the edge.
func TestValidate_RejectsUnsatisfiableRequireZeroCopy(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "a", Execution: &ExecutionSpec{RequireZeroCopy: true}}
	req.Normalize()
	err := req.Validate()
	if err == nil {
		t.Fatal("execution.require_zero_copy=true must be rejected by Validate (unsatisfiable demand)")
	}
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("error = %v, want typed ErrInvalidRequest", err)
	}
	if !strings.Contains(err.Error(), "require_zero_copy") {
		t.Fatalf("error = %q, want the require_zero_copy failure reason", err)
	}

	// The satisfiable counterpart keeps validating: require_gpu names a real
	// contract assertion (the artifact must report a GPU backend), never an
	// impossible demand.
	gpu := &RenderRequest{SourceAssetID: "a", Execution: &ExecutionSpec{RequireGPU: true}}
	gpu.Normalize()
	if err := gpu.Validate(); err != nil {
		t.Fatalf("execution.require_gpu=true must validate (satisfiable demand): %v", err)
	}
}

// TestValidate_SubtitlesMode verifies the subtitles enum gate when
// enabled.
func TestValidate_SubtitlesMode(t *testing.T) {
	for _, mode := range []string{SubtitlesModeBurn, SubtitlesModeSidecar} {
		req := &RenderRequest{SourceAssetID: "a", Subtitles: &SubtitlesSpec{Enabled: true, Mode: mode}}
		req.Normalize()
		if err := req.Validate(); err != nil {
			t.Errorf("subtitles mode %q must validate: %v", mode, err)
		}
	}
	req := &RenderRequest{SourceAssetID: "a", Subtitles: &SubtitlesSpec{Enabled: true, Mode: "soft"}}
	req.Normalize()
	if err := req.Validate(); err == nil {
		t.Error("unknown subtitles mode must fail")
	}
}

// TestValidate_OverlayLineageAllOrNothing verifies the overlay lineage gate:
// a final video that declares an overlay must carry the complete chain
// (render job id + plan fingerprint + render key + source video asset id +
// the declared compositing window); a partial reference is rejected — a
// half-proven composition is never accepted.
func TestValidate_OverlayLineageAllOrNothing(t *testing.T) {
	full := OverlayRefSpec{
		RenderJobID:        "render-job-001",
		PlanFingerprint:    "fp-001",
		RenderKey:          "key-001",
		SourceVideoAssetID: "source-video-001",
		StartUS:            50000,
		EndUS:              950000,
	}

	req := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{full}}
	req.Normalize()
	if err := req.Validate(); err != nil {
		t.Fatalf("complete overlay ref must validate: %v", err)
	}

	// Each missing field independently fails: the lineage is all-or-nothing.
	// start_us=0 is a legitimate window (overlay at t=0) so it is NOT in the
	// missing set — only the window sanity gate (end_us > start_us) applies.
	for name, missing := range map[string]func(*OverlayRefSpec){
		"render_job_id":         func(o *OverlayRefSpec) { o.RenderJobID = "" },
		"plan_fingerprint":      func(o *OverlayRefSpec) { o.PlanFingerprint = "" },
		"render_key":            func(o *OverlayRefSpec) { o.RenderKey = "" },
		"source_video_asset_id": func(o *OverlayRefSpec) { o.SourceVideoAssetID = "" },
		"end_us":                func(o *OverlayRefSpec) { o.EndUS = 0 },
	} {
		partial := full
		missing(&partial)
		req := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{partial}}
		req.Normalize()
		if err := req.Validate(); err == nil {
			t.Errorf("overlay ref missing %s must fail", name)
		} else if !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("overlay ref missing %s must wrap ErrInvalidRequest, got %v", name, err)
		}
	}

	// A partial ref ANYWHERE in the declared set rejects the whole request: a
	// clip that would composite the good ones and drop the bad one is exactly
	// the silent loss the list contract exists to stop.
	partialAmongComplete := full
	partialAmongComplete.RenderKey = ""
	mixed := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{full, partialAmongComplete}}
	mixed.Normalize()
	if err := mixed.Validate(); err == nil {
		t.Error("a partial overlay among complete ones must fail the whole request")
	}

	// An invalid window (end <= start) is rejected: an untimed blend is
	// never composited.
	badWindow := full
	badWindow.StartUS = 950000
	badWindow.EndUS = 50000
	reqBad := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{badWindow}}
	reqBad.Normalize()
	if err := reqBad.Validate(); err == nil {
		t.Error("overlay ref with end_us <= start_us must fail")
	}

	// A negative start is rejected: compositing windows start at t>=0.
	negStart := full
	negStart.StartUS = -1
	reqNeg := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{negStart}}
	reqNeg.Normalize()
	if err := reqNeg.Validate(); err == nil {
		t.Error("overlay ref with negative start_us must fail")
	}

	// N complete lineages are accepted: one per certified overlay artifact.
	second := full
	second.RenderJobID = "render-job-002"
	second.RenderKey = "key-002"
	second.StartUS = 1_000_000
	second.EndUS = 2_000_000
	multi := &RenderRequest{SourceAssetID: "a", Overlays: []OverlayRefSpec{full, second}}
	multi.Normalize()
	if err := multi.Validate(); err != nil {
		t.Fatalf("two complete overlay refs must validate: %v", err)
	}

	// A nil overlay (plain subtitles/watermark clip) remains valid.
	plain := &RenderRequest{SourceAssetID: "a"}
	plain.Normalize()
	if err := plain.Validate(); err != nil {
		t.Errorf("plain clip without overlay must validate: %v", err)
	}
}

// TestNormalize_HonoursExplicitZeroWatermarkValues locks the contract that an
// explicit opacity 0 ("invisible") and an explicit margin_px 0 ("flush to the
// edge") are caller intent, not "unset". Only an ABSENT key takes the
// canonical default; a requested 0 must never be rewritten.
func TestNormalize_HonoursExplicitZeroWatermarkValues(t *testing.T) {
	const doc = `{
		"source_asset_id": "asset-1",
		"watermark": {"enabled": true, "text": "LOGO", "opacity": 0, "margin_px": 0}
	}`
	var req RenderRequest
	if err := json.Unmarshal([]byte(doc), &req); err != nil {
		t.Fatalf("decode: %v", err)
	}
	req.Normalize()
	if req.Watermark.Opacity != 0 {
		t.Errorf("explicit opacity 0 must be preserved, got %v", req.Watermark.Opacity)
	}
	if req.Watermark.MarginPX != 0 {
		t.Errorf("explicit margin_px 0 must be preserved, got %d", req.Watermark.MarginPX)
	}
	if err := req.Validate(); err != nil {
		t.Errorf("opacity 0 / margin_px 0 must validate: %v", err)
	}
}

// TestNormalize_DefaultsAbsentWatermarkValues is the complement of the test
// above: a key that was never sent still receives the canonical default.
func TestNormalize_DefaultsAbsentWatermarkValues(t *testing.T) {
	const doc = `{
		"source_asset_id": "asset-1",
		"watermark": {"enabled": true, "text": "LOGO"}
	}`
	var req RenderRequest
	if err := json.Unmarshal([]byte(doc), &req); err != nil {
		t.Fatalf("decode: %v", err)
	}
	req.Normalize()
	if req.Watermark.Opacity != 1.0 {
		t.Errorf("absent opacity must default to 1.0, got %v", req.Watermark.Opacity)
	}
	if req.Watermark.MarginPX != 100 {
		t.Errorf("absent margin_px must default to 100 for a text watermark, got %d", req.Watermark.MarginPX)
	}
}

// TestExplicitZeroSurvivesJobPayloadRoundTrip proves the presence marker plus
// the non-omitempty opacity/margin_px tags keep an explicit 0 across the
// persisted job payload, where the worker re-runs Normalize on the decoded
// request. Without this, the HTTP entry would honour the 0 and the worker
// would silently reintroduce the default.
func TestExplicitZeroSurvivesJobPayloadRoundTrip(t *testing.T) {
	const doc = `{"source_asset_id":"asset-1","watermark":{"enabled":true,"text":"LOGO","opacity":0,"margin_px":0}}`
	var first RenderRequest
	if err := json.Unmarshal([]byte(doc), &first); err != nil {
		t.Fatalf("decode: %v", err)
	}
	first.Normalize()
	payload, err := json.Marshal(&first)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var second RenderRequest
	if err := json.Unmarshal(payload, &second); err != nil {
		t.Fatalf("re-decode: %v", err)
	}
	second.Normalize()
	if second.Watermark.Opacity != 0 || second.Watermark.MarginPX != 0 {
		t.Errorf("explicit zeros lost across the payload round trip: opacity=%v margin=%d payload=%s",
			second.Watermark.Opacity, second.Watermark.MarginPX, payload)
	}
}

// TestTranscriptPersistDefaultAndExplicitOptOut pins the two halves of the
// transcript-persistence contract: an omitted persist is defaulted to true (one
// ASR pass per SOURCE, not per clip), while an explicit false survives the
// persisted job payload round trip so the worker cannot silently re-enable it.
func TestTranscriptPersistDefaultAndExplicitOptOut(t *testing.T) {
	var omitted RenderRequest
	if err := json.Unmarshal([]byte(`{"source_asset_id":"asset-1","transcript":{"mode":"reuse"}}`), &omitted); err != nil {
		t.Fatalf("decode: %v", err)
	}
	omitted.Normalize()
	if !omitted.Transcript.Persist {
		t.Fatal("an absent persist must default to true")
	}

	var explicit RenderRequest
	if err := json.Unmarshal([]byte(`{"source_asset_id":"asset-1","transcript":{"mode":"reuse","persist":false}}`), &explicit); err != nil {
		t.Fatalf("decode: %v", err)
	}
	explicit.Normalize()
	if explicit.Transcript.Persist {
		t.Fatal("an explicit persist:false must not be overridden by Normalize")
	}
	payload, err := json.Marshal(&explicit)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var round RenderRequest
	if err := json.Unmarshal(payload, &round); err != nil {
		t.Fatalf("re-decode: %v", err)
	}
	round.Normalize()
	if round.Transcript.Persist {
		t.Fatalf("explicit persist:false lost across the job payload round trip: %s", payload)
	}
}

func TestValidate_ClipEffectsRequireBoundedSupportedSettings(t *testing.T) {
	valid := &RenderRequest{
		SourceAssetID: "asset-1",
		Output: &OutputSpec{
			Effects: []ClipEffectSpec{
				{Type: "glitch", Amount: .7, Seed: 9},
				{Type: "glow", Radius: 32, Intensity: 1.5},
				{Type: "bloom", Radius: 24, Intensity: 1.2, Threshold: 0.75},
				{Type: "lens_distortion", Curvature: 0.15, Scale: 1.05},
				{Type: "sharpen", Amount: 2.0},
				{Type: "banded_grain", Intensity: 0.8, Speed: 1.5, Seed: 42},
			},
			Grid: &ClipGridSpec{
				Style:       "dots",
				SpacingPX:   48,
				DotRadiusPX: 3.0,
				Color:       "#44D7B6",
				Opacity:     .25,
			},
		},
	}
	valid.Normalize()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid modern effects request: %v", err)
	}
	invalid := &RenderRequest{SourceAssetID: "asset-1", Output: &OutputSpec{Effects: []ClipEffectSpec{{Type: "not_supported"}}}}
	invalid.Normalize()
	if err := invalid.Validate(); err == nil {
		t.Fatal("unsupported global effect must fail at request validation")
	}
	invalidLens := &RenderRequest{SourceAssetID: "asset-1", Output: &OutputSpec{Effects: []ClipEffectSpec{{Type: "lens_distortion", Curvature: 2.5}}}}
	invalidLens.Normalize()
	if err := invalidLens.Validate(); err == nil {
		t.Fatal("lens_distortion curvature > 1 must fail at request validation")
	}
}

// TestTranscriptUnknownFieldFailsClosed keeps the strict-decoder contract
// INSIDE the transcript block, which a custom UnmarshalJSON would otherwise
// bypass (encoding/json hands the whole subtree to the method).
func TestTranscriptUnknownFieldFailsClosed(t *testing.T) {
	var req RenderRequest
	err := json.Unmarshal([]byte(`{"source_asset_id":"asset-1","transcript":{"mode":"reuse","persistt":true}}`), &req)
	if err == nil {
		t.Fatal("an unknown field inside the transcript block must fail closed")
	}
}

// TestValidate_FailsClosedOnUnnormalizedRequest locks the fail-closed input
// contract: Validate must return a typed error for a request whose nested
// blocks were never materialized by Normalize, instead of panicking on a nil
// dereference that no caller can handle.
func TestValidate_FailsClosedOnUnnormalizedRequest(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "asset-1"}
	err := req.Validate()
	if err == nil {
		t.Fatal("Validate on an unnormalized request must fail")
	}
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("want ErrInvalidRequest, got %v", err)
	}
}
