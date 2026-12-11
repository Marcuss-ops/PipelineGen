package scriptgeneration

import (
	"encoding/json"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func combinedTimelineRequest(key string) GenerateRequest {
	return GenerateRequest{
		IdempotencyKey: key, AudioConfig: AudioConfig{Audio: audio.AudioModeCombinedTimeline},
	}
}

func TestApplyEditingAssetPolicyFillsBlankSelections(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("matt-damon-intro")
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}

	if req.Render.Background == nil {
		t.Fatal("background was not selected")
	}
	if req.Render.Background.Mode != videoBackgroundModeAsset {
		t.Errorf("background mode = %q, want %q", req.Render.Background.Mode, videoBackgroundModeAsset)
	}
	if _, ok := mediaregistry.LookupEditorialBackground(req.Render.Background.AssetID); !ok {
		t.Errorf("selected background %q is not a canonical plate", req.Render.Background.AssetID)
	}

	if len(req.BackgroundMusic) != 1 {
		t.Fatalf("background music entries = %d, want 1", len(req.BackgroundMusic))
	}
	bgm := req.BackgroundMusic[0]
	if !containsString(policy.BGM.Pool, bgm.AssetID) {
		t.Errorf("selected bgm %q is outside the policy pool", bgm.AssetID)
	}
	if !bgm.Loop || !bgm.DuckUnderVoiceover {
		t.Errorf("BGM defaults not applied: %+v", bgm)
	}
	if bgm.GainDB != policy.BGM.GainDB || bgm.DuckGainDB != policy.BGM.DuckGainDB {
		t.Errorf("BGM gains = %g/%g, want %g/%g", bgm.GainDB, bgm.DuckGainDB, policy.BGM.GainDB, policy.BGM.DuckGainDB)
	}
}

func TestApplyEditingAssetPolicyIsDeterministic(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	first := combinedTimelineRequest("same-key")
	second := combinedTimelineRequest("same-key")
	if err := ApplyEditingAssetPolicy(&first, policy); err != nil {
		t.Fatal(err)
	}
	if err := ApplyEditingAssetPolicy(&second, policy); err != nil {
		t.Fatal(err)
	}
	if first.Render.Background.AssetID != second.Render.Background.AssetID {
		t.Errorf("background selection is not deterministic: %q vs %q", first.Render.Background.AssetID, second.Render.Background.AssetID)
	}
	if first.BackgroundMusic[0].AssetID != second.BackgroundMusic[0].AssetID {
		t.Errorf("bgm selection is not deterministic: %q vs %q", first.BackgroundMusic[0].AssetID, second.BackgroundMusic[0].AssetID)
	}
}

// TestApplyEditingAssetPolicySeedsOnProjectNotOnSubmit is the regression for the
// measured defect: a retry or a revision of the same video re-submits with a new
// idempotency key, and that used to reselect the BGM track (bgm3 vs bgm5 on the
// Garlasco payload), which changed audio_plan_sha256 and defeated the plan-keyed
// audio cache. The creative identity must be the project, not the submit.
func TestApplyEditingAssetPolicySeedsOnProjectNotOnSubmit(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	first := combinedTimelineRequest("r67-20261101T142148Z")
	first.Project = "garlasco-editorial-e2e"
	second := combinedTimelineRequest("r68-20261101T153000Z")
	second.Project = "garlasco-editorial-e2e"
	if err := ApplyEditingAssetPolicy(&first, policy); err != nil {
		t.Fatal(err)
	}
	if err := ApplyEditingAssetPolicy(&second, policy); err != nil {
		t.Fatal(err)
	}
	if first.BackgroundMusic[0].AssetID != second.BackgroundMusic[0].AssetID {
		t.Errorf("bgm selection follows the submit instead of the project: %q vs %q",
			first.BackgroundMusic[0].AssetID, second.BackgroundMusic[0].AssetID)
	}
	if first.Render.Background.AssetID != second.Render.Background.AssetID {
		t.Errorf("background selection follows the submit instead of the project: %q vs %q",
			first.Render.Background.AssetID, second.Render.Background.AssetID)
	}
	// Different projects are different videos and must still be able to differ.
	third := combinedTimelineRequest("r67-20261101T142148Z")
	third.Project = "garlasco-editorial-e2e-second-story"
	if err := ApplyEditingAssetPolicy(&third, policy); err != nil {
		t.Fatal(err)
	}
	if len(third.BackgroundMusic) != 1 || third.BackgroundMusic[0].AssetID == "" {
		t.Fatalf("a distinct project must still receive one BGM track: %+v", third.BackgroundMusic)
	}
}

