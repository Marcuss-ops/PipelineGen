// Package script — vidrush.go owns the canonical per-segment VidRush
// result shapes used by script generation.
package script

import (
	"errors"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/entitytype"
)

// VidRush providers are intentionally a closed set. The application layer
// owns the orchestration contract; infrastructure registers concrete
// implementations at the composition root.
const (
	VidRushProviderInternetImages  = "internet_images"
	VidRushProviderImageGeneration = "image_generation"
	VidRushProviderYouTube         = "youtube"
)

// IsInternetImageSourceProvider reports whether provider is the generic
// internet_images lifecycle bucket or one of its concrete retrieval backends.
func IsInternetImageSourceProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case VidRushProviderInternetImages,
		string(asset.ProviderDuckDuckGo),
		string(asset.ProviderWikimediaCommons),
		string(asset.ProviderWikipedia),
		string(asset.ProviderSearXNG):
		return true
	default:
		return false
	}
}

// VidRushArtifactStatus is the lifecycle state of a candidate as it moves
// from discovery to a scene binding. Empty is retained for compatibility with
// legacy read-only candidate payloads; new providers must populate the state.
type VidRushArtifactStatus string

const (
	VidRushStatusCandidateFound = "candidate_found"
	VidRushStatusAcquired       = "acquired"
	VidRushStatusVerified       = "verified"
	VidRushStatusPersisted      = "persisted"
	VidRushStatusIndexed        = "indexed"
	VidRushStatusBound          = "bound"
	VidRushStatusFailed         = "failed"
)

// CanonicalSegment is the immutable identity boundary used by VidRush
// extraction, visual planning and asset binding. SourceText preserves the
// narrative/source wording that produced the segment; Text is the text sent
// to the visual/semantic pipeline. Position is zero-based and stable within
// the canonical segment list.
type CanonicalSegment struct {
	ID             string `json:"segment_id"`
	SceneID        string `json:"scene_id,omitempty"`
	Position       int    `json:"position"`
	Text           string `json:"text"`
	SourceText     string `json:"source_text,omitempty"`
	TextHash       string `json:"text_hash"`
	SourceTextHash string `json:"source_text_hash,omitempty"`
	// ExecutionMode mirrors the canonical scene authorization boundary.
	// Fixed-media segments are authoritative and must never enter semantic
	// enrichment, provider search, ranking, fallback resolution or media
	// replacement.
	ExecutionMode SceneExecutionMode `json:"execution_mode,omitempty"`
}

// Validate verifies the stable segment identity and hash contract.
func (s CanonicalSegment) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return errors.New("canonical segment: segment_id is required")
	}
	if s.Position < 0 {
		return errors.New("canonical segment: position must not be negative")
	}
	if strings.TrimSpace(s.Text) == "" {
		return errors.New("canonical segment: text is required")
	}
	if strings.TrimSpace(s.TextHash) == "" {
		return errors.New("canonical segment: text_hash is required")
	}
	if source := strings.TrimSpace(s.SourceText); source != "" && strings.TrimSpace(s.SourceTextHash) == "" {
		return errors.New("canonical segment: source_text_hash is required when source_text is present")
	}
	return nil
}

// NormalizeCanonicalSegment trims textual fields and fills the source text
// and hashes deterministically. It does not mutate the receiver.
func NormalizeCanonicalSegment(segment CanonicalSegment) CanonicalSegment {
	segment.ID = strings.TrimSpace(segment.ID)
	segment.SceneID = strings.TrimSpace(segment.SceneID)
	segment.Text = strings.TrimSpace(segment.Text)
	segment.SourceText = strings.TrimSpace(segment.SourceText)
	if segment.SourceText == "" {
		segment.SourceText = segment.Text
	}
	if segment.TextHash == "" {
		segment.TextHash = ComputeCanonicalSegmentTextHash(segment.Text)
	}
	if segment.SourceTextHash == "" {
		segment.SourceTextHash = ComputeCanonicalSegmentTextHash(segment.SourceText)
	}
	segment.ExecutionMode = segment.ExecutionMode.Normalize()
	return segment
}

