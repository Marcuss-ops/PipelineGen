// Package scriptgeneration — overlay_canvas.go owns the render-canvas value
// object and its style-projection helpers for the semantic OverlayPlan
// derivation. It is the cohesive canvas/style sibling of overlay_plan.go:
// the canvas is the run-level render context (dimensions, background,
// typography, motion pools) that CompileOverlayPlan receives, and the
// helpers project OverlayStyleSpec into the plan's param map.
//
// The canvas is a distinct responsibility inside the derivation: it is an input
// value object plus pure projections, with no knowledge of the compiler, the
// seal, or the audit. Nothing in this file may grow into a planning step.
package finaljob

import (
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// HeavyPhrasePriorityDefault is the score band above which a generated phrase
// counts as HEAVY for the E2 motion mapping. The admitted-phrase priority is
// the annotation score the semantic profile grounded the phrase with, so a
// phrase at or above this value gets the prominent entrance and everything
// below keeps the calm rotation.
const HeavyPhrasePriorityDefault = 0.85

// OverlayCanvasSpec is the target render canvas for the derived OverlayPlan.
// The runner's WithDefaults() resolves a zero spec to the production contract
// (1920×1080 @ 24/1), matching the AssemblyReadyVideoContract.
// Golden/certification tests use GoldenOverlayCanvas (1280×720 @ 30/1) explicitly.
type OverlayCanvasSpec struct {
	// EditorialGatePolicy is the optional per-job override; empty preserves
	// the operator policy configured on the PipelineGen process.
	EditorialGatePolicy      string
	MinVisualMomentsPerScene int
	Width                    int
	Height                   int
	FPSNum                   int
	FPSDen                   int
	ForegroundScalePercent   int
	Background               *capmodel.OverlayBackground
	Style                    *scriptpkg.OverlayStyleSpec
	// OutputProfileID is the RenderingGen certification profile that will
	// describe the rendered artifact, and therefore the ONE input the sealed
	// plan derives its media contract from (OverlayPlan.StampOutputProfile).
	// It lives with the other output-shape facts because both are properties
	// of the artifact, not of the editorial content: a final-job composition is
	// opaque H.264 without audio, while an intermediate overlay is the
	// alpha-bearing ProRes the contract defaults to. Empty keeps the alpha
	// default.
	OutputProfileID string
	// ShortPhraseMotion pins one certified motion for every 1-5-word phrase.
	// Empty keeps the registry's per-word buckets.
	ShortPhraseMotion string
	// ShortPhraseMotionsByWord is the certified short-phrase pool keyed by word
	// count ("1".."5"). Empty (the default) lets the request builder fill it
	// from the animation registry, so the plan always carries the authority's
	// buckets rather than a second hand-maintained list.
	ShortPhraseMotionsByWord map[string][]string
	// LongPhraseMotions is the certified long-phrase (6+ words) pool. Empty
	// (the default) lets the request builder fill it from the registry.
	LongPhraseMotions  []string
	PhraseMotionFamily string
	DateMotionFamily   string
	MetricMotionFamily string
	// EditorialBulletStyles pins the font and entrance motion of individual
	// projected editorial bullets, keyed by scene. Empty keeps the
	// presentation defaults. The canvas carries it because the pin is a
	// run-level render choice this function already receives; the overlay
	// compiler applies it after the presentation pass.
	EditorialBulletStyles []scriptpkg.EditorialBulletStyle
	// MotionSeed is the per-render entropy for automatic motion rotation,
	// carried from the request. Empty preserves historical plan-identity
	// sampling; a fresh value per render rotates every lane.
	MotionSeed   string
	ImageMotions []string
	// ImageWithTextMotions is the run-level pool for captioned images; empty
	// keeps the certified full seeded catalog.
	ImageWithTextMotions []string
	EntityImageMotions   []string
	// EntityCaptionMotions is the run-level caption pool carried from the
	// request (empty = the certified automatic pool). It lives here because
	// the canvas is the run-level render context this function already
	// receives; assignment validates the ids fail-closed.
	EntityCaptionMotions []string
	// AnimationDirectives è il contratto canonico v2 (P2-1): tipizzato per
	// scena/entità/elemento, con mode auto/prefer/exact.
	AnimationDirectives []scriptpkg.AnimationDirective
	// AnimationContractVersion must be >= 2 when directives are present.
	AnimationContractVersion int
	// AnimationCatalogDigest pinna la vista capacità runtime (P0-3).
	AnimationCatalogDigest        string
	RandomLightLeakOnClipStart    bool
	RandomLightLeakOnOverlayStart bool
	RandomImageEffects            bool

	MapType            string
	MapCameraAnimation string
	MapLabelAnimation  string
	MapAnimation       string
	MapLevel           string
	// MapPresentation is the RESOLVED unified map configuration; when set it
	// also owns the map-grouping policy fed to the planner.
	MapPresentation *scriptpkg.MapPresentation
	// HeavyPhrasePriority splits the phrase lane by editorial weight (goal E2):
	// phrases at or above this priority get a prominent certified entrance, the
	// rest keep the calm rotation. Zero disables the split. The runner fills in
	// the production default when the request carries none.
	HeavyPhrasePriority float64
	// MaxPhraseOverlays overrides the run-level grounded-phrase ceiling for
	// this render. It is caller-supplied (request max_phrase_overlays); zero
	// keeps the certified default (capabilityoverlay.MaxPhraseOverlaysPerRun).
	MaxPhraseOverlays        int
	MaxPhrasesPerScene       int
	MaxShortPhrasesPerScene  int
	MaxLongPhrasesPerScene   int
	PhraseMotionFamilyPolicy string
	MaxOverlaysPerScene      int
	// Coverage pacing (ITCLOSE-05). MaxGapMS is the longest uncovered interval
	// the planner may leave; GapCooldownMS is the minimum distance between a
	// promoted card and its neighbours; CoverageMinPercent is the editorial
	// target; PhrasePerMinute derives the phrase ceiling from the plan duration
	// instead of a fixed number a long video cannot reach. Zero keeps the
	// editorial defaults (25 s, 1.2 s, 25%, fixed budget).
	MaxGapMS           int64
	GapCooldownMS      int64
	CoverageMinPercent float64
	PhrasePerMinute    float64
	// MaxMapOverlays is the caller-selected run-level cap; zero keeps the
	// certified default.
	MaxMapOverlays int
	MapsOnly       bool
	// MaxImageOverlays overrides the run-level image ceiling; zero keeps the
	// certified default (capabilityoverlay.MaxImageOverlaysPerRun).
	MaxImageOverlays int
	// EditorialDensity is the SINGLE editorial budget control: minimal,
	// balanced (default) or dynamic. It derives the caps only where the caller
	// left them unset, so the historical explicit caps remain precise user
	// overrides. Unknown values fail closed at plan compilation.
	EditorialDensity string
	// RequireEntityImages makes the entity-image expectation originate in the
	// request policy, even when no entity_image overlay was successfully built.
	RequireEntityImages bool
	// StrictEntityImageRequirement is the request-level opt-in for rejecting
	// text-only identity cards. It is separate from RequireEntityImages, which
	// also arms the ordinary image preflight for enabled image lanes.
	StrictEntityImageRequirement bool
	EntityImagesRequireDrive     bool
	RequiredEntityTypes          []string
	// OverlayGroupLimits carries the per-group caps (see overlay_group_limits).
	OverlayGroupLimits      map[string]int
	AnimationCounts         map[string]int
	OverlayCategories       map[scriptpkg.OverlayCategory]scriptpkg.Toggle
	OverlayCategorySegments []scriptpkg.ScriptSegment
	// EntityStyleID pins the entity-card composition family for generated
	// entity cards (channel profile or explicit job choice). Empty keeps the
	// certified "random" selector; the planner validates fail-closed.
	EntityStyleID         string
	EntityBadgeColor      string
	DisableNumberOverlays bool
	// DisableRecapOverlays is the kill-switch for automatic recap cards
	// (recap_plan.go). False by default: recaps ride the certified quote
	// primitive at chapter boundaries unless explicitly disabled.
	DisableRecapOverlays bool
	// DisableChartOverlays is the kill-switch for automatic bar charts
	// (chart_plan.go). False by default.
	DisableChartOverlays bool
	// DisableEditorialOverlays skips the automatic scene_title/scene_bullet
	// projection so operator-supplied grounded phrases keep the run budget
	// (catalog runs). False by default.
	DisableEditorialOverlays bool
	// EnableCharts is the explicit opt-in for chart overlays. Charts render
	// only when this is true and DisableChartOverlays is false.
	EnableCharts bool
}

// GoldenOverlayCanvas is the validated golden canary canvas (1280×720,
// 30/1 FPS, 5 seconds of job) — the same canvas the cross-repo canary renders.
// Production runners derive from the AssemblyReadyVideoContract (1920×1080 @ 24/1).
var GoldenOverlayCanvas = OverlayCanvasSpec{Width: 1280, Height: 720, FPSNum: 30, FPSDen: 1}

func (c OverlayCanvasSpec) WithDefaults() OverlayCanvasSpec {
	if c.Width <= 0 || c.Height <= 0 || c.FPSNum <= 0 || c.FPSDen <= 0 {
		// Production default: derived from the AssemblyReadyVideoContract
		// (1920×1080 @ 24/1). Golden/certification paths use GoldenOverlayCanvas
		// explicitly. Preserve all caller-owned semantic fields: the old
		// replacement silently dropped Background and Style whenever the
		// production canvas dimensions were left at zero.
		c.Width, c.Height, c.FPSNum, c.FPSDen = kernelmedia.CanonicalWidth, kernelmedia.CanonicalHeight, kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen
	}
	return c.applyEditorialDensity()
}

const (
	editorialDensityMinimal  = "minimal"
	editorialDensityBalanced = "balanced"
	editorialDensityDynamic  = "dynamic"
)

// ValidateOverlayEditorialDensity fails closed on an unknown preset. It is
// called by both the v2 request builder and the legacy fixture projection so a
// typo never silently falls back to the balanced defaults.
func ValidateOverlayEditorialDensity(c OverlayCanvasSpec) error {
	switch normalizeEditorialDensity(c.EditorialDensity) {
	case "", editorialDensityMinimal, editorialDensityBalanced, editorialDensityDynamic:
		return nil
	default:
		return fmt.Errorf("overlay plan: editorial_density %q must be minimal, balanced or dynamic", c.EditorialDensity)
	}
}

func normalizeEditorialDensity(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// applyEditorialDensity lowers the operator-facing preset into the four
// editorial ceilings. Explicit per-run caps win: the preset only fills zeros.
// The phrase cap is always clamped to the certified hard limit.
func (c OverlayCanvasSpec) applyEditorialDensity() OverlayCanvasSpec {
	switch normalizeEditorialDensity(c.EditorialDensity) {
	case editorialDensityMinimal:
		if c.MaxPhraseOverlays <= 0 {
			c.MaxPhraseOverlays = 3
		}
		if c.MaxImageOverlays <= 0 {
			c.MaxImageOverlays = 4
		}
		if c.MaxMapOverlays <= 0 {
			c.MaxMapOverlays = 1
		}
		if c.MaxOverlaysPerScene <= 0 {
			c.MaxOverlaysPerScene = 1
		}
	case editorialDensityDynamic:
		if c.MaxPhraseOverlays <= 0 {
			c.MaxPhraseOverlays = 10
		}
		if c.MaxImageOverlays <= 0 {
			c.MaxImageOverlays = 12
		}
		if c.MaxMapOverlays <= 0 {
			c.MaxMapOverlays = 2
		}
		if c.MaxOverlaysPerScene <= 0 {
			c.MaxOverlaysPerScene = 3
		}
	}
	if c.MaxPhraseOverlays > capabilityoverlay.MaxPhraseOverlaysHardLimit {
		c.MaxPhraseOverlays = capabilityoverlay.MaxPhraseOverlaysHardLimit
	}
	return c
}

func OverlayBackgroundFromPayload(src *scriptpkg.OverlayBackgroundSpec) *capmodel.OverlayBackground {
	return capabilityoverlay.BackgroundFromPayload(src)
}

func EffectiveImageStyle(style *scriptpkg.OverlayImageStyleSpec) *scriptpkg.OverlayImageStyleSpec {
	effective := &scriptpkg.OverlayImageStyleSpec{
		// Plain photo overlays render full-bleed: a default border covers
		// edge pixels and a default radius crops corners, so both default
		// to zero. Explicit payload styles still win via the merge below.
		Border: &scriptpkg.OverlayImageBorder{Width: 0, Color: "#111827", Radius: float64Pointer(0)},
		Shadow: &scriptpkg.OverlayShadowSpec{Enabled: false, Color: "#000000", Opacity: float64Pointer(0),
			Blur: float64Pointer(0), Offset: []float64{0, 0}},
	}
	if style == nil {
		return effective
	}
	copy := *style
	if copy.Border == nil {
		copy.Border = effective.Border
	}
	if copy.Shadow == nil {
		copy.Shadow = effective.Shadow
	}
	return &copy
}

func float64Pointer(value float64) *float64 { return &value }

func IsImageOverlayItem(item capmodel.OverlayItem) bool {
	return capabilityoverlay.IsAssetImageOverlayItem(item)
}

func ApplyOverlayImageStyle(item *capmodel.OverlayItem, style *scriptpkg.OverlayImageStyleSpec) {
	capabilityoverlay.ApplyImageStyle(item, EffectiveImageStyle(style))
}

// ── Overlay category filter (merged from overlay_category_filter.go) ──
//
// Merged here to keep the registered scripts hotspot at its committed
// baseline: the filter is canvas policy (it reads OverlayCanvasSpec) and
// this file is its cohesive home. No behaviour change.

// Merged here to keep the registered scripts hotspot at its committed
// baseline: group capping reads the canvas OverlayGroupLimits and the
// canvas helpers above. No behaviour change.

// Overlay group keys accepted by the group-limit validation.
const (
	overlayGroupMaps             = "maps"
	OverlayGroupShortPhrases     = "short_phrases"
	OverlayGroupLongPhrases      = "long_phrases"
	overlayGroupEntitiesWithText = "entities_with_text"
	overlayGroupLocations        = "locations"
	OverlayGroupImages           = "images"
	overlayGroupBullets          = "bullets"
	// overlayGroupDates caps the number/date card lane. Date cards are easy to
	// extract and otherwise crowd out the entity/image lanes an editorial run
	// actually asked for. The group is opt-in: an absent key preserves the
	// historical per-scene MaxNumbers behavior.
	overlayGroupDates = "dates"
)

// CloneOverlayGroupLimits copies the payload's per-group caps. The caps are
// enforced by the v2 planner (admission.rs) and validated there on compile; Go
// only transports them, so this file carries no second classifier, no budget
// pass and no group-key allowlist of its own (OVL-03 removed the retired ones).
func CloneOverlayGroupLimits(src map[string]int) map[string]int {
	if src == nil {
		return nil
	}
	dst := make(map[string]int, len(src))
	for key, value := range src {
		dst[key] = value
	}
	return dst
}
