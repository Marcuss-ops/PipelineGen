// plan.go owns LocalizedClipPlan v1 — the canonical contract that means
// "create THIS clip in THIS language". It is the single shape every step of
// the localization fan-out speaks:
//
//	ResolvedTextBundle → TextTrack original → Translation Resolver
//	  → TextTrack (target) → LocalizedClipPlan → Fingerprint → queue
//	  → RenderPlan → Rust → LocalizedClipArtifact → Drive
//
// godlike/06 SSOT (one canonical owner per fact):
//   - LocalizedClipPlan is the SINGLE contract for a localized render. There
//     is no CreateEnglishClip / CreateSpanishClip / CreateItalianClip — only
//     RenderLocalizedClip(plan) where TargetLanguage / Priority /
//     SubtitleTrackID / SubtitleSHA256 change.
//   - The plan REFERENCES text tracks by (ID, SHA256) instead of embedding the
//     translated text: detail.TextTrack stays the owner of the translation
//     content (transcript + translated track), so the text is never duplicated
//     across DB / request / render plan / document model.
//   - Fingerprint and Validate() are the canonical single owners of their
//     facts: the fingerprint is computed by ONE function (fingerprint.go),
//     never re-derived per-runner/renderer/uploader/docs-writer, and
//     Validate() gates the plan fail-closed before Rust starts.
package localization