// ComputeCanonicalSegmentTextHash computes the stable hash used by the
// VidRush segment identity boundary. Formatting whitespace is normalized so
// equivalent source text replays the same segment cache key.
func ComputeCanonicalSegmentTextHash(text string) string {
	return ComputeSourceHash(strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(text))), " "))
}

// EntityType is the closed vocabulary shared by VisualNER, SceneIR and
// overlay/media consumers. Values are strings on the JSON boundary so Rust
// and Go remain wire-compatible.
type EntityType string

const (
	EntityTypePerson        EntityType = "PERSON"
	EntityTypeOrganization  EntityType = "ORGANIZATION"
	EntityTypeLocation      EntityType = "LOCATION"
	EntityTypeProduct       EntityType = "PRODUCT"
	EntityTypeEvent         EntityType = "EVENT"
	EntityTypeWork          EntityType = "WORK"
	EntityTypeVisualConcept EntityType = "VISUAL_CONCEPT"
)

// ExtractedEntity is a typed entity extracted from one segment.
type ExtractedEntity struct {
	Value       string  `json:"value"`
	Type        string  `json:"type"`
	Confidence  float64 `json:"confidence"`
	IdentityID  string  `json:"identity_id,omitempty"`
	CanonicalID string  `json:"canonical_id,omitempty"`
	LinkStatus  string  `json:"link_status,omitempty"`
	// Role is BrainRust's EntityRole projection: named_entity or
	// visual_concept. Empty only on pre-v3 producers; consumers must not
	// re-derive it from Type when it is present.
	Role          string   `json:"role,omitempty"`
	SearchIntents []string `json:"search_intents,omitempty"`
	// EditorialDecision marks the v3 linker decision. EditorialSurface and
	// EditorialType are projected verbatim; PromptEcho drops the entity and
	// VisualAdmission gates the image slot. Go must not re-run these rules.
	EditorialDecision bool   `json:"editorial_decision,omitempty"`
	EditorialSurface  string `json:"editorial_surface,omitempty"`
	EditorialType     string `json:"editorial_type,omitempty"`
	PromptEcho        bool   `json:"prompt_echo,omitempty"`
	VisualAdmission   bool   `json:"visual_admission,omitempty"`
	// EntityIndex is the packaged analyzer index that produced the linked ids
	// and intents. Empty on values produced before v3 provenance.
	EntityIndex string `json:"entity_index,omitempty"`
}

