// Package script — generation_envelope.go defines the canonical
// top-level request envelope for all script generation. It replaces
// the fragmented per-endpoint request types with a single contract.
//
//	GenerationEnvelopeV2 → [{GenerationItemV2 → SourceSpec + ScriptSpec + OutputSpec}]
//
// A single-item envelope maps to the unified /generate flow.
// A multi-item envelope maps to batch generation.
//
// No durable field uses any, any, or map[string]any.
package script

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptdetail "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/detail"
)

// GenerationEnvelopeV2 is the canonical top-level request for all
// script generation. The worker unpacks the envelope, normalizes
// each item via the shared precedence chain, and executes them
// through the unified pipeline:
//
//	normalize → validate → resolve source → build plan → generate → postprocess → result
type GenerationEnvelopeV2 struct {
	// Version is the envelope schema version. Always 2 for V2.
	Version int `json:"version"`

	// Preset records the endpoint variant for default application:
	//   "custom"       — caller filled every flag explicitly
	//   "with_images"  — scene-image sizing defaults
	//   "full_media"   — voiceover ON when the caller left it unset
	//   "catalog"      — source.kind=catalog
	//   "search"       — source.kind=search
	//
	// Empty is accepted and behaves like custom. Every other value fails
	// closed (see Validate): an unknown variant used to be accepted and did
	// nothing at all. Batch generation is a multi-item envelope, not a preset.
	Preset Preset `json:"preset"`

	// CorrelationID is an optional tracing identifier propagated
	// through logs and job metadata.
	CorrelationID string `json:"correlation_id,omitempty"`

	// ForceRefresh bypasses the idempotency store and active-key
	// dedup for this envelope. When true, a brand-new script.generate
	// job is always enqueued, even if the same Idempotency-Key has
	// an active or completed record.
	ForceRefresh bool `json:"force_refresh,omitempty"`

	// InvalidationScope bypasses only the named artifact caches. Empty keeps
	// every cache active. It is distinct from ForceRefresh, which bypasses
	// every cache. Allowed values: tts, render, audio_master, final_assembly,
	// assets.
	InvalidationScope []string `json:"invalidation_scope,omitempty"`

	// AllowScriptOverlap is the explicit operator override for a deliberate
	// remake: the preflight duplicate gate reports the overlap as a warning
	// instead of refusing the run. It requires ScriptOverlapAuthorization so
	// every use records who authorized it, why and which earlier script/job is
	// the reference. It never disables the gate silently.
	AllowScriptOverlap bool `json:"allow_script_overlap,omitempty"`
	// ScriptOverlapAuthorization is the audit proof required when
	// AllowScriptOverlap is true. Operator, Reference and Reason must be
	// non-empty; AuthorizedAt is optional RFC3339 UTC.
	ScriptOverlapAuthorization *ScriptOverlapAuthorization `json:"script_overlap_authorization,omitempty"`

	// FinalJob marks this generation as requesting the final-render handoff.
	// The complete final video is Master-owned, so a final job ALWAYS hands off
	// and the local join never runs; false keeps the local-only workflow.
	//
	// There is deliberately ONE flag. The former final_job_remote duplicate
	// expressed "hand off even though the local lane could", which is already
	// what final_job=true does — two booleans for one decision, where a payload
	// setting only the duplicate behaved like neither.
	FinalJob bool `json:"final_job,omitempty"`

	// PublishingTargets names the social destinations that must receive the
	// final composite. It is a separate responsibility from a channel profile:
	// the profile decides how the video looks, the targets decide where the
	// finished file is delivered. Empty keeps the run render-only, and a
	// non-empty list is only valid together with FinalJob, because the Master
	// owns the composite that would be published.
	PublishingTargets []PublishingTarget `json:"publishing_targets,omitempty"`
	// PublicationMetadata is the social metadata applied to every target in
	// this envelope. One composite is published once per destination, so a
	// per-destination title would silently describe the same file two ways.
	// Per-channel differences belong to the delivery provider's defaults.
	PublicationMetadata *PublicationMetadata `json:"publication_metadata,omitempty"`

	// Items is the list of generation items. Must contain at least
	// one entry. For single-item generation, use one item. For
	// batch generation, use multiple items — each is independently
	// normalized, resolved, generated, and postprocessed.
	Items []GenerationItemV2 `json:"items"`
}