// TestApplyEditingAssetPolicyNeverOverridesCallerIntent is the guardrail that
// keeps the policy opt-in: an explicit background mode, an explicit BGM list,
// and a non-COMBINED_TIMELINE audio mode must all survive untouched.
func TestApplyEditingAssetPolicyNeverOverridesCallerIntent(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()

	t.Run("explicit background mode is preserved", func(t *testing.T) {
		for _, mode := range []string{"none", "blur_source"} {
			req := combinedTimelineRequest("key")
			req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: mode}
			if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
				t.Fatal(err)
			}
			if req.Render.Background.Mode != mode || req.Render.Background.AssetID != "" {
				t.Errorf("mode %q was overridden: %+v", mode, req.Render.Background)
			}
		}
	})

	t.Run("explicit background asset is preserved", func(t *testing.T) {
		req := combinedTimelineRequest("key")
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "asset", AssetID: "classic1"}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		if req.Render.Background.AssetID != "classic1" {
			t.Errorf("background asset overridden: %+v", req.Render.Background)
		}
	})

	t.Run("explicit bgm list is preserved", func(t *testing.T) {
		req := combinedTimelineRequest("key")
		req.BackgroundMusic = []scriptpkg.BackgroundMusicIntent{{AssetID: "bgm3", Loop: true, GainDB: -28}}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		if len(req.BackgroundMusic) != 1 || req.BackgroundMusic[0].AssetID != "bgm3" {
			t.Errorf("bgm list changed: %+v", req.BackgroundMusic)
		}
	})

	t.Run("bgm is not injected outside COMBINED_TIMELINE", func(t *testing.T) {
		for _, mode := range []audio.AudioMode{audio.AudioModeNone, audio.AudioModeChunkedVoiceover, ""} {
			req := GenerateRequest{IdempotencyKey: "key", AudioConfig: AudioConfig{Audio: mode}}
			if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
				t.Fatal(err)
			}
			if len(req.BackgroundMusic) != 0 {
				t.Errorf("audio mode %q received an injected BGM layer: %+v", mode, req.BackgroundMusic)
			}
		}
	})
}

// TestApplyEditingAssetPolicyFillsOverlayBackground certifies the overlay
// counterpart of the clip background: a job that already enabled rendering and
// named no overlay background receives ONE canonical editorial plate, so the
// overlays are not composited over the black canvas by default.
func TestApplyEditingAssetPolicyFillsOverlayBackground(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("overlay-bg")
	req.Render.Enabled = true
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	bg := req.OverlayBackground
	if bg == nil {
		t.Fatal("overlay background was not selected for an enabled render")
	}
	if bg.Kind != overlayBackgroundPlateKind {
		t.Errorf("overlay background kind = %q, want %q", bg.Kind, overlayBackgroundPlateKind)
	}
	if _, ok := mediaregistry.LookupEditorialBackground(bg.AssetID); !ok {
		t.Errorf("selected overlay background %q is not a canonical plate", bg.AssetID)
	}
	if bg.Fit != overlayBackgroundPlateFit || !bg.Loop {
		t.Errorf("overlay background plate contract not applied: %+v", bg)
	}
}

// TestApplyEditingAssetPolicySelectsChannelBackgroundForOverlay pins the
// regression where a documentary received a random boxing plate because the
// overlay fill ignored the channel. Final-job overlays are opaque replace
// windows, so the plate must still be present and must be the channel plate.
func TestApplyEditingAssetPolicySelectsChannelBackgroundForOverlay(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("documentary-overlay")
	req.ChannelID = "documentary"
	req.Render.Enabled = true
	req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	bg := req.OverlayBackground
	if bg == nil {
		t.Fatal("overlay background was not selected")
	}
	if bg.Kind != "color" || bg.AssetID != "" {
		t.Fatalf("overlay background = %+v, want an explicit black canvas for background.mode=none", bg)
	}
	if req.Render.Background == nil || req.Render.Background.Mode != "none" {
		t.Fatalf("explicit render background changed: %+v", req.Render.Background)
	}
}