// NormalizeAnnotationType is the SINGLE canonical owner of the NLP entity
// type → annotation-kind translation. Every annotation projection (the batch
// sceneAnnotations merger in capabilities/scripts/adapters and the runner
// projectEntityAnnotations in capabilities/scripts) maps an extracted entity
// type through this one function instead of scattering switch statements.
//
// The spelling table is NOT restated here: it is kernel/entitytype, the same
// table capabilities/entities folds into identity. This function only projects
// the family onto the annotation kind the overlay/media vocabulary speaks
// (PLACE → GPE). The overlay-kind translation (EntityTypeToKind in
// capabilities/overlays) is a DIFFERENT mapping (annotation kind → overlay
// kind) and remains owned there.
//
//	PERSON            → PERSON            (primary, imageable entity card)
//	ORG/COMPANY/...   → ORG               (primary, imageable)
//	GPE/PLACE/LOC/... → GPE               (primary, imageable)
//	PRODUCT           → PRODUCT           (primary/media, imageable)
//	LOGO/BRAND        → LOGO              (primary/media, imageable)
//	DATE/TIME/CARDINAL/NUMBER/ORDINAL/MONEY/PERCENT → value kinds (secondary)
//	QUOTE             → QUOTE
//	EVENT/WORK_OF_ART → editorial kinds
//	KEYWORD/VISUAL_SUBJECT → search/index surfaces, never spoken entities
//	anything else     → CONCEPT
func NormalizeAnnotationType(raw string) string {
	// CARDINAL and ORDINAL share the NUMBER identity (one number must not mint
	// two ids) but stay distinct annotation kinds: the overlay puts them in
	// different slots. The kind distinction is preserved here, on the raw
	// spelling, instead of by splitting the identity table.
	if folded := entitytype.Fold(raw); folded == entitytype.Number {
		switch strings.ToUpper(strings.TrimSpace(raw)) {
		case "CARDINAL":
			return "CARDINAL"
		case "ORDINAL":
			return "ORDINAL"
		}
	}
	switch entitytype.Fold(raw) {
	case entitytype.Person:
		return "PERSON"
	case entitytype.Org:
		return "ORG"
	case entitytype.Place:
		return "GPE"
	case entitytype.Product:
		return "PRODUCT"
	case entitytype.Logo:
		return "LOGO"
	case entitytype.Event:
		return "EVENT"
	case entitytype.WorkOfArt:
		return "WORK_OF_ART"
	case entitytype.Date:
		return "DATE"
	case entitytype.Time:
		return "TIME"
	case entitytype.Number:
		return "NUMBER"
	case entitytype.Money:
		return "MONEY"
	case entitytype.Percent:
		return "PERCENT"
	case entitytype.Quote:
		return "QUOTE"
	case entitytype.Keyword:
		return "KEYWORD"
	case entitytype.VisualSubject:
		return "VISUAL_SUBJECT"
	default:
		return "CONCEPT"
	}
}

// annotationEntityKinds is the ONE declaration of the primary entity-card /
// media kinds (the kinds the entity image projection binds images for by
// default and the entity timeline treats as spoken entities).
var annotationEntityKinds = []string{"PERSON", "ORG", "GPE", "PRODUCT", "LOGO"}

var annotationEntityKindSet = func() map[string]bool {
	set := make(map[string]bool, len(annotationEntityKinds))
	for _, kind := range annotationEntityKinds {
		set[kind] = true
	}
	return set
}()

// AnnotationEntityKinds returns a copy of the closed primary-kind set. Callers
// that need the whole set (the media binding projection's default allow-list)
// read it here instead of restating the kinds.
func AnnotationEntityKinds() []string {
	return append([]string(nil), annotationEntityKinds...)
}

// IsAnnotationEntityKind reports whether a normalized annotation kind is a
// primary entity-card / media kind: PERSON / ORG / GPE / PRODUCT / LOGO.
// It is the legacy v2 classification; v3 consumers must use the Rust role.
func IsAnnotationEntityKind(kind string) bool {
	return annotationEntityKindSet[kind]
}

// AnnotationRoleIsPrimary projects BrainRust's EntityRole onto the annotation
// primary/secondary split. The second result is false when the producer
// predates the role field (pre-v3), allowing a compatibility fallback to
// IsAnnotationEntityKind without making Go a second owner for v3 manifests.
func AnnotationRoleIsPrimary(role string) (primary, known bool) {
	switch strings.TrimSpace(role) {
	case "named_entity":
		return true, true
	case "visual_concept":
		return false, true
	default:
		return false, false
	}
}

// EntityMediaLink joins an NLP surface entity to a canonical media identity.
// It is enrichment metadata and never mutates ExtractedEntity.
type EntityMediaLink struct {
	SurfaceValue      string   `json:"surface_value"`
	EntityType        string   `json:"entity_type"`
	CanonicalEntityID string   `json:"canonical_entity_id"`
	AssetIDs          []string `json:"asset_ids,omitempty"`
}

// SegmentVisualProfile is the compact, observable Planner output for one
// segment. It keeps the visual subject, action, context and concrete terms
// together so downstream assertions can detect generic or cross-scene plans.
type SegmentVisualProfile struct {
	Subject string   `json:"subject"`
	Action  string   `json:"action"`
	Context string   `json:"context"`
	Terms   []string `json:"terms"`
}