// ScriptOverlapAuthorization records the operator proof for an explicit
// script overlap override. It is persisted with the request and reported by
// preflight so an override cannot be a silent boolean.
type ScriptOverlapAuthorization struct {
	Operator     string `json:"operator"`
	Reference    string `json:"reference"`
	Reason       string `json:"reason"`
	AuthorizedAt string `json:"authorized_at,omitempty"`
}

// Invalidation scope names accepted by `invalidation_scope`.
const (
	InvalidationScopeTTS           = "tts"
	InvalidationScopeRender        = "render"
	InvalidationScopeAudioMaster   = "audio_master"
	InvalidationScopeFinalAssembly = "final_assembly"
	InvalidationScopeAssets        = "assets"
)

// IsKnownInvalidationScope reports whether scope is an accepted targeted
// cache-invalidation target.
func IsKnownInvalidationScope(scope string) bool {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case InvalidationScopeTTS, InvalidationScopeRender, InvalidationScopeAudioMaster,
		InvalidationScopeFinalAssembly, InvalidationScopeAssets:
		return true
	default:
		return false
	}
}

// PublishingTarget is one social destination of a final composite. A caller
// locates it either by the opaque destination id its provider assigned
// (DestinationID) or by the human selection the publishing catalog exposes
// (WorkspaceID + Platform + ChannelName); the handoff resolves the latter into
// the former before the Master's delivery plan is built. Keeping both shapes
// in ONE type means a payload cannot describe half a destination.
type PublishingTarget struct {
	WorkspaceID   int64  `json:"workspace_id,omitempty"`
	Platform      string `json:"platform,omitempty"`
	ChannelName   string `json:"channel_name,omitempty"`
	DestinationID string `json:"destination_id,omitempty"`
}