import (
	"errors"
	"fmt"
	"strings"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// LocalizedClipPlanVersion is the canonical version of the localized-clip
// plan contract. It is a fingerprint input (contract_version) and the
// Validate() gate: a plan carrying any other version is rejected.
const LocalizedClipPlanVersion = "localized-clip-plan.v1"

// LocalizedClipPlan is the canonical sealed contract handed to the
// localization compiler (LocalizedClipPlan → RenderPlan). Every business
// selection — which source, which target language, which transcript/subtitle
// tracks, which style and output profile, which renderer, at which priority —
// is resolved BEFORE this plan is built; the compiler and Rust execute it
// verbatim, never re-resolving content.
type LocalizedClipPlan struct {
	// Version pins the contract shape. Always LocalizedClipPlanVersion.
	Version string `json:"version"`

	// ── Identity ─────────────────────────────────────────────────
	// JobID correlates the plan to its enclosing Master job.
	JobID string `json:"job_id"`
	// SceneID is the editorial scene the clip belongs to (may be empty
	// for standalone clips).
	SceneID string `json:"scene_id"`
	// ClipID is the canonical clip identity being localized.
	ClipID string `json:"clip_id"`

	// ── Source clip ──────────────────────────────────────────────
	// SourceAssetID is the canonical source clip asset id.
	SourceAssetID string `json:"source_asset_id"`
	// SourceSHA256 is the source clip content hash. It is the first
	// fingerprint input and certifies the render reads the expected bytes.
	SourceSHA256 string `json:"source_sha256"`

	// ── Languages (BCP-47) ───────────────────────────────────────
	// SourceLanguage is the canonical BCP-47 source language (e.g. "en").
	SourceLanguage string `json:"source_language"`
	// TargetLanguage is the BCP-47 language this plan renders into (e.g.
	// "es"). It is the one field that differs between per-language plans.
	TargetLanguage string `json:"target_language"`

	// ── Text tracks (referenced, never embedded) ─────────────────
	// TranscriptTrackID + TranscriptSHA256 reference the canonical source
	// transcript track (source-language text + timing). The resolver
	// fetches the content by these references; the plan never carries the
	// raw text.
	TranscriptTrackID int64  `json:"transcript_track_id"`
	TranscriptSHA256  string `json:"transcript_sha256"`

	// SubtitleTrackID + SubtitleSHA256 reference the translated
	// target-language text track. The resolver fetches the content and
	// compiles the .ass from it — this keeps the translation owned by
	// detail.TextTrack, not duplicated into the plan.
	SubtitleTrackID int64  `json:"subtitle_track_id"`
	SubtitleSHA256  string `json:"subtitle_sha256"`
	// DisableSubtitleBurn instructs the renderer to produce a clean clip without
	// subtitle pixels. A no-burn plan is not REQUIRED to carry text-track
	// references; when present they stay provenance/fingerprint inputs only.
	DisableSubtitleBurn bool `json:"disable_subtitle_burn,omitempty"`

	// ── Subtitle style ───────────────────────────────────────────
	// SubtitleStyleHash is the canonical ASS style + generator hash baked
	// into the .ass for this plan. It is a fingerprint input: changing the
	// style bumps every variant fingerprint.
	SubtitleStyleHash string `json:"subtitle_style_hash"`

	// ── Timing ───────────────────────────────────────────────────
	// DurationMS is the source clip duration in milliseconds. It is the
	// render window and the post-render drift tolerance reference.
	DurationMS int64 `json:"duration_ms"`
	// SourceInMS/SourceOutMS are the source window rendered by this plan.
	// SourceInMS defaults to 0 (start of the source); SourceOutMS defaults to
	// SourceInMS+DurationMS. They are fingerprint inputs: the same source with
	// two different windows is two distinct render variants.
	SourceInMS  int64 `json:"source_in_ms,omitempty"`
	SourceOutMS int64 `json:"source_out_ms,omitempty"`
	// PlacementIndex is the 0-based clip position inside the scene. It is
	// editorial identity, not render content: two identical placements may
	// share the same artifact.
	PlacementIndex   int                `json:"placement_index,omitempty"`
	FrameGateReceipt *framegate.Receipt `json:"framegate_receipt,omitempty"`

	// VideoOnly renders the clip as an assembly input: no audio stream in the
	// container and the VELOX_OVERLAY_VIDEO_ONLY_V3 profile (1/90000 timescale,
	// canonical avcC, closed GOP). It is set for final-job renders, whose audio
	// is mixed separately into final_audio.m4a; a local-lane render keeps the
	// source audio because it is the deliverable itself.
	VideoOnly bool `json:"video_only,omitempty"`

	// ── Render contract ──────────────────────────────────────────
	// OutputProfileHash identifies the canonical render output profile
	// (codec/pixel/resolution). It is a fingerprint input.
	OutputProfileHash string `json:"output_profile_hash"`
	// RequiredExtradataSHA256 pins the avcC (SPS/PPS) identity the episode
	// assembly requires for this render. Empty means the renderer negotiates
	// its default lane. When set, the renderer must emit exactly these
	// parameter sets, the reuse cache must key on them, and a result with a
	// different configuration is rejected before it can enter a timeline.
	RequiredExtradataSHA256 string `json:"required_extradata_sha256,omitempty"`
	// RendererVersion pins the renderer binary/behavior version. It is a
	// fingerprint input.
	RendererVersion string `json:"renderer_version"`

	// ── Queue ────────────────────────────────────────────────────
	// Priority is the render-queue priority (0 renders first, 1..N in
	// editorial order). It is copied verbatim from the localization
	// request and drives the deterministic report/docs order.
	Priority int `json:"priority"`

	Watermark     *cliprender.MaterializedAsset `json:"watermark,omitempty"`
	WatermarkSpec *cliprender.WatermarkSpec     `json:"watermark_spec,omitempty"`

	// ── Background (visual layer behind the source) ───────────────
	// BackgroundMode is the request-level background selection
	// (none | blur_source | asset; "" normalises to none). Background is
	// the materialized asset, non-nil ONLY for mode=asset — exactly the
	// shape CompileInput expects, so the localized fan-out loses nothing.
	BackgroundMode string                        `json:"background_mode,omitempty"`
	Background     *cliprender.MaterializedAsset `json:"background,omitempty"`
	// BackgroundKind is the media family of Background (image | video),
	// resolved once from the asset's canonical MediaType. It is a sealed-plan
	// input, so it travels with the localized plan exactly like BackgroundMode;
	// empty for the asset-less modes.
	BackgroundKind string `json:"background_kind,omitempty"`
	// BackgroundBlurPX / BackgroundZoom are the blurred-plate treatment of
	// mode=blur_source, copied from output.render.background. Zero means "not
	// declared" so the renderer's certified defaults (24 px, 1x cover) apply
	// and an unset treatment stays byte-identical. They are validated and
	// bounded by cliprender.ValidateBackgroundTreatment — the same owner the
	// clip.render request and the sealed clip plan use.
	BackgroundBlurPX float64 `json:"background_blur_px,omitempty"`
	BackgroundZoom   float64 `json:"background_zoom,omitempty"`

	// ForegroundScalePercent scales the foreground video clip (1..100).
	ForegroundScalePercent int `json:"foreground_scale_percent,omitempty"`
	// SourceFrame is the card treatment of the clip (bounding frame, drop
	// shadow, perimeter stroke, corner radius), projected field-for-field from
	// output.render.source_frame. It is sealed here so the per-clip render
	// carries the requested box instead of the bare clip.
	SourceFrame *cliprender.PlanSourceFrame `json:"source_frame,omitempty"`
	Effects     []cliprender.ClipEffectSpec `json:"effects,omitempty"`
	Grid        *cliprender.ClipGridSpec    `json:"grid,omitempty"`

	// ── Reused entity overlays ───────────────────────────────────
	// Overlays carries one certified lineage per rendered overlay segment the
	// final clip composites INSIDE the same Chronon render pass. A scene
	// carries several: production renders one short video per semantic overlay
	// item, so a scene with a phrase, an entity card and a keyword declares
	// three lineages.
	//
	// They are deliberately LANGUAGE-INDEPENDENT: the same overlay renders are
	// reused by every language variant of the scene, and only the
	// subtitle/transcript tracks differ between plans. Each segment is
	// content-addressed (the render_key identifies the cached artifact), so the
	// fan-out resolves and hashes each ONE time and every language reuses those
	// bytes — an overlay is never re-rendered per language.
	//
	// Empty means the clip carries no entity overlay. When present EVERY
	// lineage is required (all-or-nothing), exactly as the clip.render request
	// contract requires it.
	Overlays []cliprender.OverlayRefSpec `json:"overlays,omitempty"`

	// ── Subtitle visual overrides ────────────────────────────────
	// SubtitlesStyle carries the caller's explicit subtitle visual block
	// (color, size, shadow, transition). It rides alongside the compiled
	// ASS (SubtitleStyleHash) so the sealed plan exposes the same style
	// facts to every render boundary.
	SubtitlesStyle *scriptpkg.VideoVisualStyleSpec `json:"subtitles_style,omitempty"`

	// BypassRenderReuse is a run-scoped control (not a fingerprint input): when
	// true the renderer skips the content-addressed reuse cache and renders
	// fresh bytes. Used by the targeted invalidation scope "render".
	BypassRenderReuse bool `json:"-"`

	// ── Canonical fingerprint ────────────────────────────────────
	// Fingerprint is the canonical plan digest, computed by the SINGLE
	// Fingerprint(plan) function. It is persisted on the plan and re-checked
	// by Validate() so no component recomputes its own variant.
	Fingerprint string `json:"fingerprint"`
}

// ErrInvalidLocalizedClipPlan wraps every structural validation failure of a
// LocalizedClipPlan. Callers use errors.Is for classification; the message
// carries the human-readable reason.
var ErrInvalidLocalizedClipPlan = errors.New("invalid localized clip plan")

// ErrLocalizedClipPlanFingerprintMismatch is returned when the plan's stored
// Fingerprint does not equal the recomputed canonical digest (tamper /
// partial-mutation detection, mirror of render.ErrPlanDrift).
var ErrLocalizedClipPlanFingerprintMismatch = errors.New("localized clip plan fingerprint mismatch")

// Validate enforces the LocalizedClipPlan contract fail-closed, BEFORE Rust
// is ever invoked. Any violation returns a typed error; the plan is never
// partially accepted (godlike/07 fail-closed). Checks, in canonical order:
//
//	Version == LocalizedClipPlanVersion
//	JobID, ClipID, SourceAssetID present
//	SourceSHA256 is a 64-hex SHA-256
//	TargetLanguage is a valid BCP-47 tag (not "und")
//	TranscriptTrackID > 0, TranscriptSHA256 present (unless DisableSubtitleBurn)
//	SubtitleTrackID > 0, SubtitleSHA256 present (unless DisableSubtitleBurn)
//	DurationMS > 0
//	RendererVersion, OutputProfileHash present
//	Fingerprint == Fingerprint(plan) (recomputed)
//
// SceneID, SourceLanguage, SubtitleStyleHash and Priority are intentionally
// not gated here: SceneID is optional for standalone clips, SourceLanguage is
// captured by TranscriptSHA256, and Priority is enforced at the request
// boundary. They fold into the fingerprint where they matter.
func (p LocalizedClipPlan) Validate() error {
	if p.Version != LocalizedClipPlanVersion {
		return fmt.Errorf("%w: version must be %q (got %q)", ErrInvalidLocalizedClipPlan, LocalizedClipPlanVersion, p.Version)
	}
	if strings.TrimSpace(p.JobID) == "" {
		return fmt.Errorf("%w: job_id is required", ErrInvalidLocalizedClipPlan)
	}
	if strings.TrimSpace(p.ClipID) == "" {
		return fmt.Errorf("%w: clip_id is required", ErrInvalidLocalizedClipPlan)
	}
	if strings.TrimSpace(p.SourceAssetID) == "" {
		return fmt.Errorf("%w: source_asset_id is required", ErrInvalidLocalizedClipPlan)
	}
	if !digest.IsCanonicalSHA256(p.SourceSHA256) {
		return fmt.Errorf("%w: source_sha256 must be a 64-hex SHA-256 (got %q)", ErrInvalidLocalizedClipPlan, p.SourceSHA256)
	}
	if err := validateBCP47(p.TargetLanguage); err != nil {
		return fmt.Errorf("%w: target_language %v", ErrInvalidLocalizedClipPlan, err)
	}
	// A no-burn plan produces no subtitle pixels, so it does not REQUIRE text
	// track references: the builder resolves none, and a silent fixed clip has
	// no transcript to name. References that are present stay legal (they are
	// provenance and a fingerprint input), which keeps previously sealed plans
	// readable.
	if err := p.validateSubtitleRefs(); err != nil {
		return err
	}
	if p.DurationMS <= 0 {
		return fmt.Errorf("%w: duration_ms must be > 0 (got %d)", ErrInvalidLocalizedClipPlan, p.DurationMS)
	}
	if p.SourceInMS < 0 {
		return fmt.Errorf("%w: source_in_ms must be >= 0 (got %d)", ErrInvalidLocalizedClipPlan, p.SourceInMS)
	}
	if p.SourceOutMS > 0 {
		if p.SourceOutMS <= p.SourceInMS {
			return fmt.Errorf("%w: source_out_ms (%d) must be greater than source_in_ms (%d)", ErrInvalidLocalizedClipPlan, p.SourceOutMS, p.SourceInMS)
		}
		if p.SourceOutMS-p.SourceInMS != p.DurationMS {
			return fmt.Errorf("%w: source window [%d,%d] does not match duration_ms %d", ErrInvalidLocalizedClipPlan, p.SourceInMS, p.SourceOutMS, p.DurationMS)
		}
	}
	if err := p.validateWatermarkAndBackground(); err != nil {
		return err
	}
	// Family and mode are one decision: a kind without a plate is a
	// contradiction, and a plate without its family would be re-derived
	// downstream (or guessed) — both fail closed here.
	if p.BackgroundKind != "" {
		if p.BackgroundMode != cliprender.BackgroundModeAsset {
			return fmt.Errorf("%w: background_kind requires mode=asset (got %q)", ErrInvalidLocalizedClipPlan, p.BackgroundMode)
		}
		if !cliprender.IsBackgroundKind(p.BackgroundKind) {
			return fmt.Errorf("%w: background_kind must be one of %s, %s (got %q)", ErrInvalidLocalizedClipPlan, cliprender.BackgroundKindImage, cliprender.BackgroundKindVideo, p.BackgroundKind)
		}
	} else if p.BackgroundMode == cliprender.BackgroundModeAsset {
		return fmt.Errorf("%w: background mode=asset requires background_kind (image | video)", ErrInvalidLocalizedClipPlan)
	}
	// The blurred-plate treatment belongs to blur_source alone; declaring it on
	// none/asset used to be accepted and ignored, which made the payload read
	// as "blur 28 px" while the render never received it. One validator owns
	// the mode gate and the numeric bounds (cliprender).
	treatmentMode := p.BackgroundMode
	if treatmentMode == "" {
		treatmentMode = cliprender.BackgroundModeNone
	}
	if err := cliprender.ValidateBackgroundTreatment(treatmentMode, p.BackgroundBlurPX, p.BackgroundZoom); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidLocalizedClipPlan, err)
	}
	// The card declaration shares its validator with the clip.render request
	// and the sealed plan: a border with no inset would be rendered outside the
	// canvas, an unknown colour would be re-parsed by the worker, and neither is
	// discoverable after the render. Fail closed here instead.
	if err := cliprender.ValidatePlanSourceFrame(p.SourceFrame, p.ForegroundScalePercent); err != nil {
		return fmt.Errorf("%w: source_frame: %w", ErrInvalidLocalizedClipPlan, err)
	}
	if err := cliprender.ValidateClipEffects(p.Effects, p.Grid); err != nil {
		return fmt.Errorf("%w: clip effects/grid: %w", ErrInvalidLocalizedClipPlan, err)
	}
	// Overlay lineages are all-or-nothing, EACH of them: a variant that
	// composites reused overlays must carry the complete chain (render job id +
	// plan fingerprint + render key + source video asset id + the declared
	// window) for every one, so the reuse is provable — never "an overlay was
	// here somewhere", and never a variant carrying three of the four declared
	// overlays.
	if err := validateOverlayLineages(p.Overlays); err != nil {
		return err
	}
	if strings.TrimSpace(p.RendererVersion) == "" {
		return fmt.Errorf("%w: renderer_version is required", ErrInvalidLocalizedClipPlan)
	}
	if strings.TrimSpace(p.OutputProfileHash) == "" {
		return fmt.Errorf("%w: output_profile_hash is required", ErrInvalidLocalizedClipPlan)
	}
	if p.RequiredExtradataSHA256 != "" && !digest.IsCanonicalSHA256(strings.ToLower(strings.TrimSpace(p.RequiredExtradataSHA256))) {
		return fmt.Errorf("%w: required_extradata_sha256 must be a 64-hex SHA-256 (got %q)", ErrInvalidLocalizedClipPlan, p.RequiredExtradataSHA256)
	}
	if expected := Fingerprint(p); p.Fingerprint != expected {
		return fmt.Errorf("%w: got %q want %q", ErrLocalizedClipPlanFingerprintMismatch, p.Fingerprint, expected)
	}
	return nil
}