// BuildSegmentVisualProfile projects the canonical semantic profile into the
// visual Planner contract without inventing values. Subject, action and
// context come from the profile; terms are the profile's visual terms in
// deterministic order. When the profile is minimal (e.g. short Mediterranean
// segment where the LLM produced no explicit actions/subtopics) the visual
// intent must still be non-empty so the downstream planner assertions and
// provider fan-out have a deterministic, segment-grounded visual constraint.
func BuildSegmentVisualProfile(profile SegmentSemanticProfile) SegmentVisualProfile {
	subject := strings.TrimSpace(profile.Topic)
	if subject == "" && len(profile.VisualTerms) > 0 {
		subject = strings.TrimSpace(profile.VisualTerms[0].Value)
	}
	if subject == "" && len(profile.Keywords) > 0 {
		subject = strings.TrimSpace(profile.Keywords[0].Value)
	}
	if subject == "" && len(profile.Entities) > 0 {
		subject = strings.TrimSpace(profile.Entities[0].Value)
	}
	visual := SegmentVisualProfile{Subject: subject}
	if len(profile.Actions) > 0 {
		visual.Action = strings.TrimSpace(profile.Actions[0])
	} else if len(profile.VisualTerms) > 0 {
		visual.Action = "preparation"
	} else {
		visual.Action = "preparation"
	}
	if len(profile.Subtopics) > 0 {
		visual.Context = strings.TrimSpace(profile.Subtopics[0])
	} else if len(profile.Keywords) > 1 {
		visual.Context = strings.TrimSpace(profile.Keywords[1].Value)
	} else if len(profile.VisualTerms) > 0 {
		visual.Context = strings.TrimSpace(profile.VisualTerms[0].Value)
	} else {
		// Context is retrieval evidence, not a universal default. A fabricated
		// cuisine context polluted every profile with sparse semantics and sent
		// unrelated entity searches toward food imagery.
		visual.Context = subject
	}
	seen := make(map[string]struct{})
	for _, term := range profile.VisualTerms {
		value := strings.TrimSpace(term.Value)
		key := strings.ToLower(value)
		if value != "" {
			if _, exists := seen[key]; !exists {
				visual.Terms = append(visual.Terms, value)
				seen[key] = struct{}{}
			}
		}
	}
	for _, kw := range profile.Keywords {
		if len(visual.Terms) >= 4 {
			break
		}
		value := strings.TrimSpace(kw.Value)
		key := strings.ToLower(value)
		if value != "" {
			if _, exists := seen[key]; !exists {
				visual.Terms = append(visual.Terms, value)
				seen[key] = struct{}{}
			}
		}
	}
	for _, ent := range profile.Entities {
		if len(visual.Terms) >= 4 {
			break
		}
		value := strings.TrimSpace(ent.Value)
		key := strings.ToLower(value)
		if value != "" {
			if _, exists := seen[key]; !exists {
				visual.Terms = append(visual.Terms, value)
				seen[key] = struct{}{}
			}
		}
	}
	return visual
}

// SegmentInsights collects the per-segment semantic extractions and
// generated queries used by VidRush.
type SegmentInsights struct {
	SegmentID     string                `json:"segment_id"`
	VisualProfile *SegmentVisualProfile `json:"visual_profile,omitempty"`
	TextHash      string                `json:"text_hash"`
	// EntityIndex is the packaged index version carried by the v3 manifest.
	EntityIndex               string              `json:"entity_index,omitempty"`
	Entities                  []ExtractedEntity   `json:"entities,omitempty"`
	ImportantPhrases          []string            `json:"important_phrases,omitempty"`
	ImportantWords            []string            `json:"important_words,omitempty"`
	SpecialNames              []string            `json:"special_names,omitempty"`
	NounChunks                []string            `json:"noun_chunks,omitempty"`
	YouTubeQueries            []string            `json:"youtube_queries,omitempty"`
	ImageQueries              []string            `json:"image_queries,omitempty"`
	ImageSearchRequired       bool                `json:"image_search_required,omitempty"`
	ImageSearchNoImageReason  string              `json:"image_search_no_image_reason,omitempty"`
	ImagePrimaryCanonicalID   string              `json:"image_primary_canonical_id,omitempty"`
	ImageEntityCanonicalIDs   map[string]string   `json:"image_entity_canonical_ids,omitempty"`
	ImageEntityCanonicalNames map[string]string   `json:"image_entity_canonical_names,omitempty"`
	ResearchSources           []ResearchWebSource `json:"research_sources,omitempty"`
	EntityMediaLinks          []EntityMediaLink   `json:"entity_media_links,omitempty"`
}