// PublicationMetadata is the metadata of one publication. Its limits are the
// provider's, not this pipeline's: a title or tag list YouTube rejects is
// rejected here, before a render is paid for.
type PublicationMetadata struct {
	Title         string   `json:"title,omitempty"`
	Description   string   `json:"description,omitempty"`
	PrivacyStatus string   `json:"privacy_status,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

// GenerationItemV2 is a single generation request within an envelope.
// Each item declares its source, script parameters, output options,
// and identity independently. This independence allows a batch
// envelope to mix text-only, clip-based, catalog, and search items
// in a single request.
type GenerationItemV2 struct {
	// ID is an optional caller-assigned identifier for correlating
	// results. When non-empty, the matching GenerationResult
	// carries the same ID.
	ID string `json:"id,omitempty"`
	// EpisodeRevision is the explicit editorial revision of this episode.
	// Empty defaults to "1". A technical retry keeps the same revision and
	// approved text; a new editorial revision is compared as new content by
	// the duplicate-overlap gate.
	EpisodeRevision string `json:"episode_revision,omitempty"`
	// OverlayCategories is the item-level default for scene category toggles.
	// Per-segment settings inherit these values unless explicitly overridden.
	OverlayCategories map[OverlayCategory]Toggle `json:"overlay_categories,omitempty"`
	// OverlayImages are explicit scene-bound stills for the overlay planner;
	// they are independent of video stock bindings and media-provider search.
	OverlayImages []OverlayImageAsset `json:"overlay_images,omitempty"`

	// ── Identity ──────────────────────────────────────────────────────
	Title string `json:"title,omitempty"`
	// Project is the explicit artifact-routing namespace. It is resolved at
	// ingress and propagated unchanged to every published artifact.
	Project string `json:"project,omitempty"`
	// ChannelID is the editorial channel this item is produced FOR (the
	// canonical YouTube channel id, or any operator-defined channel key).
	//
	// It is optional and selection-only: when present it names a channel
	// profile (config/channel_profiles.yaml, loaded at composition time) that
	// fills the subtitle, watermark, overlay-style, SFX and phrase-motion
	// choices the caller left BLANK. An explicit caller value always wins, an
	// empty ChannelID selects no profile, and a channel without a profile is
	// not an error — channels are open-ended, profiles are curated.
	ChannelID   string          `json:"channel_id,omitempty"`
	Language    string          `json:"language,omitempty"`
	Tone        string          `json:"tone,omitempty"`
	Style       string          `json:"style,omitempty"`
	Model       string          `json:"model,omitempty"`
	ModelAuto   bool            `json:"-"`
	Translation TranslationSpec `json:"translation,omitempty"`

	// MediaMode explicitly selects the media contract for this item.
	// Mixed media is never inferred from the presence of references.
	MediaMode MediaMode `json:"media_mode,omitempty"`
	// AllowOriginalSourceClipFallback lets this item use a physically resolved,
	// certified source clip in the final composite when no localized render is
	// available. It never permits unresolved IDs or uncertified asset bytes.
	AllowOriginalSourceClipFallback bool `json:"allow_original_source_clip_fallback,omitempty"`

	// ── Source ────────────────────────────────────────────────────────
	// Source declares where the generation input comes from.
	// Must have a valid Type and the corresponding fields populated.
	Source SourceSpec `json:"source"`

	// ── Script parameters ─────────────────────────────────────────────
	// ScriptParams controls HOW the script is generated (sizing,
	// prompt versioning). The field is named ScriptParams, not Script,
	// to avoid shadowing the package name (a Go footgun — any method
	// added to GenerationItemV2 wouldn't be able to reference
	// script.SomeType).
	//
	// All fields are optional; the normalizer fills in defaults.
	ScriptParams ScriptSpec `json:"script_params,omitempty"`

	// ── Output options ────────────────────────────────────────────────
	// Output declares WHAT post-generation artifacts to produce.
	// Every postprocessor is opt-in.
	Output OutputSpec `json:"output,omitempty"`

	// OverlayBackground optionally selects the full-canvas background used by
	// the Chronon overlay render. It is deliberately separate from audio
	// background_music: this is a visual pixel-layer choice.
	OverlayBackground *OverlayBackgroundSpec `json:"overlay_background,omitempty"`
	// OverlayStyle applies the same explicit visual overrides to generated
	// phrase/word/image overlays. It is transport-only; Chronon's preset
	// registry remains the source of defaults.
	OverlayStyle *OverlayStyleSpec `json:"overlay_style,omitempty"`
	// ChapterOverlay declares the scene-opening chapter policy: mode
	// (off/auto/explicit/chapter_only), style family, card duration, grounding
	// and the authored titles. Omitting it keeps the automatic, transcript-
	// grounded chapter extraction. The rules are the shared
	// `editorial_composition.v1` chapter rules and are validated at ingress.
	ChapterOverlay *ChapterOverlaySpec `json:"chapter_overlay,omitempty"`
	// EditorialBulletStyles pins the font and entrance motion of individual
	// projected editorial bullets, keyed by scene (a scene keeps at most one
	// bullet). Entries are validated fail-closed at the compile boundary;
	// omitting the block keeps the presentation defaults for every bullet.
	EditorialBulletStyles []EditorialBulletStyle `json:"editorial_bullet_styles,omitempty"`
	// These three scalar fields are decode tombstones for retired V2 spellings.
	// New map settings belong to MapPresentation; ingress rejects these keys
	// with their concrete JSON path.
	MapType            string `json:"map_type,omitempty"`
	MapCameraAnimation string `json:"map_camera_animation,omitempty"`
	MapLabelAnimation  string `json:"map_label_animation,omitempty"`
	// MapAnimation is the restricted legacy composition vocabulary retained
	// separately from the retired scalar basemap/camera/label fields.
	MapAnimation string `json:"map_animation,omitempty"`
	// MapPresentation is the ONE map configuration contract: minimal intent in,
	// fully resolved presentation out (the registry and the animation selector
	// resolve the rest). When present it replaces the four legacy map_* fields
	// above — mixing both spellings fails closed instead of guessing a winner.
	MapPresentation *MapPresentationSpec `json:"map_presentation,omitempty"`
	// ShortPhraseMotion pins one certified short-phrase motion for every
	// 1-5-word phrase. A pin bypasses the seeded per-word rotation; invalid or
	// lane-incompatible ids fail closed at plan compilation. Empty keeps the
	// registry's per-word buckets.
	ShortPhraseMotion string   `json:"short_phrase_motion,omitempty"`
	ImageMotions      []string `json:"image_motions,omitempty"`
	// ImageWithTextMotions narrows the certified pool used when an image
	// carries a caption. Empty keeps the runtime's seeded full catalog.
	ImageWithTextMotions []string `json:"image_with_text_motions,omitempty"`
	EntityImageMotions   []string `json:"entity_image_motions,omitempty"`
	// EntityCaptionMotions is the optional run-level caption pool for
	// automatic entity-caption assignment. Empty keeps the certified
	// camera-safe automatic pool. Entries must name automatic-pool motions.
	EntityCaptionMotions []string `json:"entity_caption_motions,omitempty"`
	// AnimationDirectives è il contratto canonico tipizzato (P2-1, v2).
	// Precedenza: exact elemento > exact scena > prefer richiesta > profilo
	// canale > auto. Richiede AnimationContractVersion >= 2; exact
	// incompatibile = errore, mai fallback. I campi legacy non vengono
	// normalizzati.
	AnimationDirectives []AnimationDirective `json:"animation_directives,omitempty"`
	// AnimationContractVersion pinna il contratto (P2-6): 0/1 = legacy
	// ritirato (fallisce se arrivano direttive legacy),
	// 2 = canonico risolto prima del seal con provenance.
	AnimationContractVersion int `json:"animation_contract_version,omitempty"`
	// AnimationCatalogDigest pinna la vista capacità runtime versionata (P0-3).
	AnimationCatalogDigest string `json:"animation_catalog_digest,omitempty"`
	// RandomLightLeakOnClipStart emits a short, deterministic LIGHT_LEAK overlay
	// at the beginning of each real video clip segment. Image-overlay light
	// leaks can be selected through an image animation directive. Pair with
	// audio.random_sfx_on_clip_start or explicit audio.sound_effects for sound.
	RandomLightLeakOnClipStart bool `json:"random_light_leak_on_clip_start,omitempty"`
	// ClipEffects is the per-cut SFX/transition selection contract (CF-04).
	// Omitting it preserves the legacy overlay_group_sfx / random_light_leak
	// behaviour byte-for-byte.
	ClipEffects *ClipEffectsConfig `json:"clip_effects,omitempty"`
	// ClipSilenceEdges is the optional source-edge silence policy (CF-03).
	ClipSilenceEdges *ClipSilenceEdgesSpec `json:"clip_silence_edges,omitempty"`
	// RandomLightLeakOnOverlayStart emits a deterministic short leak at each
	// finalized visual overlay's start.
	RandomLightLeakOnOverlayStart bool `json:"random_light_leak_on_overlay_start,omitempty"`
	// RandomLightLeakOnOverlayEnd emits the same deterministic leak anchored to
	// each finalized visual overlay's last visible frame, so the overlay closes
	// on a light-leak exit transition instead of appearing only on entrance.
	RandomLightLeakOnOverlayEnd bool `json:"random_light_leak_on_overlay_end,omitempty"`
	// RandomImageEffects decorates each image overlay with a deterministic
	// yes/no draw and, when drawn, one EffectsPack-derived light effect
	// (ChrononTemplate's twenty procedural looks mapped to native wire
	// effects) applied at runtime on top of the image's entrance animation.
	// Retries of the same job replay the same decorations; different images
	// and jobs vary.
	RandomImageEffects bool `json:"random_image_effects,omitempty"`
	// PhraseMotionFamily optionally restricts phrase motion selection to a
	// certified family. With no explicit family the runtime rotates through the
	// registry's per-word buckets.
	PhraseMotionFamily string `json:"phrase_motion_family,omitempty"`
	// DateMotionFamily optionally restricts date-card motion selection to one
	// certified ChrononTemplate date family. Empty or "auto" keeps the full
	// certified date pool; "typewriter" selects the ten date_typewriter_*
	// presets, "didone" the date_didone_* presets, and "date_v1" the classic
	// presets. Unknown families fail closed at plan compilation.
	DateMotionFamily string `json:"date_motion_family,omitempty"`
	// MetricMotionFamily narrows metric-card motion selection to a certified family.
	MetricMotionFamily string `json:"metric_motion_family,omitempty"`
	// MotionSeed is the per-render entropy for automatic motion rotation
	// (phrases, short phrases, images, captions, entity styles).
	// BuildGenerateRequest fills an empty value from the job idempotency key,
	// so a new submission rotates the certified catalogs while a retry of the
	// same job reuses the same key and replays identically. An explicit value
	// remains authoritative; an empty key keeps the historical
	// plan/video/project-derived default.
	MotionSeed string `json:"motion_seed,omitempty"`
	// MaxPhraseOverlays sets the requested run-level ceiling for grounded
	// phrase overlays. A positive value may lower or raise the default, but
	// runtime caps it at overlay.MaxPhraseOverlaysHardLimit; zero or omitted
	// keeps overlay.MaxPhraseOverlaysPerRun. Dedup and semantic ranking still
	// run first, and the effective limit is reported in the phrase budget.
	MaxPhraseOverlays        int    `json:"max_phrase_overlays,omitempty"`
	MaxPhrasesPerScene       int    `json:"max_phrases_per_scene,omitempty"`
	MaxShortPhrasesPerScene  int    `json:"max_short_phrases_per_scene,omitempty"`
	MaxLongPhrasesPerScene   int    `json:"max_long_phrases_per_scene,omitempty"`
	PhraseMotionFamilyPolicy string `json:"phrase_motion_family_policy,omitempty"`
	// MaxOverlaysPerScene caps the rendered overlay items in each scene.
	// Zero retains the established scene budget.
	MaxOverlaysPerScene int `json:"max_overlays_per_scene,omitempty"`
	// MapsOnly keeps runtime-resolved map overlays and removes all image,
	// phrase, number, and other editorial overlay items from the render plan.
	MapsOnly bool `json:"maps_only,omitempty"`
	// MaxMapOverlays sets the run-level ceiling for runtime map overlays.
	// Zero keeps the certified default.
	MaxMapOverlays int `json:"max_map_overlays,omitempty"`
	// MaxImageOverlays sets the run-level ceiling for image overlays. A
	// positive value is honored; zero keeps the certified default.
	MaxImageOverlays int `json:"max_image_overlays,omitempty"`
	// EditorialGatePolicy overrides the server default for this item's sealed
	// plan. Supported values are warn and strict; empty uses the server policy.
	EditorialGatePolicy string `json:"editorial_gate_policy,omitempty"`
	// EditorialAcceptanceProfile opts into versioned constraints evaluated on
	// visible plan leaves before render work can start.
	EditorialAcceptanceProfile string `json:"editorial_acceptance_profile,omitempty"`
	// MinVisualMomentsPerScene asks the editorial gate to enforce an expanded
	// moment count for every scene. Zero leaves the general gate unchanged.
	MinVisualMomentsPerScene int `json:"min_visual_moments_per_scene,omitempty"`
	// EditorialDensity selects one coherent editorial budget preset:
	// "minimal", "balanced" (default when omitted) or "dynamic". It fills
	// only the per-kind caps the caller left at zero; explicit
	// max_*_overlays / max_overlays_per_scene values remain authoritative.
	// Unknown values fail closed at plan compilation.
	EditorialDensity string `json:"editorial_density,omitempty"`
	// OverlayGroupLimits sets a per-group maximum of rendered overlays. Keys:
	// maps, short_phrases, long_phrases, entities_with_text, images. A key
	// present with 0 disables that group; a positive value caps it (and may
	// raise the maps/images/phrase budgets above the certified defaults); an
	// absent key keeps the full certified behaviour for that group.
	OverlayGroupLimits map[string]int `json:"overlay_group_limits,omitempty"`
	// AnimationCounts sets the maximum distinct styles rotated within each
	// overlay subfamily. Keys match runtime use-case IDs (images, entities,
	// entity_caption, important_phrase, short_important_phrase, one_map,
	// two_maps, metric_stat, timeline_date, or a specific image composition).
	// Omitted subfamilies rotate the FULL certified catalog (every entrance
	// stays available, so long runs never collapse onto the same handful of
	// motions); positive values cap the rotating window to the available
	// catalog. Chain tuning rides here too: chain_gap_ms / chain_enabled opt
	// into fusing nearby overlays into single multi-animation chain items,
	// chain_max_segments bounds them, chain_handoff_ms sets the segment gap
	// (zero abuts), chain_camera 1..4 selects a certified image-chain camera pan
	// (0/omitted keeps the fly-under handoff), chain_disabled forces legacy
	// items.
	AnimationCounts map[string]int `json:"animation_counts,omitempty"`
	// EntityStyleID pins the RenderingGen entity-card composition family for
	// every generated entity card in this item: "random" (default, full 25
	// Apple Spatial registry), a tag selector (badge, camera, side,
	// typewriter, testo_sotto, premium_random_v1) or one 01..25 variant.
	// Invalid selectors fail closed at plan compilation.
	EntityStyleID         string `json:"entity_style_id,omitempty"`
	DisableNumberOverlays bool   `json:"disable_number_overlays,omitempty"`
	DisableRecapOverlays  bool   `json:"disable_recap_overlays,omitempty"`
	DisableChartOverlays  bool   `json:"disable_chart_overlays,omitempty"`
	// DisableEditorialOverlays skips the automatic scene_title/scene_bullet
	// projection so operator-supplied grounded phrases keep the run budget
	// (motion-catalog runs). False by default.
	DisableEditorialOverlays bool `json:"disable_editorial_overlays,omitempty"`
	// DisableEditorialEnrichment skips the Rust editorial enrichment batch
	// (phrase impact + semantic planner view) for this item. It is the COMPUTE
	// opt-out, distinct from the projection switch above: the run stops paying
	// the batch (14-126 s measured on the De Gennaro/Contorno jobs) and, because
	// the semantic production plan is a product of that same batch, the
	// semantic search batch has nothing to search and is skipped too. The cost
	// is explicit: no scene highlights means no automatic scene titles/bullets.
	// False by default, so omission keeps the certified editorial behaviour.
	DisableEditorialEnrichment bool `json:"disable_editorial_enrichment,omitempty"`
	// EnableCharts is the explicit opt-in for chart overlays. Charts render
	// only when this is true and DisableChartOverlays is false; the default
	// (false) means no chart is ever planned.
	EnableCharts bool `json:"enable_charts,omitempty"`
	// EnableEditorialCompositions explicitly opts this render into planner
	// composition sidecars. They remain off by default.
	EnableEditorialCompositions bool `json:"enable_editorial_compositions,omitempty"`
	// HeavyPhrasePriority overrides the editorial-weight threshold that splits
	// the phrase lane: items at or above it take the prominent-motion lane
	// instead of the caller-pool rotation. Zero keeps the certified default.
	// Motion-catalog runs pin it unreachable so every phrase rotates the
	// requested pool exactly (a heavy-boosted phrase would otherwise leave
	// the pool and the no-repeat guard would substitute an outside motion).
	HeavyPhrasePriority float64 `json:"heavy_phrase_priority,omitempty"`

	// Audio configures the audio execution mode (audio.mode) plus the
	// editorial audio intent block (mix_policy, background_music,
	// sound_effects) for this generate item. Batch items may choose
	// independently.
	Audio AudioOutputConfig `json:"audio,omitempty"`

	// Docs is the RETIRED Google Docs publication request. It survives as a
	// JSON-decoded tombstone so a stale envelope is recognised and rejected
	// fail-closed instead of being silently ignored (NO-FAKE-AVAILABILITY).
	// It is kept separate from Output so document creation is never inferred
	// from unrelated output options.
	Docs DocumentsSpec `json:"docs,omitempty"`

	// ── Media plan ────────────────────────────────────────────────────
	// MediaPlan declares which visual media should accompany the
	// generated script. It is separate from SourceSpec because it
	// describes media assets, not narrative content.
	MediaPlan media.MediaPlanSpec `json:"media_plan,omitempty"`

	// VideoMetadata contains caller-provided YouTube metadata.
	// When present, these values are used directly and the metadata
	// generator must not be called.
	VideoMetadata *VideoMetadata `json:"video_metadata,omitempty"`

	// Intro is an optional protected fixed-media section prepended verbatim.
	// It is not sent to the LLM, translated, synthesized, or replaced by
	// generated media. Clip IDs and playback policy are authoritative.
	Intro *FixedSection `json:"intro,omitempty"`

	// Outro is an optional protected fixed-media section appended verbatim.
	// It follows the same authoritative playback contract as Intro.
	Outro *FixedSection `json:"outro,omitempty"`
}

// TranslationSpec optionally pins the scene-translation provider, model, and
// per-job call concurrency. It does not affect BrainRust entity extraction.
type TranslationSpec struct {
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	Concurrency int    `json:"concurrency,omitempty"`
}

// AnimationDirectiveMode è il contratto canonico auto/prefer/exact (§4).
// auto: scelta compatibile riproducibile; prefer: prova richiesta con fallback
// autorizzato; exact: usa esattamente la scelta o errore (mai sostituzione
// silenziosa da no-repeat/sampler/composizione).
type AnimationDirectiveMode string

const (
	AnimationDirectiveAuto   AnimationDirectiveMode = "auto"
	AnimationDirectivePrefer AnimationDirectiveMode = "prefer"
	AnimationDirectiveExact  AnimationDirectiveMode = "exact"
)

// AnimationDirectiveTarget distingue motion/composition/camera/label/map-treatment.
type AnimationDirectiveTarget string

const (
	AnimationTargetImportantPhrase AnimationDirectiveTarget = "important_phrase"
	AnimationTargetEntityImage     AnimationDirectiveTarget = "entity_image"
	AnimationTargetCaption         AnimationDirectiveTarget = "caption"
	AnimationTargetImage           AnimationDirectiveTarget = "image"
	AnimationTargetMapCamera       AnimationDirectiveTarget = "map_camera"
	AnimationTargetMapComposition  AnimationDirectiveTarget = "map_composition"
	AnimationTargetMapLabel        AnimationDirectiveTarget = "map_label"
	AnimationTargetDate            AnimationDirectiveTarget = "date"
	AnimationTargetMetric          AnimationDirectiveTarget = "metric"
)

// AnimationDirective è la rappresentazione canonica: dichiara scena,
// contenuto, entità opzionale, preferenza e parametri — mai il futuro item.ID.
type AnimationDirective struct {
	Scope    string                   `json:"scope"`
	SceneRef string                   `json:"scene_ref"`
	Target   AnimationDirectiveTarget `json:"target"`
	Mode     AnimationDirectiveMode   `json:"mode,omitempty"`
	MotionID string                   `json:"motion_id,omitempty"`
	Family   string                   `json:"family,omitempty"`
	// Content pins an exact directive to a visible text value when the same
	// scene contains several candidates for its target (for example, two dates).
	Content string `json:"content,omitempty"`
	// ChainSequenceID and SequenceIndex declare an ordered, exact chain. Every
	// member shares the ID and has a unique zero-based index. The planner must
	// preserve this order and the final Go seal verifies it on visible leaves.
	ChainSequenceID string `json:"chain_sequence_id,omitempty"`
	// Zero is the required first member of an exact chain, so it must survive
	// the Go → Rust JSON projection instead of being dropped by omitempty.
	SequenceIndex int            `json:"sequence_index"`
	Params        map[string]any `json:"params,omitempty"`
}

// AnimationContractVersion versiona il contratto risolto (P2-6).
// 0/1 = legacy ritirato: le direttive richiedono >= 2; 2 = canonico
// (direttive validate prima del seal + provenance, no resample).
const AnimationContractVersion = 2

// MapPresentationSpec is the unified map configuration contract: minimal
// intent in, resolved certified composition out. The field contract and its
// fail-closed resolution rules live in the script/detail leaf package; this
// alias keeps the parent package the single import surface.
type MapPresentationSpec = scriptdetail.MapPresentationSpec

// MapPresentation is the RESOLVED canonical map configuration. It is the only
// shape downstream owners consume.
type MapPresentation = scriptdetail.MapPresentation

// DefaultMaxPinsPerGroup is the certified renderer budget for one map group.
const DefaultMaxPinsPerGroup = scriptdetail.DefaultMaxPinsPerGroup

// OverlayBackgroundSpec is the script.generate payload shape for an
// optional visual overlay background. Image/video backgrounds identify one
// content-addressed asset; color backgrounds use RGBA components in [0,1].
type OverlayBackgroundSpec struct {
	Kind    string    `json:"kind"`
	Color   []float64 `json:"color,omitempty"`
	AssetID string    `json:"asset_id,omitempty"`
	URL     string    `json:"url,omitempty"`
	// LocalPath is an internal, verified cache path populated by the
	// composition-layer asset resolver. Callers normally provide AssetID;
	// the path never needs to cross the queue boundary.
	LocalPath string            `json:"local_path,omitempty"`
	SHA256    string            `json:"sha256,omitempty"`
	MediaType string            `json:"media_type,omitempty"`
	Fit       string            `json:"fit,omitempty"`
	Opacity   *float64          `json:"opacity,omitempty"`
	Loop      bool              `json:"loop,omitempty"`
	Style     *OverlayStyleSpec `json:"style,omitempty"`
}

// DocumentsSpec is the transport-level document publication configuration.
type DocumentsSpec struct {
	Enabled   bool     `json:"enabled"`
	Languages []string `json:"languages,omitempty"`
	FolderID  string   `json:"folder_id,omitempty"`
}

// FixedPlaybackAudioMode declares the authoritative audio source for a
// protected fixed-media section.
type FixedPlaybackAudioMode string

const (
	// FixedPlaybackOriginalClip keeps the clip's original audio authoritative;
	// it is never replaced by generated voiceover.
	FixedPlaybackOriginalClip FixedPlaybackAudioMode = "original_clip"
	// FixedPlaybackSilence keeps the fixed clip as video only. The canonical
	// final audio mix (for example, narration) remains authoritative.
	FixedPlaybackSilence FixedPlaybackAudioMode = "silence"
)

// FixedPlaybackPolicy is the explicit playback contract for fixed media.
// A zero policy normalizes to original_clip with a deterministic five-second
// editorial window, so the timeline compiler always receives a duration.
type FixedPlaybackPolicy struct {
	AudioMode   FixedPlaybackAudioMode `json:"audio_mode"`
	SourceInMS  int64                  `json:"source_in_ms,omitempty"`
	SourceOutMS int64                  `json:"source_out_ms,omitempty"`
	UseFullClip bool                   `json:"use_full_clip,omitempty"`
}

// DefaultFixedPlaybackDurationMS is the safe editorial window used when a
// fixed section omits both source endpoints. Callers can still request any
// other window explicitly.
const DefaultFixedPlaybackDurationMS int64 = 5000

// Normalize returns the canonical fixed playback policy.
func (p FixedPlaybackPolicy) Normalize() FixedPlaybackPolicy {
	if p.AudioMode == "" {
		p.AudioMode = FixedPlaybackOriginalClip
	}
	if p.SourceInMS == 0 && p.SourceOutMS == 0 && !p.UseFullClip {
		p.SourceOutMS = DefaultFixedPlaybackDurationMS
	}
	return p
}

// Valid reports whether the fixed playback policy is structurally valid.
// A zero-value policy is valid after normalization; a partial window must
// have both endpoints and a strictly positive duration.
func (p FixedPlaybackPolicy) Valid() bool {
	p = p.Normalize()
	if (p.AudioMode != FixedPlaybackOriginalClip && p.AudioMode != FixedPlaybackSilence) || p.SourceInMS < 0 || p.SourceOutMS < 0 {
		return false
	}
	if p.UseFullClip {
		return p.SourceOutMS == 0
	}
	if p.SourceOutMS == 0 {
		return p.SourceInMS == 0
	}
	return p.SourceOutMS > p.SourceInMS
}

// FixedSection is a protected intro/outro media section that bypasses the
// LLM and all generated-scene processors. ClipIDs are authoritative media
// bindings; DisplayText is optional visual/document text. DisplayText is never
// sent to TTS or the LLM, but it MAY be translated for subtitle/caption burn
// (Intro V2: SceneExecutionMode.AllowsDisplayTextTranslation) so localized
// renders burn translated captions. Playback explicitly selects original clip
// audio and a source window.
type FixedSection struct {
	// ClipIDs is the authoritative ordered clip binding for this section. Any
	// non-empty sequence is allowed, so an intro/outro can span as many
	// back-to-back clips as the caller needs.
	ClipIDs []string `json:"clip_ids,omitempty"`
	// Title is an optional human-readable title for the fixed section.
	Title string `json:"title,omitempty"`
	// DisplayText is optional text shown alongside the fixed media. It is not
	// narration and is never synthesized (no TTS) or sent to the LLM; it may be
	// translated for subtitle/caption burn (Intro V2).
	DisplayText string `json:"display_text,omitempty"`
	// Playback is the authoritative original-audio and source-window policy.
	Playback FixedPlaybackPolicy `json:"playback"`
	// Text is a poison-pill field: the legacy `text` narration alias was
	// removed in July 2026 because it reintroduced "speakable text" into a
	// section that must never reach the LLM or TTS. The field exists ONLY so
	// validation can reject legacy payloads with a precise error; it is never
	// read as content. Use display_text instead.
	Text string `json:"text,omitempty"`
}

// EffectiveDisplayText returns the visual text without inviting generated
// narration. There is no legacy fallback: display_text is the only text
// surface a fixed section carries.
func (f *FixedSection) EffectiveDisplayText() string {
	if f == nil {
		return ""
	}
	if text := strings.TrimSpace(f.DisplayText); text != "" {
		return text
	}
	return ""
}

// NormalizedPlayback returns the canonical playback policy for this section.
func (f *FixedSection) NormalizedPlayback() FixedPlaybackPolicy {
	if f == nil {
		return FixedPlaybackPolicy{AudioMode: FixedPlaybackOriginalClip}
	}
	return f.Playback.Normalize()
}

// NormalizedClipIDs returns trimmed, non-empty clip IDs for this section.
func (f *FixedSection) NormalizedClipIDs() []string {
	if f == nil {
		return nil
	}
	out := make([]string, 0, len(f.ClipIDs))
	for _, id := range f.ClipIDs {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// CloneFixedSection returns a deep copy of a FixedSection.
func CloneFixedSection(in *FixedSection) *FixedSection {
	if in == nil {
		return nil
	}
	out := *in
	if in.ClipIDs != nil {
		out.ClipIDs = append([]string(nil), in.ClipIDs...)
	}
	out.Playback = in.Playback.Normalize()
	return &out
}