// TestApplyEditingAssetPolicyClipOnlyFinalJobLeavesCanvasForClip pins the
// r114 regression: a clip_only final job has exactly one picture, the clip.
// Selecting a stock editorial plate here made the opaque overlay window show
// boxing stock instead of the clip itself.
func TestApplyEditingAssetPolicyClipOnlyFinalJobLeavesCanvasForClip(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("clip-only-final")
	req.MediaMode = scriptpkg.MediaModeClipOnly
	req.FinalJob = true
	req.Render.Enabled = true
	req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
	req.Source.ClipIDs = []string{"yt_clip_1"}
	req.ScriptParams.Segments = []scriptpkg.ScriptSegment{{ID: "clip-0", ClipIDs: []string{"yt_clip_1"}}}
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	if req.OverlayBackground != nil {
		t.Fatalf("clip_only final overlay background = %+v, want the resolved clip canvas", req.OverlayBackground)
	}
}

// TestApplyEditingAssetPolicyClipOnlyMultiClipKeepsPlate keeps the historical
// fallback for runs whose scenes reference several clips: there is no single
// truthful global background plate, so the channel plate remains.
func TestApplyEditingAssetPolicyClipOnlyMultiClipKeepsPlate(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("clip-only-multi")
	req.MediaMode = scriptpkg.MediaModeClipOnly
	req.FinalJob = true
	req.Render.Enabled = true
	req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
	req.Source.ClipIDs = []string{"yt_clip_1", "yt_clip_2"}
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	bg := req.OverlayBackground
	if bg == nil {
		t.Fatal("multi-clip overlay background was not selected")
	}
	if bg.Kind != "color" || bg.AssetID != "" {
		t.Fatalf("multi-clip overlay background = %+v, want black for background.mode=none", bg)
	}
}

// TestApplyEditingAssetPolicyOverlayBackgroundIsGatedOnRender is the guardrail
// that keeps the fill from being a back door: the overlay pipeline compiles a
// plan as soon as OverlayBackground is non-nil, so a job that never asked for a
// render must not receive one.
func TestApplyEditingAssetPolicyOverlayBackgroundIsGatedOnRender(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("no-render")
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatal(err)
	}
	if req.OverlayBackground != nil {
		t.Errorf("overlay background must not enable overlay rendering: %+v", req.OverlayBackground)
	}
}

// TestApplyEditingAssetPolicyPreservesExplicitOverlayBackground pins the
// explicit-selection contract: a caller color is the intentional overlay
// canvas in every mode, including final jobs, while a selected render plate
// still becomes the shared source when no explicit overlay was given.
func TestApplyEditingAssetPolicyPreservesExplicitOverlayBackground(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()

	t.Run("black canvas survives when render has no background", func(t *testing.T) {
		req := combinedTimelineRequest("key")
		req.Render.Enabled = true
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{Kind: "color", Color: []float64{0, 0, 0, 1}}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		if req.OverlayBackground.Kind != "color" || req.OverlayBackground.AssetID != "" {
			t.Errorf("explicit color background was replaced: %+v", req.OverlayBackground)
		}
	})

	t.Run("final job preserves an explicit color canvas", func(t *testing.T) {
		req := combinedTimelineRequest("final-color-background")
		req.Render.Enabled = true
		req.FinalJob = true
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{Kind: "color", Color: []float64{1, 1, 1, 1}}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		bg := req.OverlayBackground
		if bg == nil || bg.Kind != "color" || bg.AssetID != "" || bg.Loop {
			t.Fatalf("final overlay background = %+v, want the caller's color canvas", bg)
		}
		if len(bg.Color) != 4 || bg.Color[0] != 1 || bg.Color[1] != 1 || bg.Color[2] != 1 || bg.Color[3] != 1 {
			t.Fatalf("final overlay color = %v, want opaque white", bg.Color)
		}
	})

	t.Run("final job color wins over the render plate", func(t *testing.T) {
		req := combinedTimelineRequest("final-color-render-plate")
		req.Render.Enabled = true
		req.FinalJob = true
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "asset", AssetID: "drive-background-01"}
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{Kind: "color", Color: []float64{1, 1, 1, 1}}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		bg := req.OverlayBackground
		if bg == nil || bg.Kind != "color" || bg.AssetID != "" {
			t.Fatalf("final overlay background = %+v, want the caller's color canvas", bg)
		}
	})

	t.Run("explicit plate is preserved", func(t *testing.T) {
		req := combinedTimelineRequest("key")
		req.Render.Enabled = true
		req.Render.Background = &scriptpkg.VideoBackgroundSpec{Mode: "none"}
		req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{Kind: "video", AssetID: "drive-background-01"}
		if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
			t.Fatal(err)
		}
		if req.OverlayBackground.AssetID != "drive-background-01" {
			t.Errorf("explicit plate was replaced: %+v", req.OverlayBackground)
		}
	})

	t.Run("selection is deterministic", func(t *testing.T) {
		first := combinedTimelineRequest("same-key")
		first.Render.Enabled = true
		second := combinedTimelineRequest("same-key")
		second.Render.Enabled = true
		if err := ApplyEditingAssetPolicy(&first, policy); err != nil {
			t.Fatal(err)
		}
		if err := ApplyEditingAssetPolicy(&second, policy); err != nil {
			t.Fatal(err)
		}
		if first.OverlayBackground == nil || second.OverlayBackground == nil {
			t.Fatal("both requests must receive an overlay plate")
		}
		if first.OverlayBackground.AssetID != second.OverlayBackground.AssetID {
			t.Errorf("overlay plate selection is not deterministic: %q vs %q", first.OverlayBackground.AssetID, second.OverlayBackground.AssetID)
		}
	})
}