func (p LocalizedClipPlan) validateSubtitleRefs() error {
	if !p.DisableSubtitleBurn {
		if p.TranscriptTrackID <= 0 {
			return fmt.Errorf("%w: transcript_track_id must be > 0 (got %d)", ErrInvalidLocalizedClipPlan, p.TranscriptTrackID)
		}
		if strings.TrimSpace(p.TranscriptSHA256) == "" {
			return fmt.Errorf("%w: transcript_sha256 is required", ErrInvalidLocalizedClipPlan)
		}
		if p.SubtitleTrackID <= 0 {
			return fmt.Errorf("%w: subtitle_track_id must be > 0 (got %d)", ErrInvalidLocalizedClipPlan, p.SubtitleTrackID)
		}
		if strings.TrimSpace(p.SubtitleSHA256) == "" {
			return fmt.Errorf("%w: subtitle_sha256 is required", ErrInvalidLocalizedClipPlan)
		}
	}
	return nil
}

func (p LocalizedClipPlan) validateWatermarkAndBackground() error {
	if p.Watermark != nil {
		if strings.TrimSpace(p.Watermark.AssetID) == "" || strings.TrimSpace(p.Watermark.LocalPath) == "" || !digest.IsCanonicalSHA256(p.Watermark.SHA256) {
			return fmt.Errorf("%w: watermark materialized asset is incomplete", ErrInvalidLocalizedClipPlan)
		}
		if p.WatermarkSpec == nil || strings.TrimSpace(p.WatermarkSpec.AssetID) == "" {
			return fmt.Errorf("%w: watermark specification is incomplete", ErrInvalidLocalizedClipPlan)
		}
	}
	if p.Background != nil {
		if p.BackgroundMode != cliprender.BackgroundModeAsset {
			return fmt.Errorf("%w: background materialized asset requires mode=asset (got %q)", ErrInvalidLocalizedClipPlan, p.BackgroundMode)
		}
		if strings.TrimSpace(p.Background.AssetID) == "" || strings.TrimSpace(p.Background.LocalPath) == "" || !digest.IsCanonicalSHA256(p.Background.SHA256) {
			return fmt.Errorf("%w: background materialized asset is incomplete", ErrInvalidLocalizedClipPlan)
		}
	}
	if p.BackgroundMode == cliprender.BackgroundModeAsset && p.Background == nil {
		return fmt.Errorf("%w: background mode=asset requires the materialized asset", ErrInvalidLocalizedClipPlan)
	}
	return nil
}

