package localization

// planbuilder.go owns the canonical plan-builder seam: it turns the resolved
// source facts + the ordered localization request into a fingerprinted
// []LocalizedClipPlan. This is the boundary between "which languages" (the
// request) and "which concrete render" (the plan): every business fact a plan
// references — source identity/hash, transcript + subtitle tracks, style,
// profile, renderer — is resolved HERE, so the compiler/Rust only ever execute
// a fully-resolved plan verbatim.
//
// godlike/06 SSOT (one canonical owner per fact): the plan references text
// tracks by (ID, SHA256) — never embedded text. The builder resolves those
// references through the narrow TrackResolver port; detail.TextTrack stays the
// owner of the text content.

import (
	"context"
	"fmt"
	"strings"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SourceInput is the resolved source-clip identity a plan-builder needs. Every
// value is a canonical fact resolved upstream (registry hash, duration,
// source language); the builder never re-derives them.
type SourceInput struct {
	// DisableSubtitleBurn retains transcript identity but omits subtitle pixels.
	DisableSubtitleBurn bool
	// JobID correlates every plan to its enclosing Master job. Defaults to a
	// stable per-source identity when empty.
	JobID string
	// SceneID is the editorial scene (optional for standalone clips).
	SceneID string
	// AssetID is the canonical source clip asset id (also the ClipID default).
	AssetID string
	// ClipID overrides the plan ClipID; empty means "use AssetID".
	ClipID string

	// SourceLanguage is the canonical BCP-47 source language (e.g. "en").
	SourceLanguage string
	// SourceSHA256 is the source clip content hash (the plan's SourceSHA256).
	SourceSHA256 string
	// DurationMS is the render window duration in milliseconds.
	DurationMS int64
	// SourceInMS is the start offset of the render window in the source.
	SourceInMS int64
	// VideoOnly renders the clip as a final-job assembly input (no audio, V3
	// video-only profile). It is a fingerprint input: a video-only artifact is
	// not interchangeable with the same clip rendered for the local lane.
	VideoOnly bool

	// OutputProfileHash / RendererVersion / SubtitleStyleHash are the
	// deployment-scoped render facts every plan fingerprints.
	OutputProfileHash string
	// RequiredExtradataSHA256 pins the avcC the episode assembly requires
	// (empty = renderer default lane).
	RequiredExtradataSHA256 string
	FrameGateReceipt        *framegate.Receipt
	RendererVersion         string
	SubtitleStyleHash       string
	Watermark               *cliprender.MaterializedAsset
	WatermarkSpec           *cliprender.WatermarkSpec

	// Background / BackgroundMode are the resolved background selection
	// (materialized asset only for mode=asset). BackgroundKind is the resolved
	// media family of that asset (image | video).
	Background     *cliprender.MaterializedAsset
	BackgroundMode string
	BackgroundKind string
	// BackgroundBlurPX / BackgroundZoom are the blur_source treatment of the
	// derived plate. They are explicit only for mode=blur_source; zero keeps
	// the renderer's certified default.
	BackgroundBlurPX float64
	BackgroundZoom   float64

	// ForegroundScalePercent scales the foreground video clip (1..100).
	ForegroundScalePercent int

	// SourceFrame is the caller's card treatment of the clip (bounding frame,
	// drop shadow, perimeter stroke, corner radius). It travels verbatim into
	// the sealed plan; empty means "bare clip" (the historical default).
	SourceFrame *cliprender.PlanSourceFrame
	Effects     []cliprender.ClipEffectSpec
	Grid        *cliprender.ClipGridSpec

	// SubtitlesStyle is the caller's subtitle visual override block.
	SubtitlesStyle *scriptpkg.VideoVisualStyleSpec

	// Overlays carries the certified lineage of every rendered entity overlay
	// that the language variants of this source composite inside the same
	// render pass (one per semantic overlay item). They are resolved ONCE for
	// the whole fan-out (the caller passes the certified overlay render
	// references), never re-resolved or re-rendered per language.
	Overlays []cliprender.OverlayRefSpec

	// BypassRenderReuse forces a fresh render instead of a content-addressed
	// reuse hit for this plan. Runtime-only, never part of the fingerprint.
	BypassRenderReuse bool
}

// TrackRef is a referenced text track: its canonical ID + content hash. The
// resolver returns these; the plan stores them verbatim (never the text).
type TrackRef struct {
	TrackID int64
	SHA256  string
}

// TrackResolver resolves a READY text track for (asset, language, kind) into
// its canonical (TrackID, SHA256) reference. Fail-closed: no READY track is a
// typed error, never a silent zero reference.
type TrackResolver interface {
	ResolveTrack(ctx context.Context, assetID string, language string, kind detail.TextTrackKind) (*TrackRef, error)
}

// PlanBuilder builds the fingerprinted, priority-ordered []LocalizedClipPlan
// for one source + ordered language request.
type PlanBuilder interface {
	Build(ctx context.Context, source SourceInput, languages []LanguageRequest) ([]LocalizedClipPlan, error)
}

// LocalizationPlanBuilder is the canonical PlanBuilder. It is immutable after
// construction and safe for concurrent Build calls.
type LocalizationPlanBuilder struct {
	tracks TrackResolver
}

// NewLocalizationPlanBuilder builds the canonical plan builder. Fail-closed: a
// nil track resolver is rejected at construction.
func NewLocalizationPlanBuilder(tracks TrackResolver) (*LocalizationPlanBuilder, error) {
	if tracks == nil {
		return nil, fmt.Errorf("localization.NewLocalizationPlanBuilder: track resolver is required")
	}
	return &LocalizationPlanBuilder{tracks: tracks}, nil
}

// Build resolves the source transcript track once, then produces one
// fingerprinted plan per language in REQUEST order. For the source language the
// subtitle track IS the transcript; for every target language it is the
// translated transcript track resolved via the track resolver.
//
// Fail-closed: an incomplete source, a missing source transcript, or a missing
// translated track for any target aborts the whole build (never a partially
// built fan-out).
func (b *LocalizationPlanBuilder) Build(ctx context.Context, source SourceInput, languages []LanguageRequest) ([]LocalizedClipPlan, error) {
	if b == nil || b.tracks == nil {
		return nil, fmt.Errorf("localization: plan builder is not initialized")
	}
	if err := source.validate(); err != nil {
		return nil, err
	}
	if len(languages) == 0 {
		return nil, fmt.Errorf("localization: plan builder: languages is required")
	}

	// A clean clip burns no text: resolving a transcript/target track here
	// would still demand ASR and a translation for pixels that are never
	// produced, and a silent fixed clip would fail NO_SPEECH before it could
	// render. DisableSubtitleBurn therefore owns "no track references at all".
	var transcript *TrackRef
	if !source.DisableSubtitleBurn {
		resolved, resolveErr := b.tracks.ResolveTrack(ctx, source.AssetID, source.SourceLanguage, detail.TextTrackTranscript)
		if resolveErr != nil {
			return nil, fmt.Errorf("localization: plan builder: resolve source transcript (%s/%s): %w", source.AssetID, source.SourceLanguage, resolveErr)
		}
		if resolved == nil || resolved.TrackID <= 0 || strings.TrimSpace(resolved.SHA256) == "" {
			return nil, fmt.Errorf("localization: plan builder: source transcript (%s/%s) is unresolved", source.AssetID, source.SourceLanguage)
		}
		transcript = resolved
	}

	jobID := strings.TrimSpace(source.JobID)
	if jobID == "" {
		jobID = "localize:" + source.AssetID
	}
	clipID := strings.TrimSpace(source.ClipID)
	if clipID == "" {
		clipID = source.AssetID
	}

	plans := make([]LocalizedClipPlan, 0, len(languages))
	for i, lr := range languages {
		lang := strings.TrimSpace(lr.Language)

		// The source language burns its own transcript; every target burns its
		// translated transcript track. A no-burn plan resolves neither.
		subtitle := transcript
		if !source.DisableSubtitleBurn && !sameLanguage(lang, source.SourceLanguage) {
			resolved, resolveErr := b.tracks.ResolveTrack(ctx, source.AssetID, lang, detail.TextTrackTranscript)
			if resolveErr != nil {
				return nil, fmt.Errorf("localization: plan builder: resolve subtitle track (%s/%s): %w", source.AssetID, lang, resolveErr)
			}
			if resolved == nil || resolved.TrackID <= 0 || strings.TrimSpace(resolved.SHA256) == "" {
				return nil, fmt.Errorf("localization: plan builder: subtitle track (%s/%s) is unresolved", source.AssetID, lang)
			}
			subtitle = resolved
		}
		var transcriptTrackID, subtitleTrackID int64
		var transcriptSHA256, subtitleSHA256 string
		if transcript != nil {
			transcriptTrackID, transcriptSHA256 = transcript.TrackID, transcript.SHA256
			subtitleTrackID, subtitleSHA256 = transcript.TrackID, transcript.SHA256
		}
		if subtitle != nil {
			subtitleTrackID, subtitleSHA256 = subtitle.TrackID, subtitle.SHA256
		}

		// The preset font must be able to render THIS language's script: a font
		// without the target script's glyphs burns an empty glyph run, and a
		// GPU-native render plan treats that as fatal (the whole run dies
		// mid-render). The effective style is resolved per language and the ASS
		// style id is derived from it, because the ASS compiler resolves the
		// burnt font from that id: swapping only one of the two would ship a
		// style id naming the font the plan no longer uses.
		subtitlesStyle := source.SubtitlesStyle
		subtitleStyleHash := source.SubtitleStyleHash
		swappedStyle, swapped, styleErr := scriptpkg.EnsureSubtitleFontForLanguage(source.SubtitlesStyle, lang)
		if styleErr != nil {
			return nil, fmt.Errorf("localization: plan builder: subtitle font for %s: %w", lang, styleErr)
		}
		if swapped {
			subtitlesStyle = swappedStyle
			subtitleStyleHash = scriptpkg.SubtitleStyleHash(swappedStyle)
		}

		plan := LocalizedClipPlan{
			Version:                 LocalizedClipPlanVersion,
			JobID:                   jobID,
			SceneID:                 source.SceneID,
			ClipID:                  clipID,
			SourceAssetID:           source.AssetID,
			SourceSHA256:            source.SourceSHA256,
			SourceLanguage:          source.SourceLanguage,
			TargetLanguage:          lang,
			TranscriptTrackID:       transcriptTrackID,
			TranscriptSHA256:        transcriptSHA256,
			SubtitleTrackID:         subtitleTrackID,
			SubtitleSHA256:          subtitleSHA256,
			DisableSubtitleBurn:     source.DisableSubtitleBurn,
			SubtitleStyleHash:       subtitleStyleHash,
			DurationMS:              source.DurationMS,
			SourceInMS:              source.SourceInMS,
			SourceOutMS:             source.SourceInMS + source.DurationMS,
			FrameGateReceipt:        source.FrameGateReceipt,
			VideoOnly:               source.VideoOnly,
			OutputProfileHash:       source.OutputProfileHash,
			RequiredExtradataSHA256: source.RequiredExtradataSHA256,
			RendererVersion:         source.RendererVersion,
			Priority:                lr.Priority,
			Watermark:               source.Watermark,
			WatermarkSpec:           source.WatermarkSpec,
			Background:              source.Background,
			BackgroundMode:          source.BackgroundMode,
			BackgroundKind:          source.BackgroundKind,
			BackgroundBlurPX:        source.BackgroundBlurPX,
			BackgroundZoom:          source.BackgroundZoom,
			ForegroundScalePercent:  source.ForegroundScalePercent,
			SourceFrame:             source.SourceFrame,
			Effects:                 source.Effects,
			Grid:                    source.Grid,
			SubtitlesStyle:          subtitlesStyle,
			BypassRenderReuse:       source.BypassRenderReuse,
			// Language-independent reuse: the SAME overlay identities land on
			// every plan, so one certified overlay render per item serves all N
			// languages.
			Overlays: source.Overlays,
		}
		plan.Fingerprint = Fingerprint(plan)
		if err := plan.Validate(); err != nil {
			return nil, fmt.Errorf("localization: plan builder: plan %d (%s): %w", i, lang, err)
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

// sameLanguage reports whether two BCP-47 tags name the same language. The
// comparison runs through the canonical normalizer so a format variant of the
// source language ("EN", "en-GB" vs "en") is not mistaken for a DIFFERENT
// language: that mistake would resolve a translated track for the source
// language instead of burning the transcript the source already has — and, when
// no such translated track exists, abort the whole fan-out on a language the
// request never asked to translate. A tag the normalizer cannot read falls back
// to the case-insensitive comparison only; it is never assumed to match.
func sameLanguage(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if strings.EqualFold(a, b) {
		return true
	}
	na, aErr := asset.Normalize(a)
	nb, bErr := asset.Normalize(b)
	return aErr == nil && bErr == nil && na == nb
}

// validate fails closed on an incomplete source: every fact the plans must
// fingerprint is required before any track is resolved.
func (s SourceInput) validate() error {
	if strings.TrimSpace(s.AssetID) == "" {
		return fmt.Errorf("localization: plan builder: source asset_id is required")
	}
	if strings.TrimSpace(s.SourceLanguage) == "" {
		return fmt.Errorf("localization: plan builder: source_language is required")
	}
	if !isSHA256Hex(s.SourceSHA256) {
		return fmt.Errorf("localization: plan builder: source_sha256 must be a 64-hex SHA-256 (got %q)", s.SourceSHA256)
	}
	if s.DurationMS <= 0 {
		return fmt.Errorf("localization: plan builder: duration_ms must be > 0 (got %d)", s.DurationMS)
	}
	if strings.TrimSpace(s.OutputProfileHash) == "" {
		return fmt.Errorf("localization: plan builder: output_profile_hash is required")
	}
	if strings.TrimSpace(s.RendererVersion) == "" {
		return fmt.Errorf("localization: plan builder: renderer_version is required")
	}
	if s.RequiredExtradataSHA256 != "" && !digest.IsCanonicalSHA256(strings.ToLower(strings.TrimSpace(s.RequiredExtradataSHA256))) {
		return fmt.Errorf("localization: plan builder: required_extradata_sha256 must be a 64-hex SHA-256 (got %q)", s.RequiredExtradataSHA256)
	}
	return nil
}