// SegmentAssetCandidate is a single candidate found for a segment.
// ImagePurpose separates the two image contracts that share one discovery
// engine: a portrait fills an entity card, a contextual still fills a scene
// overlay. Empty is the legacy/unknown value; consumers must not infer a
// purpose from the entity label alone.
type ImagePurpose string

const (
	ImagePurposeUnknown    ImagePurpose = ""
	ImagePurposePortrait   ImagePurpose = "portrait"
	ImagePurposeContextual ImagePurpose = "contextual"
	ImagePurposeManual     ImagePurpose = "manual"
)

type SegmentAssetCandidate struct {
	// Purpose is the lane that requested this candidate. It is metadata only:
	// the same content-addressed asset can serve both lanes, but a portrait
	// candidate must never fill a scene slot.
	Purpose ImagePurpose `json:"purpose,omitempty"`
	// Provenance is copied onto every discovered, selected and materialized
	// asset. It is the binding boundary: an asset carrying another segment's
	// identity must never be accepted by a different segment.
	SegmentID string `json:"segment_id"`
	Position  int    `json:"position"`
	TextHash  string `json:"text_hash"`
	EntityID  string `json:"entity_id"`
	AssetID   string `json:"asset_id"`
	Provider  string `json:"provider"`
	// RetrievalProvider is the concrete backend that served the hit
	// (duckduckgo, searxng, wikimedia_commons, ...). Provider stays the
	// lifecycle bucket (internet_images); this field is the provenance the
	// durable catalog persists, and it must never be inferred from the URL.
	RetrievalProvider string `json:"retrieval_provider,omitempty"`
	Query             string `json:"query"`
	Entity            string `json:"entity,omitempty"`
	// EntityContext is the source scene evidence used only for semantic
	// reranking/verification. It is intentionally process-local and never
	// persisted in image catalogs or public job results.
	EntityContext  string  `json:"-"`
	Score          float64 `json:"score"`
	RelevanceScore float64 `json:"relevance_score,omitempty"`
	// EmbeddingSimilarity is the optional real vector similarity in
	// [0,1] the provider carries for this candidate (e.g. a cosine score
	// against the scene embedding). It is a SOFT signal only: the sampler
	// never lets it outrank a source-derived anchor and never resurrects a
	// hard-constraint reject with it. Zero/absent keeps the legacy path.
	EmbeddingSimilarity   float64 `json:"embedding_similarity,omitempty"`
	TechnicalQualityScore float64 `json:"technical_quality_score,omitempty"`
	RightsScore           float64 `json:"rights_score,omitempty"`
	DiversityScore        float64 `json:"diversity_score,omitempty"`
	ProviderReliability   float64 `json:"provider_reliability,omitempty"`
	SemanticStatus        string  `json:"semantic_status,omitempty"`
	SemanticScore         float64 `json:"semantic_score,omitempty"`
	QualityReason         string  `json:"quality_reason,omitempty"`
	SourceURL             string  `json:"source_url,omitempty"`
	SourcePageURL         string  `json:"source_page_url,omitempty"`
	SourceStartMs         int64   `json:"source_start_ms,omitempty"`
	SourceEndMs           int64   `json:"source_end_ms,omitempty"`
	PreviewURL            string  `json:"preview_url,omitempty"`
	DriveLink             string  `json:"drive_link,omitempty"`
	DurationMs            int64   `json:"duration_ms,omitempty"`
	Width                 int     `json:"width,omitempty"`
	Height                int     `json:"height,omitempty"`
	RightsStatus          string  `json:"rights_status,omitempty"`
	SelectionReason       string  `json:"selection_reason,omitempty"`
	CandidateSetHash      string  `json:"candidate_set_hash,omitempty"`
	ContentSHA256         string  `json:"content_sha256,omitempty"`
	// VerifierVersion names the policy that produced SemanticStatus. Empty is
	// a discovery-only candidate; a visual verdict always stamps it.
	VerifierVersion string `json:"verifier_version,omitempty"`
	// HasWatermark is the visual-verifier's explicit watermark verdict. A
	// true value rejects the candidate from every slot; discovery metadata
	// must never promote a stock preview into a final overlay.
	HasWatermark       bool   `json:"has_watermark,omitempty"`
	WatermarkReason    string `json:"watermark_reason,omitempty"`
	MIMEType           string `json:"mime_type,omitempty"`
	LocalPath          string `json:"local_path,omitempty"`
	AcquisitionStatus  string `json:"acquisition_status,omitempty"`
	VerificationStatus string `json:"verification_status,omitempty"`
	PersistenceStatus  string `json:"persistence_status,omitempty"`
	IndexStatus        string `json:"index_status,omitempty"`
	RightsBasis        string `json:"rights_basis,omitempty"`
	// PerceptualHash is the algorithm-prefixed visual identity of the
	// acquired bytes (digest.PerceptualHashBytes). It is empty until the
	// candidate has been acquired and verified. It is a dedup aid only: it
	// never replaces the content SHA-256 and is never used for identity.
	PerceptualHash string `json:"perceptual_hash,omitempty"`
	// PerceptualDedupStatus makes a missing perceptual hash an explicit
	// UNHASHED state instead of silently treating the candidate as a pass.
	PerceptualDedupStatus string `json:"perceptual_dedup_status,omitempty"`
	// LifecycleFailureStage and LifecycleFailureReason are the structured
	// cause of the acquire/verify/finalize failure that left this candidate
	// non-persisted, recorded AT THE POINT OF FAILURE (contract 2026-10-31).
	// Job payloads must be self-describing: a persistence/verification/acquisition
	// status of "failed" with no cause is the defect that makes first-run
	// failures undiagnosable and silently healed only by the next run. Empty
	// both means no lifecycle failure was recorded — never write one field
	// without the other.
	LifecycleFailureStage  string `json:"lifecycle_failure_stage,omitempty"`
	LifecycleFailureReason string `json:"lifecycle_failure_reason,omitempty"`
}

