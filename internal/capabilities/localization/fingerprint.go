package localization

// fingerprint.go owns the canonical LocalizedClipPlan fingerprint — the
// deterministic identity of "create THIS clip in THIS language". It is the
// SINGLE function that computes the digest (godlike/06 SSOT): the runner, the
// renderer and the Drive uploader all consume the value stored on
// plan.Fingerprint and MUST NOT re-derive their own variant.
//
// The digest folds exactly the eight facts that change the rendered bytes
// (the plan's canonical fingerprint contract):
//
//	source_asset_sha256   → SourceSHA256       (which source bytes)
//	transcript_text_hash  → TranscriptSHA256   (which source text/timing)
//	translated_track_hash → SubtitleSHA256     (which translated text)
//	target_language       → TargetLanguage     (which language is burned)
//	subtitle_style_hash   → SubtitleStyleHash  (which ASS style)
//	output_profile_hash   → OutputProfileHash  (which codec/geometry)
//	renderer_version      → RendererVersion    (which renderer behavior)
//	contract_version      → Version            (which plan contract)
//	duration_ms           → DurationMS         (how much of the source plays)
//
// DurationMS is render content, not metadata: a narration-bounded window and a
// full-length render of the same clip composite different bytes and must never
// share a cache identity. It used to be excluded, which would have let the
// 6–8s `contesto-*` window collide with the 48–50s full-length artifact.
//
// Fields that do NOT change the rendered bytes are deliberately excluded:
// JobID, SceneID, ClipID, SourceAssetID, SourceLanguage, the track IDs, and
// Priority are identity/editorial metadata, not render content.
// plan.Fingerprint itself is the output, never an input.
//
// Same inputs → same fingerprint, so a re-run can skip translate/ASS/render/
// upload when nothing changed. Parts are joined with a NUL byte so adjacent
// fields cannot collide ("a|b" + "c" ≠ "a" + "b|c"); the input values are
// already canonical (BCP-47 tag, hex hashes) at the plan boundary.

import (
	"encoding/json"
	"fmt"
	"strings"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Fingerprint returns the canonical deterministic SHA-256 hex digest of the
// plan's render-relevant facts. The plan.Fingerprint field is NOT read — it
// is the value this function produces, so computing the fingerprint never
// depends on a previously-stored fingerprint (idempotent, drift-free).
func Fingerprint(plan LocalizedClipPlan) string {
	parts := []string{
		strings.TrimSpace(plan.SourceSHA256),
		strings.TrimSpace(plan.TranscriptSHA256),
		strings.TrimSpace(plan.SubtitleSHA256),
		strings.TrimSpace(plan.TargetLanguage),
		strings.TrimSpace(plan.SubtitleStyleHash),
		fmt.Sprintf("subtitle-burn-disabled:%t", plan.DisableSubtitleBurn),
		strings.TrimSpace(plan.OutputProfileHash),
		strings.TrimSpace(plan.RendererVersion),
		watermarkFingerprint(plan),
		backgroundFingerprint(plan),
		fmt.Sprintf("foreground-scale:%d", plan.ForegroundScalePercent),
		sourceFrameFingerprint(plan),
		clipEffectsFingerprint(plan),
		subtitleStyleFingerprint(plan),
		overlayFingerprint(plan),
		fmt.Sprintf("duration-ms:%d", plan.DurationMS),
		// Two windows of the same source with the same duration but a
		// different start composite different bytes and must not share a cache
		// identity.
		fmt.Sprintf("source-in-ms:%d", plan.SourceInMS),
		fmt.Sprintf("source-out-ms:%d", plan.SourceOutMS),
		// A video-only final-job render has different bytes (no audio track)
		// from the same window rendered for the local lane: it can never share
		// a cache identity with it.
		fmt.Sprintf("video-only:%t", plan.VideoOnly),
	}
	if plan.FrameGateReceipt != nil {
		// The receipt has already been verified against the current catalog by
		// the runner. Its plan revision and scene IDs identify this use of the
		// clip, not the resulting pixels. Keep the certified physical facts in
		// the artifact identity so equivalent scenes can share one render.
		certified := struct {
			Version string                 `json:"version"`
			Gate    string                 `json:"gate"`
			Policy  string                 `json:"policy"`
			Scenes  []framegateRenderFacts `json:"scenes"`
		}{Version: plan.FrameGateReceipt.Version, Gate: plan.FrameGateReceipt.Gate, Policy: plan.FrameGateReceipt.Policy}
		for _, scene := range plan.FrameGateReceipt.Scenes {
			certified.Scenes = append(certified.Scenes, framegateRenderFacts{
				ClipID: scene.ClipID, SourceInMS: scene.SourceInMS, SourceOutMS: scene.SourceOutMS,
				StartFrame: scene.StartFrame, EndFrame: scene.EndFrame, RequestedFrames: scene.RequestedFrames,
				SourceSHA256: scene.SourceSHA256, FPSNum: scene.FPSNum, FPSDen: scene.FPSDen,
				CertificateMS: scene.CertificateMS,
			})
		}
		raw, err := json.Marshal(certified)
		if err != nil {
			parts = append(parts, "framegate-receipt:invalid")
		} else {
			parts = append(parts, "framegate-receipt:"+string(raw))
		}
	}
	// The required decoder configuration is a byte-variant fact: two plans
	// that differ only in the demanded avcC must never share a cache entry.
	// Empty omits the component so historical fingerprints stay byte-identical.
	if required := strings.ToLower(strings.TrimSpace(plan.RequiredExtradataSHA256)); required != "" {
		parts = append(parts, "required-extradata:"+required)
	}
	parts = append(parts, strings.TrimSpace(plan.Version))
	return digest.Fingerprint(parts...)
}

// framegateRenderFacts excludes the run and scene identity from a verified
// receipt while retaining every certified source-window and frame-grid fact.
type framegateRenderFacts struct {
	ClipID          string
	SourceInMS      int64
	SourceOutMS     int64
	StartFrame      int64
	EndFrame        int64
	RequestedFrames int64
	SourceSHA256    string
	FPSNum          int64
	FPSDen          int64
	CertificateMS   int64
}

// clipEffectsFingerprint binds native Chronon effects and grid styling to the
// cached artifact identity. JSON encoding of these typed structs is stable and
// preserves the exact declared values.
func clipEffectsFingerprint(plan LocalizedClipPlan) string {
	if len(plan.Effects) == 0 && plan.Grid == nil {
		return ""
	}
	doc := struct {
		Effects []cliprender.ClipEffectSpec `json:"effects,omitempty"`
		Grid    *cliprender.ClipGridSpec    `json:"grid,omitempty"`
	}{Effects: plan.Effects, Grid: plan.Grid}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "invalid-clip-effects"
	}
	return string(raw)
}

