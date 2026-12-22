package localization

import (
	"strings"
	"testing"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// basePlan returns a fully-populated LocalizedClipPlan whose Fingerprint
// field is left empty (the output, not an input).
func basePlan() LocalizedClipPlan {
	return LocalizedClipPlan{
		Version:           LocalizedClipPlanVersion,
		JobID:             "job-1",
		SceneID:           "scene-1",
		ClipID:            "clip-1",
		SourceAssetID:     "source-asset-1",
		SourceSHA256:      "source-sha",
		SourceLanguage:    "en",
		TargetLanguage:    "es",
		TranscriptTrackID: 101,
		TranscriptSHA256:  "transcript-sha",
		SubtitleTrackID:   202,
		SubtitleSHA256:    "subtitle-sha",
		SubtitleStyleHash: "style-sha",
		DurationMS:        8432,
		OutputProfileHash: "profile-sha",
		RendererVersion:   "renderer-v1",
		Priority:          1,
	}
}

func TestFingerprintFrameGateIgnoresPlacementIdentity(t *testing.T) {
	base := basePlan()
	base.FrameGateReceipt = &framegate.Receipt{Version: framegate.ReceiptVersion, Gate: "gate2", PlanRevision: "run-a:scene-a", PlanSHA256: strings.Repeat("a", 64), Scenes: []framegate.SceneReceipt{{SceneID: "scene-a", ClipID: "clip-1", SourceSHA256: strings.Repeat("c", 64), SourceInMS: 0, SourceOutMS: 10000, StartFrame: 0, EndFrame: 240, RequestedFrames: 240, FPSNum: 24, FPSDen: 1, CertificateMS: 10000}}}
	changed := base
	receipt := *base.FrameGateReceipt
	receipt.PlanRevision = "run-b:scene-b"
	receipt.PlanSHA256 = strings.Repeat("b", 64)
	receipt.Scenes = append([]framegate.SceneReceipt(nil), receipt.Scenes...)
	receipt.Scenes[0].SceneID = "scene-b"
	changed.FrameGateReceipt = &receipt
	if Fingerprint(base) != Fingerprint(changed) {
		t.Fatal("equivalent certified source windows must share the render fingerprint")
	}
	receipt.Scenes[0].SourceSHA256 = strings.Repeat("d", 64)
	if Fingerprint(base) == Fingerprint(changed) {
		t.Fatal("a different certified source must invalidate the render fingerprint")
	}
	receipt.Scenes[0].SourceSHA256 = strings.Repeat("c", 64)
	receipt.Scenes[0].EndFrame++
	if Fingerprint(base) == Fingerprint(changed) {
		t.Fatal("a different certified frame window must invalidate the render fingerprint")
	}
}

// TestFingerprint_CertificateMSIsPhysicalDuration documents the VS-01
// decision: CertificateMS is cert.DurationMS (framegate.go:321), i.e. the
// certified PHYSICAL duration of the source window, not a certification
// timestamp. A different value bounds a different number of frames and must
// therefore keep changing the artifact identity.
func TestFingerprint_CertificateMSIsPhysicalDuration(t *testing.T) {
	base := basePlan()
	base.FrameGateReceipt = &framegate.Receipt{
		Version: framegate.ReceiptVersion, Gate: "gate2",
		PlanRevision: "run-a:scene-a",
		Scenes: []framegate.SceneReceipt{{SceneID: "scene-a", ClipID: "clip-1", SourceSHA256: strings.Repeat("c", 64),
			SourceInMS: 0, SourceOutMS: 10000, StartFrame: 0, EndFrame: 240,
			RequestedFrames: 240, FPSNum: 24, FPSDen: 1, CertificateMS: 10000}},
	}
	changed := base
	receipt := *base.FrameGateReceipt
	receipt.Scenes = append([]framegate.SceneReceipt(nil), receipt.Scenes...)
	receipt.Scenes[0].CertificateMS = 9998 // two frames shorter
	changed.FrameGateReceipt = &receipt
	if Fingerprint(base) == Fingerprint(changed) {
		t.Fatal("certified physical duration is render content and must change the fingerprint")
	}
}

// TestFingerprint_RunAndSceneIdentityAreNotContent pins the VS-01 split:
// run/scene identity belongs to certification, never to the rendered bytes.
func TestFingerprint_RunAndSceneIdentityAreNotContent(t *testing.T) {
	a := basePlan()
	b := basePlan()
	a.JobID, a.SceneID = "job-a", "scene-a"
	b.JobID, b.SceneID = "job-b", "scene-b"
	a.FrameGateReceipt = &framegate.Receipt{Version: framegate.ReceiptVersion, Gate: "gate2", PlanRevision: "run-a:scene-a",
		Scenes: []framegate.SceneReceipt{{SceneID: "scene-a", SourceSHA256: strings.Repeat("c", 64), SourceInMS: 0,
			SourceOutMS: 10000, StartFrame: 0, EndFrame: 240, CertificateMS: 10000}}}
	b.FrameGateReceipt = &framegate.Receipt{Version: framegate.ReceiptVersion, Gate: "gate2", PlanRevision: "run-b:scene-b",
		Scenes: []framegate.SceneReceipt{{SceneID: "scene-b", SourceSHA256: strings.Repeat("c", 64), SourceInMS: 0,
			SourceOutMS: 10000, StartFrame: 0, EndFrame: 240, CertificateMS: 10000}}}
	if Fingerprint(a) != Fingerprint(b) {
		t.Fatal("RunID/SceneID/PlanRevision must not change the visual artifact identity")
	}
}

// TestFingerprint_Deterministic verifies the digest is a stable 64-hex
// SHA-256 for identical inputs.
func TestFingerprint_Deterministic(t *testing.T) {
	p := basePlan()
	a := Fingerprint(p)
	b := Fingerprint(p)
	if a != b {
		t.Fatalf("fingerprint must be deterministic: %q vs %q", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("fingerprint must be 64 hex chars, got %d (%q)", len(a), a)
	}
	for _, c := range a {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			t.Fatalf("fingerprint must be lowercase hex, got %q", a)
		}
	}
}

// TestFingerprint_EachRenderFactChangesDigest verifies every one of the
// eight canonical inputs is folded into the digest.
func TestFingerprint_EachRenderFactChangesDigest(t *testing.T) {
	base := basePlan()
	ref := Fingerprint(base)

	cases := []struct {
		name   string
		mutate func(*LocalizedClipPlan)
	}{
		{"source_sha256", func(p *LocalizedClipPlan) { p.SourceSHA256 = "other-source-sha" }},
		{"transcript_sha256", func(p *LocalizedClipPlan) { p.TranscriptSHA256 = "other-transcript-sha" }},
		{"subtitle_sha256", func(p *LocalizedClipPlan) { p.SubtitleSHA256 = "other-subtitle-sha" }},
		{"subtitle_burn_disabled", func(p *LocalizedClipPlan) { p.DisableSubtitleBurn = true }},
		{"target_language", func(p *LocalizedClipPlan) { p.TargetLanguage = "it" }},
		{"subtitle_style_hash", func(p *LocalizedClipPlan) { p.SubtitleStyleHash = "other-style-sha" }},
		{"output_profile_hash", func(p *LocalizedClipPlan) { p.OutputProfileHash = "other-profile-sha" }},
		{"renderer_version", func(p *LocalizedClipPlan) { p.RendererVersion = "renderer-v2" }},
		{"contract_version", func(p *LocalizedClipPlan) { p.Version = "localized-clip-plan.v2" }},
		{"background_mode", func(p *LocalizedClipPlan) { p.BackgroundMode = "blur_source" }},
		{"background_asset", func(p *LocalizedClipPlan) {
			p.BackgroundMode = "asset"
			p.Background = &cliprender.MaterializedAsset{AssetID: "asset-bg", LocalPath: "/x.mp4", SHA256: strings.Repeat("f", 64)}
		}},
		{"subtitle_style", func(p *LocalizedClipPlan) {
			p.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{Color: "#FFFFFF", FontSizePX: 54}
		}},
		{"subtitle_stroke", func(p *LocalizedClipPlan) {
			p.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{
				Color: "#FFFFFF", FontSizePX: 54,
				Stroke: &scriptpkg.VideoStrokeSpec{Color: "#000000", Width: 2},
			}
		}},
		{"watermark_style", func(p *LocalizedClipPlan) {
			p.Watermark = &cliprender.MaterializedAsset{AssetID: "asset-wm", LocalPath: "/x.png", SHA256: strings.Repeat("e", 64)}
			p.WatermarkSpec = &cliprender.WatermarkSpec{Enabled: true, AssetID: "asset-wm", Position: "top_right", Opacity: 0.9, MarginPX: 24,
				Style: &scriptpkg.VideoVisualStyleSpec{WidthPX: 180, Shadow: &scriptpkg.VideoShadowSpec{Opacity: 0.55, BlurPX: 14, OffsetY: 8}}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			tc.mutate(&p)
			if got := Fingerprint(p); got == ref {
				t.Fatalf("changing %s must change the fingerprint (both %q)", tc.name, got)
			}
		})
	}
}

// TestFingerprint_StyleDeltaChangesDigest verifies fine-grained style deltas
// (a shadow offset, a transition duration, a color) are each folded into the
// digest — a cached render with a different style must never be reused.
func TestFingerprint_StyleDeltaChangesDigest(t *testing.T) {
	styled := basePlan()
	styled.Watermark = &cliprender.MaterializedAsset{AssetID: "asset-wm", LocalPath: "/x.png", SHA256: strings.Repeat("e", 64)}
	styled.WatermarkSpec = &cliprender.WatermarkSpec{Enabled: true, AssetID: "asset-wm", Position: "top_right", Opacity: 0.9, MarginPX: 24,
		Style: &scriptpkg.VideoVisualStyleSpec{
			WidthPX: 180,
			Shadow:  &scriptpkg.VideoShadowSpec{Color: "#000000", Opacity: 0.55, BlurPX: 14, OffsetY: 8},
		}}
	styled.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{
		Color:      "#FFFFFF",
		FontSizePX: 54,
		Shadow:     &scriptpkg.VideoShadowSpec{Opacity: 0.7, BlurPX: 10, OffsetY: 5},
	}
	styled.BackgroundMode = "blur_source"
	ref := Fingerprint(styled)

	cases := []struct {
		name   string
		mutate func(*LocalizedClipPlan)
	}{
		{"subtitle stroke width", func(p *LocalizedClipPlan) {
			p.SubtitlesStyle.Stroke = &scriptpkg.VideoStrokeSpec{Color: "#000000", Width: 2}
		}},
		{"watermark shadow offset", func(p *LocalizedClipPlan) { p.WatermarkSpec.Style.Shadow.OffsetY = 9 }},
		{"watermark shadow color", func(p *LocalizedClipPlan) { p.WatermarkSpec.Style.Shadow.Color = "#FF0000" }},
		{"watermark transition added", func(p *LocalizedClipPlan) {
			p.WatermarkSpec.Style.TransitionIn = &scriptpkg.VideoTransitionSpec{Preset: "fade_in", DurationMS: 250}
		}},
		{"subtitle color", func(p *LocalizedClipPlan) { p.SubtitlesStyle.Color = "#FF0000" }},
		{"subtitle shadow blur", func(p *LocalizedClipPlan) { p.SubtitlesStyle.Shadow.BlurPX = 12 }},
		{"background mode", func(p *LocalizedClipPlan) { p.BackgroundMode = "asset" }},
		// The blurred-plate treatment changes the rendered pixels, so a changed
		// blur radius or zoom must never reuse the previous clip bytes.
		{"background blur", func(p *LocalizedClipPlan) { p.BackgroundBlurPX = 28 }},
		{"background zoom", func(p *LocalizedClipPlan) { p.BackgroundZoom = 1.1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := styled
			tc.mutate(&p)
			if got := Fingerprint(p); got == ref {
				t.Fatalf("changing %s must change the fingerprint (both %q)", tc.name, got)
			}
		})
	}
}

// TestFingerprint_IgnoresIdentityAndEditorialFields verifies non-render
// metadata (identity, source language label, track IDs, priority) never changes
// the digest. Duration is NOT in this set: it decides how much of the source
// plays, so it is render content (see the duration test below).
func TestFingerprint_IgnoresIdentityAndEditorialFields(t *testing.T) {
	base := basePlan()
	ref := Fingerprint(base)

	mut := base
	mut.JobID = "job-other"
	mut.SceneID = "scene-other"
	mut.ClipID = "clip-other"
	mut.SourceAssetID = "source-asset-other"
	mut.SourceLanguage = "fr"
	mut.TranscriptTrackID = 999
	mut.SubtitleTrackID = 998
	mut.Priority = 99

	if got := Fingerprint(mut); got != ref {
		t.Fatalf("identity/editorial fields must not change the fingerprint:\n got %q\nwant %q", got, ref)
	}
}

// TestFingerprint_SubtitlePlateChangesDigest pins the plate fix of
// 2026-12-13: the rounded plate behind a text run is render content. Changing
// only the plate used to leave the digest untouched, so a plate-only edit
// reused the previous clip bytes and the payload's new plate never appeared.
func TestFingerprint_SubtitlePlateChangesDigest(t *testing.T) {
	plate := func(color string, opacity, radius float64, padding []float64) *scriptpkg.VideoTextBackgroundSpec {
		return &scriptpkg.VideoTextBackgroundSpec{
			Color: color, Opacity: &opacity, Radius: &radius, Padding: padding,
		}
	}
	base := basePlan()
	base.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{
		Color: "#FFFFFF", FontSizePX: 54,
		Background: plate("#C81E1E", 0.5, 14, []float64{18, 10}),
	}
	ref := Fingerprint(base)

	cases := []struct {
		name   string
		mutate func(*scriptpkg.VideoTextBackgroundSpec)
	}{
		{"plate color", func(b *scriptpkg.VideoTextBackgroundSpec) { b.Color = "#000000" }},
		{"plate strength", func(b *scriptpkg.VideoTextBackgroundSpec) { *b.Opacity = 0.65 }},
		{"plate radius", func(b *scriptpkg.VideoTextBackgroundSpec) { *b.Radius = 4 }},
		{"plate padding", func(b *scriptpkg.VideoTextBackgroundSpec) { b.Padding = []float64{8, 4} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			style := *base.SubtitlesStyle
			background := *base.SubtitlesStyle.Background
			opacity, radius := *background.Opacity, *background.Radius
			background.Opacity, background.Radius = &opacity, &radius
			style.Background = &background
			p.SubtitlesStyle = &style
			tc.mutate(p.SubtitlesStyle.Background)
			if got := Fingerprint(p); got == ref {
				t.Fatalf("changing %s must change the fingerprint (both %q)", tc.name, got)
			}
		})
	}

	// Removing the plate entirely is also a different render.
	p := base
	style := *base.SubtitlesStyle
	style.Background = nil
	p.SubtitlesStyle = &style
	if got := Fingerprint(p); got == ref {
		t.Fatalf("removing the subtitle plate must change the fingerprint (both %q)", got)
	}

	// A plate-free plan appends no plate part, so its digest is unchanged by
	// the projection and no existing plate-free cache entry is invalidated.
	plain := basePlan()
	plain.SubtitlesStyle = &scriptpkg.VideoVisualStyleSpec{Color: "#FFFFFF", FontSizePX: 54}
	if Fingerprint(plain) == ref {
		t.Fatal("a plate and no plate must not share one fingerprint")
	}
}

// TestFingerprint_ChangesWithDuration pins Ticket 02's cache identity: a
// narration-bounded window and a full-length render of the same source must
// never share a fingerprint (and therefore a plan revision / cached artifact).
func TestFingerprint_ChangesWithDuration(t *testing.T) {
	full := basePlan()
	full.DurationMS = 50_000
	bounded := full
	bounded.DurationMS = 8_000
	if Fingerprint(full) == Fingerprint(bounded) {
		t.Fatal("a bounded render window must not share the full-length fingerprint")
	}
}

// TestFingerprint_FieldIsNotAnInput verifies the stored Fingerprint field
// does not feed back into the computation (idempotent, drift-free).
func TestFingerprint_FieldIsNotAnInput(t *testing.T) {
	base := basePlan()
	ref := Fingerprint(base)

	mut := base
	mut.Fingerprint = ref
	if got := Fingerprint(mut); got != ref {
		t.Fatalf("stored fingerprint must not affect the digest: got %q want %q", got, ref)
	}
}

// TestFingerprint_OverlayRenderJobIDIsNotContent pins Ticket 04 (2026-12-16):
// RenderJobID is queue/episode identity and must not change the fingerprint.
// The same clip with the same overlay content in two different episodes must
// be a cache hit (675 duplicate re-renders of 338 yt_ clips were measured).
func TestFingerprint_OverlayRenderJobIDIsNotContent(t *testing.T) {
	overlay := func(renderJobID string) cliprender.OverlayRefSpec {
		return cliprender.OverlayRefSpec{
			RenderJobID:        renderJobID,
			PlanFingerprint:    "overlay-fp-1",
			RenderKey:          strings.Repeat("a", 64),
			SourceVideoAssetID: "source-asset-1",
			StartUS:            0,
			EndUS:              5_000_000,
		}
	}
	episodeA := basePlan()
	episodeA.Overlays = []cliprender.OverlayRefSpec{overlay("overlay-v7:episode-07")}
	episodeB := basePlan()
	episodeB.Overlays = []cliprender.OverlayRefSpec{overlay("overlay-v7:episode-05")}
	// Episode-level render identity differs; everything else is identical.
	episodeA.JobID = "job-07"
	episodeB.JobID = "job-05"
	episodeA.SceneID = "scene-07"
	episodeB.SceneID = "scene-05"
	if Fingerprint(episodeA) != Fingerprint(episodeB) {
		t.Fatalf("RenderJobID/JobID must not change the fingerprint: %q vs %q", Fingerprint(episodeA), Fingerprint(episodeB))
	}
}

// TestFingerprint_OverlayContentChangesDigest pins that every overlay content
// field still changes the digest.
func TestFingerprint_OverlayContentChangesDigest(t *testing.T) {
	base := basePlan()
	base.Overlays = []cliprender.OverlayRefSpec{{
		RenderJobID:        "overlay-job-1",
		PlanFingerprint:    "overlay-fp-1",
		RenderKey:          strings.Repeat("a", 64),
		SourceVideoAssetID: "source-asset-1",
		StartUS:            0,
		EndUS:              5_000_000,
	}}
	ref := Fingerprint(base)
	cases := []struct {
		name   string
		mutate func(*cliprender.OverlayRefSpec)
	}{
		{"plan_fingerprint", func(o *cliprender.OverlayRefSpec) { o.PlanFingerprint = "overlay-fp-2" }},
		{"render_key", func(o *cliprender.OverlayRefSpec) { o.RenderKey = strings.Repeat("b", 64) }},
		{"source_video_asset", func(o *cliprender.OverlayRefSpec) { o.SourceVideoAssetID = "source-asset-2" }},
		{"start_us", func(o *cliprender.OverlayRefSpec) { o.StartUS = 1 }},
		{"end_us", func(o *cliprender.OverlayRefSpec) { o.EndUS = 4_000_000 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			overlays := append([]cliprender.OverlayRefSpec(nil), base.Overlays...)
			tc.mutate(&overlays[0])
			p.Overlays = overlays
			if got := Fingerprint(p); got == ref {
				t.Fatalf("changing overlay.%s must change the fingerprint", tc.name)
			}
		})
	}
}

func TestIsSubtitleSimpleIsRestrictive(t *testing.T) {
	p := basePlan()
	if !IsSubtitleSimple(p) {
		t.Fatal("a plain subtitle-burn plan must be classifiable")
	}
	mutations := map[string]func(*LocalizedClipPlan){
		"effects":         func(p *LocalizedClipPlan) { p.Effects = []cliprender.ClipEffectSpec{{}} },
		"grid":            func(p *LocalizedClipPlan) { p.Grid = &cliprender.ClipGridSpec{} },
		"overlay":         func(p *LocalizedClipPlan) { p.Overlays = []cliprender.OverlayRefSpec{{RenderKey: "x"}} },
		"watermark":       func(p *LocalizedClipPlan) { p.WatermarkSpec = &cliprender.WatermarkSpec{} },
		"background blur": func(p *LocalizedClipPlan) { p.BackgroundMode = "blur_source" },
		"no subtitles":    func(p *LocalizedClipPlan) { p.DisableSubtitleBurn = true },
		"no profile":      func(p *LocalizedClipPlan) { p.OutputProfileHash = "" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			m := basePlan()
			mutate(&m)
			if IsSubtitleSimple(m) {
				t.Fatalf("%s must keep the general render path", name)
			}
		})
	}
}