// VidRush lifecycle stage names carried by
// SegmentAssetCandidate.LifecycleFailureStage. They are the closed set of
// stages materialization can fail on; the binding value is the stage itself,
// not a second copy of the status string.
const (
	VidRushLifecycleStageAcquire  = "acquire"
	VidRushLifecycleStageVerify   = "verify"
	VidRushLifecycleStageFinalize = "finalize"
)

// FailLifecycle records the structured cause of a failed lifecycle stage on
// the candidate. It only records the cause: stage-specific status fields
// remain owned by the code path that produced the outcome, so this never
// rewrites acquisition/persistence states independently.
func (c *SegmentAssetCandidate) FailLifecycle(stage, reason string) {
	if c == nil {
		return
	}
	c.LifecycleFailureStage = stage
	c.LifecycleFailureReason = reason
}

// ClearLifecycleFailure drops the recorded lifecycle-failure cause. Every
// successful finalize must call it: a durable artifact that previously failed
// in an earlier run must not carry a stale reason into the binding payload.
func (c *SegmentAssetCandidate) ClearLifecycleFailure() {
	if c == nil {
		return
	}
	c.LifecycleFailureStage = ""
	c.LifecycleFailureReason = ""
}

// LifecycleFailed reports whether a structured lifecycle-failure cause is
// recorded. It is the single predicate both the reconcile step and the
// binding gates consult — no other site may re-derive "this candidate failed
// in run" from warning text or status strings.
func (c SegmentAssetCandidate) LifecycleFailed() bool {
	return strings.TrimSpace(c.LifecycleFailureReason) != "" || strings.TrimSpace(c.PersistenceStatus) == VidRushStatusFailed
}