// overlayFingerprint folds every reused entity overlay's content identity (its
// render key + the frozen plan fingerprint + the declared window), in declared
// order.
//
// It is part of the variant digest even though the overlays are shared by every
// language: a variant whose overlays changed composites different bytes, so it
// must not be mistaken for the previously cached artifact — and a variant that
// lost one of N declared overlays is a different artifact, not a cache hit.
// Because the value is identical across languages, it does NOT make the
// variants distinct from each other — the language, subtitle track and style
// remain the inputs that separate them.
//
// RenderJobID is deliberately EXCLUDED: it is queue/run identity (it embeds the
// episode's overlay-vN revision), not rendered content. Including it made the
// same clip with the same overlays get a different fingerprint in every
// episode, which caused 675 duplicate re-renders of 338 unique yt_ clips on
// 2026-12-16 (same ASS hash, different overlay-v7 hash across episodes).
func overlayFingerprint(plan LocalizedClipPlan) string {
	if len(plan.Overlays) == 0 {
		return ""
	}
	parts := make([]string, 0, len(plan.Overlays)*5)
	for _, overlay := range plan.Overlays {
		parts = append(parts,
			strings.TrimSpace(overlay.PlanFingerprint),
			strings.TrimSpace(overlay.RenderKey),
			strings.TrimSpace(overlay.SourceVideoAssetID),
			fmt.Sprintf("%d", overlay.StartUS),
			fmt.Sprintf("%d", overlay.EndUS),
		)
	}
	return strings.Join(parts, "\x1f")
}

func watermarkFingerprint(plan LocalizedClipPlan) string {
	if plan.WatermarkSpec == nil {
		return ""
	}
	assetID, sha := "", ""
	if plan.Watermark != nil {
		assetID, sha = plan.Watermark.AssetID, plan.Watermark.SHA256
	}
	return strings.Join([]string{
		strings.TrimSpace(assetID),
		strings.TrimSpace(sha),
		strings.TrimSpace(plan.WatermarkSpec.Text),
		strings.TrimSpace(plan.WatermarkSpec.Position),
		fmt.Sprintf("%.6f", plan.WatermarkSpec.Opacity),
		fmt.Sprintf("%d", plan.WatermarkSpec.MarginPX),
		visualStyleFingerprint(plan.WatermarkSpec.Style),
	}, "\x1f")
}

// backgroundFingerprint folds the background selection: the mode, (for
// mode=asset) the content-addressed asset identity, and (for mode=blur_source)
// the blurred-plate treatment. It is part of the digest because the rendered
// bytes change with every one of them: a changed blur radius must address a
// different render instead of reusing the plate rendered with the old one.
func backgroundFingerprint(plan LocalizedClipPlan) string {
	mode := strings.TrimSpace(plan.BackgroundMode)
	if mode == "" {
		mode = "none"
	}
	assetID, sha := "", ""
	if plan.Background != nil {
		assetID, sha = plan.Background.AssetID, plan.Background.SHA256
	}
	parts := []string{
		mode,
		strings.TrimSpace(assetID),
		strings.TrimSpace(sha),
	}
	// Only the derived plate has a treatment. Folding zeros for none/asset
	// would change every existing fingerprint without changing any pixel.
	if mode == cliprender.BackgroundModeBlurSource {
		parts = append(parts,
			fmt.Sprintf("blur:%.6f", plan.BackgroundBlurPX),
			fmt.Sprintf("zoom:%.6f", plan.BackgroundZoom),
		)
	}
	return strings.Join(parts, "\x1f")
}