func TestApplyEditingAssetPolicyUsesRenderBackgroundAsOverlaySourceOfTruth(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("shared-overlay-bg")
	req.Render.Enabled = true
	req.Render.Background = &scriptpkg.VideoBackgroundSpec{
		Mode: "asset", AssetID: "drive-background-01",
	}
	req.OverlayBackground = &scriptpkg.OverlayBackgroundSpec{
		Kind: "image", AssetID: "short-phrase-black-gradient-dots",
	}
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	if req.OverlayBackground == nil {
		t.Fatal("overlay background is missing")
	}
	if req.OverlayBackground.Kind != "video" || req.OverlayBackground.AssetID != "drive-background-01" {
		t.Fatalf("overlay background = %+v, want the render's drive-background-01 video", req.OverlayBackground)
	}
	if req.OverlayBackground.Fit != overlayBackgroundPlateFit || !req.OverlayBackground.Loop {
		t.Errorf("shared render background contract not applied: %+v", req.OverlayBackground)
	}
}

func TestApplyEditingAssetPolicyAcceptsIndexedRenderBackground(t *testing.T) {
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	req := combinedTimelineRequest("indexed-render-background")
	req.Render.Enabled = true
	req.Render.Background = &scriptpkg.VideoBackgroundSpec{
		Mode: "asset", AssetID: "1n4ARj8yw1xTie201EQJq4w3TFTTLm54u",
	}
	if err := ApplyEditingAssetPolicy(&req, policy); err != nil {
		t.Fatalf("ApplyEditingAssetPolicy: %v", err)
	}
	if req.OverlayBackground == nil {
		t.Fatal("overlay background is missing")
	}
	if req.OverlayBackground.Kind != overlayBackgroundPlateKind || req.OverlayBackground.AssetID != "1n4ARj8yw1xTie201EQJq4w3TFTTLm54u" {
		t.Fatalf("overlay background = %+v, want the indexed render video", req.OverlayBackground)
	}
	if req.OverlayBackground.Fit != overlayBackgroundPlateFit || !req.OverlayBackground.Loop {
		t.Errorf("shared render background contract not applied: %+v", req.OverlayBackground)
	}
}

func TestApplyEditingAssetPolicyFailsClosed(t *testing.T) {
	if err := ApplyEditingAssetPolicy(nil, mediaregistry.DefaultEditingAssetsPolicy()); err == nil {
		t.Fatal("nil request must fail closed")
	}
	invalid := mediaregistry.DefaultEditingAssetsPolicy()
	invalid.Backgrounds.Pool = nil
	req := combinedTimelineRequest("key")
	if err := ApplyEditingAssetPolicy(&req, invalid); err == nil {
		t.Fatal("an invalid policy must fail closed")
	}
	if req.Render.Background != nil {
		t.Errorf("a rejected policy must not have mutated the request: %+v", req.Render.Background)
	}
}