// SegmentAssetSelection is the winning asset bundle for a segment.
type SegmentAssetSelection struct {
	PrimaryVideo     *SegmentAssetCandidate  `json:"primary_video,omitempty"`
	SecondaryImages  []SegmentAssetCandidate `json:"secondary_images,omitempty"`
	GeneratedImages  []SegmentAssetCandidate `json:"generated_images,omitempty"`
	Candidates       []SegmentAssetCandidate `json:"candidates,omitempty"`
	CandidateSetHash string                  `json:"candidate_set_hash,omitempty"`
	SelectionReason  string                  `json:"selection_reason,omitempty"`
}

// SegmentCacheState stores the per-segment cache status across the VidRush steps.
type SegmentCacheState struct {
	Extraction                     string `json:"extraction,omitempty"`
	InternetImages                 string `json:"internet_images,omitempty"`
	ImageGeneration                string `json:"image_generation,omitempty"`
	YouTube                        string `json:"youtube,omitempty"`
	Binding                        string `json:"binding,omitempty"`
	InternetImagesProviderSearches int    `json:"internet_images_provider_searches,omitempty"`
	InternetImagesNewUploads       int    `json:"internet_images_new_uploads,omitempty"`
}

// VidRushSegmentResult is the full per-segment output surfaced by script generation.
type VidRushSegmentResult struct {
	SegmentID string `json:"segment_id"`
	SceneID   string `json:"scene_id,omitempty"`
	Position  int    `json:"position"`
	Text      string `json:"text"`
	TextHash  string `json:"text_hash"`
	// Warnings are non-fatal outcomes produced while resolving this segment's
	// media. The incremental materializer carries them here so the generation
	// finalizer can expose the same warning surface as the batch postprocessor.
	Warnings []string `json:"warnings,omitempty"`
	// SourceText and SourceTextHash preserve the immutable scene brief used
	// for semantic extraction. Text is the generated narration and can differ.
	SourceText     string `json:"source_text,omitempty"`
	SourceTextHash string `json:"source_text_hash,omitempty"`
	// ExecutionMode is copied from SpecScene and remains available to
	// incremental processors that do not carry the full scene envelope.
	ExecutionMode SceneExecutionMode `json:"execution_mode,omitempty"`
	// SemanticProfile is the canonical profile compiled for this segment.
	// New pipeline stages must consume this value instead of reconstructing a
	// profile from the legacy Insights projection.
	SemanticProfile *SegmentSemanticProfile `json:"semantic_profile,omitempty"`
	Insights        SegmentInsights         `json:"insights"`
	Assets          SegmentAssetSelection   `json:"assets"`
	Cache           SegmentCacheState       `json:"cache"`
}