// sourceFrameFingerprint folds the clip card declaration. The frame changes
// the rendered pixels (it paints a plate, a shadow and a stroke around the
// clip), so it belongs to the digest exactly like the background does.
func sourceFrameFingerprint(plan LocalizedClipPlan) string {
	frame := plan.SourceFrame
	if frame == nil {
		return ""
	}
	parts := []string{fmt.Sprintf("radius:%.6f", frame.ClipRadiusPX)}
	if frame.Border != nil {
		parts = append(parts, strings.Join([]string{
			"border",
			strings.TrimSpace(frame.Border.Color),
			fmt.Sprintf("%.6f", frame.Border.WidthPX),
			fmt.Sprintf("%.6f", frame.Border.RadiusPX),
		}, "\x1e"))
	}
	if frame.Shadow != nil {
		parts = append(parts, strings.Join([]string{
			"shadow",
			strings.TrimSpace(frame.Shadow.Color),
			fmt.Sprintf("%.6f", frame.Shadow.Opacity),
			fmt.Sprintf("%.6f", frame.Shadow.BlurPX),
			fmt.Sprintf("%.6f", frame.Shadow.OffsetXP),
			fmt.Sprintf("%.6f", frame.Shadow.OffsetYP),
		}, "\x1e"))
	}
	if frame.Stroke != nil {
		parts = append(parts, strings.Join([]string{
			"stroke",
			strings.TrimSpace(frame.Stroke.Color),
			fmt.Sprintf("%.6f", frame.Stroke.WidthPX),
		}, "\x1e"))
	}
	return strings.Join(parts, "\x1f")
}

// subtitleStyleFingerprint folds the caller's subtitle visual overrides.
// They change the burned subtitle pixels, so they are render content — never
// editorial metadata.
func subtitleStyleFingerprint(plan LocalizedClipPlan) string {
	return visualStyleFingerprint(plan.SubtitlesStyle)
}

// visualStyleFingerprint canonicalizes a VisualStyleSpec into a stable string
// (hex color, pixel sizes, %-scale, stroke, shadow, transition). Floats are
// formatted with a fixed precision so equivalent values fold identically.
func visualStyleFingerprint(s *scriptpkg.VideoVisualStyleSpec) string {
	if s == nil {
		return ""
	}
	parts := []string{
		strings.TrimSpace(s.Font),
		strings.TrimSpace(s.Position),
		fmt.Sprintf("%.6f", s.Size),
		strings.TrimSpace(s.Color),
		fmt.Sprintf("%.6f", s.FontSizePX),
		fmt.Sprintf("%d", s.WidthPX),
		fmt.Sprintf("%d", s.HeightPX),
		fmt.Sprintf("%.6f", s.ScalePercent),
	}
	if s.Stroke != nil {
		parts = append(parts, strings.Join([]string{
			"stroke",
			strings.TrimSpace(s.Stroke.Color),
			fmt.Sprintf("%.6f", s.Stroke.Width),
		}, "\x1e"))
	}
	if s.Shadow != nil {
		parts = append(parts, strings.Join([]string{
			strings.TrimSpace(s.Shadow.Color),
			fmt.Sprintf("%.6f", s.Shadow.Opacity),
			fmt.Sprintf("%.6f", s.Shadow.BlurPX),
			fmt.Sprintf("%.6f", s.Shadow.OffsetX),
			fmt.Sprintf("%.6f", s.Shadow.OffsetY),
		}, "\x1e"))
	}
	if s.TransitionIn != nil {
		parts = append(parts, strings.Join([]string{
			strings.TrimSpace(s.TransitionIn.Preset),
			fmt.Sprintf("%d", s.TransitionIn.DurationMS),
		}, "\x1e"))
	}
	// The optional rounded plate behind a text run is render content: its
	// colour, strength (opacity), radius and padding change the burned pixels.
	// Omitting it made a plate-only edit reuse the previous clip bytes, so the
	// payload's new plate never appeared (ticket 04, 2026-12-13). A nil block
	// appends nothing, so plate-free plans keep their historical digest.
	if s.Background != nil {
		opacity := -1.0
		if s.Background.Opacity != nil {
			opacity = *s.Background.Opacity
		}
		radius := -1.0
		if s.Background.Radius != nil {
			radius = *s.Background.Radius
		}
		padding := make([]string, 0, len(s.Background.Padding))
		for _, value := range s.Background.Padding {
			padding = append(padding, fmt.Sprintf("%.6f", value))
		}
		parts = append(parts, strings.Join([]string{
			"background",
			strings.TrimSpace(s.Background.Color),
			fmt.Sprintf("%.6f", opacity),
			fmt.Sprintf("%.6f", radius),
			strings.Join(padding, ","),
		}, "\x1e"))
	}
	return strings.Join(parts, "\x1f")
}