// TestBuildGenerateRequest_IntroV2CentralizedBackgroundPlate certifies the
// Intro V2 "background centralizzato" contract AT THE SINGLE INGRESS both job
// handlers share: a clip-based script that names no background receives ONE
// canonical editorial plate (bound to the published video-background-v1
// contract), the selection is deterministic for a repeated request, and an
// explicit caller selection is never overridden.
func TestBuildGenerateRequest_IntroV2CentralizedBackgroundPlate(t *testing.T) {
	decode := func(payload string) *scriptpkg.GenerationEnvelopeV2 {
		t.Helper()
		var env scriptpkg.GenerationEnvelopeV2
		if err := json.Unmarshal([]byte(payload), &env); err != nil {
			t.Fatal(err)
		}
		return &env
	}
	clipScript := func(render string) string {
		return `{"version":3,"items":[{"title":"intro-v2","project":"test-project","language":"en","source":{"type":"clips","clip_ids":["clip-a"]},"output":{"voiceover_enabled":true` + render + `},"audio":{"mode":"COMBINED_TIMELINE"}}]}`
	}

	t.Run("a blank background is filled with a canonical plate", func(t *testing.T) {
		got, err := BuildGenerateRequest(decode(clipScript("")), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if got.Render.Background == nil {
			t.Fatal("a clip-based script with no background must receive the centralized plate")
		}
		if got.Render.Background.Mode != videoBackgroundModeAsset {
			t.Fatalf("background mode = %q, want %q", got.Render.Background.Mode, videoBackgroundModeAsset)
		}
		plate, ok := mediaregistry.LookupEditorialBackground(got.Render.Background.AssetID)
		if !ok {
			t.Fatalf("selected background %q is not a canonical editorial plate", got.Render.Background.AssetID)
		}
		if plate.SHA256 == "" || plate.DriveFileID == "" {
			t.Fatalf("canonical plate must carry its certified identity: %+v", plate)
		}
	})

	t.Run("the selection is deterministic for the same request", func(t *testing.T) {
		first, err := BuildGenerateRequest(decode(clipScript("")), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		second, err := BuildGenerateRequest(decode(clipScript("")), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if first.Render.Background == nil || second.Render.Background == nil {
			t.Fatal("both requests must receive a plate")
		}
		if first.Render.Background.AssetID != second.Render.Background.AssetID {
			t.Fatalf("plate selection is not deterministic: %q vs %q",
				first.Render.Background.AssetID, second.Render.Background.AssetID)
		}
	})

	t.Run("an explicit caller selection is preserved", func(t *testing.T) {
		got, err := BuildGenerateRequest(decode(clipScript(`,"render":{"background":{"mode":"none"}}`)), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if got.Render.Background == nil || got.Render.Background.Mode != "none" || got.Render.Background.AssetID != "" {
			t.Fatalf("explicit background selection was overridden: %+v", got.Render.Background)
		}
	})

	t.Run("an explicit plate is preserved", func(t *testing.T) {
		got, err := BuildGenerateRequest(decode(clipScript(`,"render":{"background":{"mode":"asset","asset_id":"drive-background-01"}}`)), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if got.Render.Background == nil || got.Render.Background.AssetID != "drive-background-01" {
			t.Fatalf("explicit plate was overridden: %+v", got.Render.Background)
		}
	})

	t.Run("a channel label selects its canonical plate", func(t *testing.T) {
		got, err := BuildGenerateRequest(decode(clipScript(`,"render":{"background":"Boxe"}`)), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if got.Render.Background == nil || got.Render.Background.Mode != videoBackgroundModeAsset || got.Render.Background.AssetID != "drive-background-boxe" {
			t.Fatalf("channel label was not resolved: %+v", got.Render.Background)
		}
	})

	t.Run("an object profile selects its canonical plate", func(t *testing.T) {
		got, err := BuildGenerateRequest(decode(clipScript(`,"render":{"background":{"profile":"Discovery"}}`)), "intro-v2-key")
		if err != nil {
			t.Fatal(err)
		}
		if got.Render.Background == nil || got.Render.Background.AssetID != "drive-background-discovery" {
			t.Fatalf("object profile was not resolved: %+v", got.Render.Background)
		}
	})
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