// CanonicalSemanticProfile returns the profile owned by SceneIR. The
// Insights fallback is read-only compatibility for results persisted before
// the SceneIR cutover; new pipeline stages must always populate
// SemanticProfile.
func (s VidRushSegmentResult) CanonicalSemanticProfile() SegmentSemanticProfile {
	if s.SemanticProfile != nil {
		profile := s.SemanticProfile.Clone()
		if len(profile.VisualTerms) == 0 && len(profile.Terms) == 0 {
			fallback := strings.TrimSpace(s.Text)
			if fallback != "" {
				if len([]rune(fallback)) > 160 {
					fallback = string([]rune(fallback)[:160])
				}
				profile.Topic = fallback
				profile.VisualTerms = []WeightedKeyword{{Value: fallback, Confidence: 1}}
				profile.Terms = []SemanticTerm{{Value: fallback, Kind: TermKindVisual, Score: 1}}
			}
		}
		return profile
	}
	profile := SegmentSemanticProfile{
		ExecutionMode:    s.ExecutionMode.Normalize(),
		SegmentID:        s.SegmentID,
		TextHash:         s.TextHash,
		Topic:            s.Text,
		Keywords:         weightedKeywordsFromStrings(s.Insights.ImportantWords),
		NounChunks:       append([]string(nil), s.Insights.NounChunks...),
		VisualTerms:      weightedKeywordsFromStrings(s.Insights.NounChunks),
		ImportantPhrases: append([]string(nil), s.Insights.ImportantPhrases...),
		Entities:         append([]ExtractedEntity(nil), s.Insights.Entities...),
	}
	if len(profile.VisualTerms) == 0 && strings.TrimSpace(s.Text) != "" {
		fallback := strings.TrimSpace(s.Text)
		if len([]rune(fallback)) > 160 {
			fallback = string([]rune(fallback)[:160])
		}
		profile.VisualTerms = []WeightedKeyword{{Value: fallback, Confidence: 1}}
	}
	profile.Terms = deriveSemanticTerms(profile)
	profile.Retrieval = &RetrievalIntent{
		YouTube: append([]string(nil), s.Insights.YouTubeQueries...),
		Images:  append([]string(nil), s.Insights.ImageQueries...),
	}
	return profile
}

// ResolverCanonicalID returns an identity ID explicitly carried by semantic
// extraction, preferring the legacy alias map when one is present. Rust local
// IDs are document scoped; this accessor never derives a global ID from text.
func (s VidRushSegmentResult) ResolverCanonicalID(canonical, value string) string {
	for _, entity := range s.Insights.Entities {
		matchesSurface := strings.EqualFold(strings.TrimSpace(entity.Value), strings.TrimSpace(canonical)) ||
			strings.EqualFold(strings.TrimSpace(entity.Value), strings.TrimSpace(value))
		if matchesSurface && (strings.EqualFold(strings.TrimSpace(entity.LinkStatus), "unlinked") || strings.EqualFold(strings.TrimSpace(entity.LinkStatus), "ambiguous")) {
			return strings.TrimSpace(entity.CanonicalID)
		}
		if entity.CanonicalID == "" {
			continue
		}
		if matchesSurface {
			if strings.EqualFold(strings.TrimSpace(entity.LinkStatus), "linked") {
				return GlobalPersonCanonicalID(entity.CanonicalID)
			}
			return strings.TrimSpace(entity.CanonicalID)
		}
	}
	ids := s.Insights.ImageEntityCanonicalIDs
	if id := ids[strings.ToLower(strings.TrimSpace(canonical))]; id != "" {
		return GlobalPersonCanonicalID(id)
	}
	if id := ids[strings.ToLower(strings.TrimSpace(value))]; id != "" {
		return GlobalPersonCanonicalID(id)
	}
	return ""
}

// GlobalPersonCanonicalID upgrades the script-local projection of a named
// person ("local:person:al-bano") to the catalog join key ("person:al-bano").
// The local: prefix is a transport scope, not part of the identity, and keeping
// it made the catalog refuse the row and mint one pool per scene. Other local
// concepts (places, unlinked objects) keep their document-scoped id.
func GlobalPersonCanonicalID(canonicalID string) string {
	id := strings.TrimSpace(canonicalID)
	if len(id) > len("local:person:") && strings.EqualFold(id[:len("local:person:")], "local:person:") {
		return "person:" + id[len("local:person:"):]
	}
	return id
}

func weightedKeywordsFromStrings(values []string) []WeightedKeyword {
	out := make([]WeightedKeyword, 0, len(values))
	for i, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		confidence := 1.0 - float64(i)/float64(len(values)+1)
		out = append(out, WeightedKeyword{Value: value, Confidence: confidence})
	}
	return out
}
