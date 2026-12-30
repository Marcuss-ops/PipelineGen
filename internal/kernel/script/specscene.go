package script

import (
	"fmt"
	"strings"

	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// SceneKind tags each scene with its primary visual treatment.
type SceneKind string

const (
	// SceneNarration — voiceover or on-screen narration with no
	// associated visual asset.
	SceneNarration SceneKind = "narration"

	// SceneIntro — introductory narration for the video.
	SceneIntro SceneKind = "intro"

	// SceneOutro — concluding narration / call-to-action for the video.
	SceneOutro SceneKind = "outro"

	// SceneClip — the scene is anchored to a selected YouTube clip.
	SceneClip SceneKind = "clip"

	// SceneStock — the scene is anchored to a direct stock binding.
	SceneStock SceneKind = "stock"

	// SceneImage — the scene is illustrated by an AI-generated image.
	SceneImage SceneKind = "image"

	// SceneMixed — the scene combines multiple visual elements
	// (e.g. clip overlaid with generated imagery).
	SceneMixed SceneKind = "mixed"
)

// Valid reports whether k is a known scene kind.
func (k SceneKind) Valid() bool {
	switch k {
	case SceneNarration, SceneIntro, SceneOutro, SceneClip, SceneStock, SceneImage, SceneMixed:
		return true
	}
	return false
}

// SpecSceneOutput is the structured scene breakdown embedded within
// ModelScriptOutputV1. Version tracks the specscene schema version
// (currently 1).
//
// JSON shape:
//
//	{
//	  "version": 1,
//	  "scenes": [
//	    { "id": "scene-1", "index": 0, "text": "...", "kind": "clip", "bindings": {...} }
//	  ]
//	}
type SpecSceneOutput struct {
	// Version is the specscene schema version. Currently 1.
	Version int `json:"version"`

	// Scenes is the ordered list of scenes. May be empty for pure
	// prose generation where no scene breakdown is expected.
	Scenes []SpecScene `json:"scenes"`

	// Render describes the requested materialization of the selected clips.
	// It is kept alongside the scene bindings so a generated script is
	// self-contained: consumers know that the referenced clips must be
	// recreated with the requested subtitles/watermark settings.
	Render VideoRenderSpec `json:"render,omitempty"`

	// VisualAssignments contains independent intro/post-segment timeline
	// selections alongside the per-scene bindings.
	VisualAssignments []media.VisualAssignment `json:"visual_assignments,omitempty"`
}

// Validate checks structural invariants on the specscene block.
//
// Rules:
//   - Version must be 1.
//   - Scene Indexes must be sequential (0..len-1).
//   - Scene IDs must be non-empty and unique.
//   - Every scene must pass its own Validate.
func (s *SpecSceneOutput) Validate() error {
	var details []string

	if s.Version != 1 {
		details = append(details,
			fmt.Sprintf("unsupported specscene version %d (expected 1)", s.Version))
	}

	seenIDs := make(map[string]int)        // id → first index
	seenSegmentIDs := make(map[string]int) // segment_id → first index
	for i := range s.Scenes {
		scene := &s.Scenes[i]

		// Scene-level validation.
		if err := scene.Validate(); err != nil {
			if me, ok := err.(*ModelOutputError); ok {
				for _, d := range me.Details {
					details = append(details,
						fmt.Sprintf("scenes[%d]: %s", i, d))
				}
			} else {
				details = append(details,
					fmt.Sprintf("scenes[%d]: %s", i, err.Error()))
			}
		}

		// Index must match position.
		if scene.Index != i {
			details = append(details,
				fmt.Sprintf("scenes[%d]: index mismatch (expected %d, got %d)",
					i, i, scene.Index))
		}

		// Duplicate ID check.
		if scene.ID != "" {
			if prev, ok := seenIDs[scene.ID]; ok {
				details = append(details,
					fmt.Sprintf("scenes[%d]: duplicate scene id %q (first seen at index %d)",
						i, scene.ID, prev))
			} else {
				seenIDs[scene.ID] = i
			}
		}
		if segmentID := strings.TrimSpace(scene.SegmentID); segmentID != "" {
			if prev, ok := seenSegmentIDs[segmentID]; ok {
				details = append(details,
					fmt.Sprintf("scenes[%d]: duplicate segment_id %q (first seen at index %d)",
						i, segmentID, prev))
			} else {
				seenSegmentIDs[segmentID] = i
			}
		}
	}

	if len(details) > 0 {
		return &ModelOutputError{Details: details}
	}
	return nil
}

// SpecScene is a single scene within the structured breakdown.
// Every scene has a stable ID, sequential Index, narrative Text,
// a Kind tag, and optional Bindings to resolved assets.
//
// JSON shape:
//
//	{
//	  "id": "scene-1",
//	  "index": 0,
//	  "text": "Scene narration text...",
//	  "title": "Opening",
//	  "kind": "clip",
//	  "bindings": { "clip": {...} }
//	}
type SpecScene struct {
	// ID is a stable identifier within the result. Must be non-empty.
	ID        string `json:"id"`
	SegmentID string `json:"segment_id,omitempty"`

	// Index is the zero-based position in the scene array.
	Index int `json:"index"`

	// DurationMS is an explicit editorial scene window for verbatim
	// render-only runs that intentionally do not synthesize voiceover.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// OverlayCategories preserves explicit per-segment visual intent for
	// duration-bounded renders that intentionally omit voiceover.
	OverlayCategories map[OverlayCategory]Toggle `json:"overlay_categories,omitempty"`

	// Text is generated/narrated scene text. Protected fixed-media scenes
	// deliberately leave this empty; their optional human-readable copy lives
	// in DisplayText and is never treated as narration.
	Text string `json:"text"`

	// DisplayText is optional document/timeline copy for fixed media. It is
	// never translated, synthesized, or included in generated word counts.
	DisplayText string `json:"display_text,omitempty"`

	// Title is an optional human-readable scene title.
	Title string `json:"title,omitempty"`

	// Bullets is the extractive per-scene bullet list (editorial.v1). Each
	// entry is a contiguous span of the scene's own sentences, so the
	// document surface never shows a generated claim. It is populated only
	// for the language the editorial manifest was extracted in (its
	// SourceLanguage); a localized document carries no foreign bullets.
	Bullets []string `json:"bullets,omitempty"`

	// Annotations contains deterministic, scene-local semantic annotations
	// produced from the final scene text.
	Annotations *SceneAnnotations `json:"annotations,omitempty"`

	// Metadata carries technical details that must not be spoken in
	// the voiceover text. It is optional and omitted when empty.
	Metadata *SceneMetadata `json:"metadata,omitempty"`

	// Kind tags the scene's primary visual treatment.
	Kind SceneKind `json:"kind"`

	// ExecutionMode is the canonical authorization boundary for downstream
	// processors. Empty is backward-compatible generated mode; fixed_media is
	// authoritative and protected from mutating processors.
	ExecutionMode SceneExecutionMode `json:"execution_mode,omitempty"`
	// FixedPlayback is present for protected fixed-media scenes and records
	// the authoritative original-clip playback contract.
	FixedPlayback *FixedPlaybackPolicy `json:"fixed_playback,omitempty"`

	// AudioMode and source range are explicit render intent. Combined audio
	// jobs must populate these fields; adapters never infer clip audio from
	// filenames or from the mere presence of a clip binding.
	AudioMode        string `json:"audio_mode,omitempty"`
	AudioAssetID     string `json:"audio_asset_id,omitempty"`
	AudioSourceInMS  int64  `json:"audio_source_in_ms,omitempty"`
	AudioSourceOutMS int64  `json:"audio_source_out_ms,omitempty"`

	// VisualPlan carries the canonical visual plan produced by the
	// visual planning processor. It is nil when visual planning is
	// disabled or produced no layers for this scene.
	VisualPlan *VisualPlan `json:"visual_plan,omitempty"`

	// Bindings holds the resolved asset references for this scene.
	// Always present in the JSON output (as {} when no assets are
	// bound). Individual binding fields (clip, image, voiceover)
	// use omitempty and are absent when nil.
	Bindings SceneBindings `json:"bindings"`
}

// The following helpers keep downstream scene authorization on the canonical
// scene contract instead of duplicating Kind or ID checks in processors.
func (s SpecScene) AllowsTranslation() bool      { return s.ExecutionMode.AllowsTranslation() }
func (s SpecScene) AllowsTTS() bool              { return s.ExecutionMode.AllowsTTS() }
func (s SpecScene) AllowsNLP() bool              { return s.ExecutionMode.AllowsNLP() }
func (s SpecScene) AllowsVisualIntent() bool     { return s.ExecutionMode.AllowsVisualIntent() }
func (s SpecScene) AllowsMediaSearch() bool      { return s.ExecutionMode.AllowsMediaSearch() }
func (s SpecScene) AllowsMediaReplacement() bool { return s.ExecutionMode.AllowsMediaReplacement() }
func (s SpecScene) AllowsGeneratedAudio() bool   { return s.ExecutionMode.AllowsGeneratedAudio() }
func (s SpecScene) AllowsMediaResolution() bool  { return s.ExecutionMode.AllowsMediaResolution() }

// SceneAnnotations is the versioned semantic surface for one scene. Offsets
// are Unicode-rune offsets into SpecScene.Text, never UTF-8 byte offsets.
type SceneAnnotations struct {
	Version           int               `json:"version"`
	Language          string            `json:"language"`
	ImportantPhrases  []AnnotationSpan  `json:"important_phrases,omitempty"`
	SpecialNames      []AnnotationSpan  `json:"special_names,omitempty"`
	PrimaryEntities   []AnnotatedEntity `json:"primary_entities,omitempty"`
	SecondaryEntities []AnnotatedEntity `json:"secondary_entities,omitempty"`
	ImportantWords    []AnnotationSpan  `json:"important_words,omitempty"`
	NumericValues     []AnnotationSpan  `json:"numeric_values,omitempty"`
	Status            string            `json:"status,omitempty"`
	Warnings          []string          `json:"warnings,omitempty"`
}

type AnnotationSpan struct {
	ID        string  `json:"id,omitempty"`
	Text      string  `json:"text"`
	Lemma     string  `json:"lemma,omitempty"`
	StartRune int     `json:"start_rune"`
	EndRune   int     `json:"end_rune"`
	Score     float64 `json:"score,omitempty"`
	Kind      string  `json:"kind,omitempty"`
	// Purpose is the typed editorial admission verdict of a phrase overlay.
	// Empty keeps legacy fixtures unchanged; the projection stamps it after
	// classification so a rejected surface can never be reintroduced later.
	Purpose string `json:"purpose,omitempty"`
	// RejectionReason is the typed reason when Purpose is not admissible.
	RejectionReason string `json:"rejection_reason,omitempty"`
}

type AnnotatedEntity struct {
	ID            string `json:"id,omitempty"`
	Text          string `json:"text"`
	CanonicalName string `json:"canonical_name"`
	Type          string `json:"type"`
	// Role is BrainRust's EntityRole projection (named_entity/visual_concept).
	// The primary/secondary lists already apply it; this field keeps the
	// provenance available to the localized merge and downstream consumers.
	Role       string  `json:"role,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
	LinkStatus string  `json:"link_status,omitempty"`
	// EditorialDecision preserves the v3 linker decision through localization
	// and durable projections. Consumers copy it; they do not re-run the rules.
	EditorialDecision bool                `json:"editorial_decision,omitempty"`
	EditorialSurface  string              `json:"editorial_surface,omitempty"`
	EditorialType     string              `json:"editorial_type,omitempty"`
	PromptEcho        bool                `json:"prompt_echo,omitempty"`
	VisualAdmission   bool                `json:"visual_admission,omitempty"`
	Mentions          []AnnotationSpan    `json:"mentions,omitempty"`
	Image             *EntityImageBinding `json:"image,omitempty"`
	// CanonicalEntityID carries the linked identity emitted by BrainRust when
	// one is available. Unlinked entities leave it empty; overlay compilation
	// then uses the deterministic local identity derivation.
	CanonicalEntityID string `json:"canonical_entity_id,omitempty"`
	// Geo is the geocoder-validated WGS84 enrichment of a grounded place
	// (GPE/LOCATION) annotation. It is present only when the request enabled
	// provider_policy.geocoding AND the lookup succeeded; a place without it
	// can never become a map overlay (no guessed coordinates).
	Geo *GeoCoordinate `json:"geo,omitempty"`
}

// GeoCoordinate is the canonical WGS84 point the geocoder resolved for a
// grounded place annotation, with the provider's display name for provenance.
type GeoCoordinate struct {
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	DisplayName string  `json:"display_name,omitempty"`
	Scope       string  `json:"scope,omitempty"`
	// Country and CountryCode are the geocoder's addressed country for this
	// point. They are grounded context for the places that follow in the same
	// scene; empty values mean the provider did not report one.
	Country     string `json:"country,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
	AdminRegion string `json:"admin_region,omitempty"`
}

type EntityImageBinding struct {
	Status      string `json:"status"`
	AssetID     string `json:"asset_id,omitempty"`
	DriveFileID string `json:"drive_file_id,omitempty"`
	// LocalPath is a producer-process hint used to stage the already verified
	// bytes into RenderingGen's object store. It is intentionally never serialized:
	// the path is ephemeral and must not become part of the public script contract.
	LocalPath string `json:"-"`
	// MediaType is the verified MIME type of the persisted image bytes. It is
	// carried into the semantic overlay asset ref so a provider URL without an
	// extension (for example a Drive download URL) gets the right logical path.
	MediaType       string `json:"media_type,omitempty"`
	DriveLink       string `json:"drive_link,omitempty"`
	Query           string `json:"query,omitempty"`
	CandidateID     string `json:"candidate_id,omitempty"`
	SelectionReason string `json:"selection_reason,omitempty"`
	FailureReason   string `json:"failure_reason,omitempty"`
	// PreviewURL is the direct image URL used for inline rendering in the
	// response (IDEAL PASS). It is the candidate's source image URL, never
	// a Drive view-page link. Empty when no direct image is available.
	PreviewURL string `json:"preview_url,omitempty"`
	// SHA256 is the content address of the materialized asset bytes (the
	// provider candidate's ContentSHA256 after verification). It is what lets the
	// binding be promoted into the content-addressed EntityMediaIndex — a
	// binding without it stays a plain reference and can never become a
	// verifiable card asset.
	SHA256  string `json:"sha256,omitempty"`
	Source  string `json:"source,omitempty"`
	License string `json:"license,omitempty"`
}

// Ref projects the binding onto the canonical, location-free media identity:
// which asset this is (AssetID), which bytes stand for it (SHA256) and what
// those bytes are (MediaType).
//
// The projection deliberately drops DriveFileID/DriveLink/PreviewURL. They are
// LOCATIONS, and the canonical identity may not carry one: a record holding both
// an address and a location has two sources of truth for one fact, and the
// disagreement only surfaces much later, in another process, as "the hash does
// not match the bytes". See
// cmd/archcheck/scan/governance/percheck_media_identity_no_location_fields.go.
//
// It also canonicalises the digest spelling, which is what makes it useful as a
// JOIN KEY: two bindings that describe one asset through different locations (a
// Drive view link and a CDN URL) must compare equal, or the media index promotes
// the same bytes twice under two identities.
func (b EntityImageBinding) Ref() kernelasset.Ref {
	return kernelasset.Ref{AssetID: b.AssetID, SHA256: b.SHA256, MediaType: b.MediaType}.Canonical()
}

// InjectFixedSections was removed (July 2026). Fixed intro/outro sections
// are injected exactly once by the Runner's applyFixedSections into the
// canonical Scene list; every projection (SpecScene, docs, timeline, render
// units) is derived from that single canonical surface. A second,
// SpecScene-level injector duplicated the contract and risked divergent
// intro/outro semantics between projections.

// fixedPlaybackClipBindings projects a protected section's authoritative
// playback policy onto every consecutive clip binding. The source window is
// intentionally repeated for each clip; timeline order is represented by the
// binding order, while the runtime renderer uses the same policy to assign
// consecutive timeline offsets and protected original-audio intents.

// Validate checks structural invariants on a single scene.
//
// Rules:
//   - ID must be non-empty.
//   - Text must be non-empty.
//   - Kind must be a valid SceneKind.
func (s *SpecScene) Validate() error {
	var details []string

	if strings.TrimSpace(s.ID) == "" {
		details = append(details, "id is required")
	}
	if strings.TrimSpace(s.Text) == "" && !s.ExecutionMode.IsFixedMedia() {
		details = append(details, "text is required")
	}
	if !s.Kind.Valid() {
		details = append(details,
			fmt.Sprintf("unknown scene kind %q", s.Kind))
	}
	if !s.ExecutionMode.Valid() {
		details = append(details,
			fmt.Sprintf("unknown execution mode %q", s.ExecutionMode))
	}
	if s.ExecutionMode.IsFixedMedia() {
		playback := s.FixedPlayback
		if playback == nil || !playback.Valid() {
			details = append(details, "fixed_media requires a valid original_clip playback policy")
		} else {
			bindings := s.Bindings.Clips
			if len(bindings) == 0 && s.Bindings.Clip != nil {
				bindings = []ClipBinding{*s.Bindings.Clip}
			}
			if len(bindings) == 0 {
				details = append(details, "fixed_media requires at least one clip binding")
			} else {
				expectedDuration := int64(0)
				if playback.SourceOutMS > playback.SourceInMS {
					expectedDuration = playback.SourceOutMS - playback.SourceInMS
				}
				for i, binding := range bindings {
					if strings.TrimSpace(binding.ClipID) == "" || binding.StartMs != playback.SourceInMS || binding.EndMs != playback.SourceOutMS || binding.DurationMs != expectedDuration {
						details = append(details, fmt.Sprintf("fixed_media binding[%d] must match playback source window", i))
					}
				}
			}
		}
	}

	if len(details) > 0 {
		return &ModelOutputError{Details: details}
	}
	return nil
}