// validateOverlayLineages enforces the all-or-nothing overlay provenance: a
// reused overlay must carry its complete chain, and a declared window must be
// a real one. Split out of Validate so each rule keeps a single purpose (the
// entry point was over the complexity budget).
func validateOverlayLineages(overlays []cliprender.OverlayRefSpec) error {
	for i, overlay := range overlays {
		if strings.TrimSpace(overlay.RenderJobID) == "" ||
			strings.TrimSpace(overlay.PlanFingerprint) == "" ||
			strings.TrimSpace(overlay.RenderKey) == "" ||
			strings.TrimSpace(overlay.SourceVideoAssetID) == "" {
			return fmt.Errorf("%w: overlay %d requires render_job_id, plan_fingerprint, render_key and source_video_asset_id", ErrInvalidLocalizedClipPlan, i)
		}
		if overlay.StartUS < 0 || overlay.EndUS <= overlay.StartUS {
			return fmt.Errorf("%w: overlay %d requires a valid compositing window (end_us > start_us >= 0)", ErrInvalidLocalizedClipPlan, i)
		}
	}
	return nil
}

// validateBCP47 rejects an empty, malformed, or undetermined language tag. It
// reuses asset.Normalize (the canonical BCP-47 owner) so no other file
// re-derives the tag rules.
func validateBCP47(code string) error {
	if strings.TrimSpace(code) == "" {
		return fmt.Errorf("is required")
	}
	norm, err := asset.Normalize(code)
	if err != nil {
		return err
	}
	if norm == "und" {
		return fmt.Errorf("resolves to undetermined (und)")
	}
	return nil
}

// isSHA256Hex preserves the localization package's internal validation seam
// while delegating the canonical digest contract to kernel/digest.
func isSHA256Hex(value string) bool { return digest.IsCanonicalSHA256(value) }
