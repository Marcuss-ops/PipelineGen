// Package script — generation_result.go defines the canonical
// GenerationResult and its nested result types. Every generation
// (single or batch item) produces exactly one GenerationResult.
//
// PR 7 (June 2026): the canonical job-emitted envelope shape is
//
//	GenerationEnvelopeResult {
//	    Version  int
//	    OK       bool
//	    Items    []GenerationEnvelopeItem
//	    Summary  GenerationEnvelopeSummary
//	    Warnings []string
//	}
//
// The legacy `Single` field was REMOVED. Single-item jobs emit the
// same canonical envelope with len(Items)==1. The job broker
// boundary layer (jobs.Service.RegisterHandler dispatch) is the
// only legal user of map[string]any; everything inside the
// application layer stays typed.
//
// PR 3 (June 2026): Entities is the canonical typed field; the
// raw JSON read-only mirror is still emitted for legacy consumers
// but new writers MUST populate `Entities` directly.
//
// No durable field uses any, any, or map[string]any.
package script

import job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"

// EnvelopeVersion is the canonical schema_version of the
// GenerationEnvelopeResult envelope. Bumped when the envelope shape
// changes in an incompatible way. Always emitted in the result
// payload so callers can deserialise against multiple versions.
const EnvelopeVersion = 2

// Per-item terminal statuses for GenerationResult.Status.
// SUCCEEDED is strict: it is only emitted when the requested
// generation path was fully respected. SUCCEEDED_WITH_WARNINGS
// is emitted when a fallback was used. PARTIALLY_SUCCEEDED is
// reserved for batch/partial outcomes where some artifacts were
// produced but the item cannot be considered fully successful.
// FAILED is the terminal failure status.
const (
	ItemStatusSucceeded             = "SUCCEEDED"
	ItemStatusSucceededWithWarnings = "SUCCEEDED_WITH_WARNINGS"
	ItemStatusPartiallySucceeded    = "PARTIALLY_SUCCEEDED"
	ItemStatusFailed                = "FAILED"
)

// GenerationResult is the canonical output of a single generation
// item. It carries the generated script, postprocessor outputs,
// and timing metadata. The caller matches it to the original
// GenerationItemV2 via the ItemID field.
//
// PR 9 (June 2026): the deprecated `ID` field was REMOVED.
// Use ItemID for correlation. The legacy ID-to-ItemID aliasing
// gateway is gone — callers that previously read `result.ID`
// now read `result.ItemID`. Production code has zero references
// to `GenerationResult.ID` (verified by Check 13 of
// scripts/ci-architectural-checks.sh, which forbids any future
// reintroduction).
type GenerationResult struct {
	// ItemID echoes GenerationItemV2.ID for correlation.
	ItemID string `json:"item_id,omitempty"`

	// ScriptID is the persisted script row ID, set when SaveToDB
	// was enabled on the plan. Zero when persistence is disabled.
	ScriptID int64 `json:"script_id,omitempty"`

	// Identity
	Title          string `json:"title,omitempty"`
	Language       string `json:"language,omitempty"`
	Model          string `json:"model,omitempty"`
	VoiceoverGroup string `json:"voiceover_group,omitempty"`

	// Script is the compact script surface requested by VidRush
	// consumers. Output remains the canonical historical surface.
	Script ScriptSummary `json:"script,omitempty"`

	// Canonical output (PR 9):
	//   ScriptOutput carries canonical script text, word count, and specscene.
	Output ScriptOutput `json:"output"`

	// Extractive editorial summary and the most important narration sentences.
	// These remain result metadata, never rendered captions or scene text.
	Summary         string              `json:"summary,omitempty"`
	BulletPoints    []string            `json:"bullet_points,omitempty"`
	HeavySentences  []ImportantSentence `json:"heavy_sentences,omitempty"`
	ChapterManifest *ChapterManifest    `json:"chapter_manifest,omitempty"`
	// SceneHighlights + Editorial carry the per-scene editorial.v1 product.
	SceneHighlights []SceneHighlight   `json:"scene_highlights,omitempty"`
	Editorial       *EditorialManifest `json:"editorial,omitempty"`

	// VidRushSegments carries the per-segment semantic extraction
	// and media resolution results used by the VidRush payload.
	Segments []VidRushSegmentResult `json:"segments,omitempty"`

	// Canonical source trace (PR 9):
	//   Source records where the generation input came from.
	Source SourceTrace `json:"source,omitempty"`

	// Canonical cache info (PR 9):
	//   Cache records the memory gate outcome.
	Cache CacheResult `json:"cache,omitempty"`

	// Canonical artifacts (PR 9):
	//   ArtifactResult bundles every postprocessor output.
	Artifacts ArtifactResult `json:"artifacts,omitempty"`
	// Timings is a read-only compatibility projection of the canonical run
	// report. No producer may write this structure directly.
	Timings GenerationTimings `json:"timings,omitempty"`

	// Warnings (non-fatal per-postprocessor)
	Warnings []string `json:"warnings,omitempty"`

	// StageProgress exposes real completed/total counters by phase and
	// language. It is populated from child and inline processor outcomes;
	// percentages remain a compatibility presentation only.
	StageProgress map[string]job.StageProgress `json:"stage_progress,omitempty"`

	// Status is the canonical per-item outcome status. It is
	// ItemStatusSucceeded for a clean generation,
	// ItemStatusSucceededWithWarnings when a clip-native generation
	// used the prose fallback (fallback_policy=allow_prose),
	// ItemStatusPartiallySucceeded for partial/batch outcomes, and
	// ItemStatusFailed for terminal failures.
	Status string `json:"status,omitempty"`

	// ModeInfo describes the requested vs actual generation mode
	// for clip-aware sources. Populated when the source involved
	// clips so callers can detect fallback usage.
	ModeInfo *GenerationModeInfo `json:"mode_info,omitempty"`

	AudioMode     string              `json:"audio_mode,omitempty"`
	AudioStrategy string              `json:"audio_strategy,omitempty"`
	FinalAudio    *FinalAudioArtifact `json:"final_audio,omitempty"`
	// RemoteFinalVideo is the downloaded composite render of a remote final
	// job. The durable mapper projects it from the capability receipt so the
	// artifact persister can publish the video through the same finalize
	// delivery as script.json and final_audio. Path is local-only and stripped
	// from the public script.json projection.
	RemoteFinalVideo *RemoteFinalVideoArtifact `json:"remote_final_video,omitempty"`
	// LocalFinalVideo is the MP4 this run joined from its own certified
	// per-item overlay renders (local render lane). It carries no remote
	// identity: Path is local-only and stripped from the public script.json
	// projection, exactly like RemoteFinalVideo.Path.
	LocalFinalVideo *LocalFinalVideoArtifact `json:"local_final_video,omitempty"`

	// Quality carries the editorial quality gate outcome. It is
	// always populated so callers can inspect the per-item quality
	// metrics even when the gate passes.
	Quality *GenerationQuality `json:"quality,omitempty"`

	// Provenance carries the complete generation provenance block
	// (doc_id, doc_link, source_type, source_text_hash, clip_ids,
	// requested_mode, used_mode, fallback_used, model, prompt_version,
	// planner_version).
	Provenance *GenerationProvenance `json:"provenance,omitempty"`

	// DeliveryManifest is the runtime-only per-placement certification block
	// built from the durable capability result. The artifact persister copies
	// it into the artifact manifest metadata after computing the final video
	// SHA; it is never serialized into script.json.
	DeliveryManifest map[string]any `json:"-"`
}

// GenerationTimings is a temporary read-only compatibility projection. The
// authority is kernel/observability.RunReport; this type contains no
// measurement logic or persistence path.
type GenerationTimings struct {
	SourceResolveMs       int64            `json:"source_resolve_ms,omitempty"`
	PlanBuildMs           int64            `json:"plan_build_ms,omitempty"`
	EngineMs              int64            `json:"engine_ms,omitempty"`
	PostprocessMs         map[string]int64 `json:"postprocess_ms,omitempty"`
	SegmentExtractionMs   int64            `json:"segment_extraction_ms,omitempty"`
	QueryGenerationMs     int64            `json:"query_generation_ms,omitempty"`
	InternetImageSearchMs int64            `json:"internet_image_search_ms,omitempty"`
	ImageGenerationMs     int64            `json:"image_generation_ms,omitempty"`
	SQLiteMs              int64            `json:"sqlite_ms,omitempty"`
	BindingMs             int64            `json:"binding_ms,omitempty"`
	TotalMs               int64            `json:"total_ms,omitempty"`
}

// RemoteFinalVideoArtifact is the local, hash-verified copy of the Master's
// composite render. It carries the delivery folder resolved by the render plan
// because the generic video destination cannot infer the job folder.
type RemoteFinalVideoArtifact struct {
	JobID          string `json:"job_id,omitempty"`
	Path           string `json:"path,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
	SizeBytes      int64  `json:"size_bytes,omitempty"`
	ArtifactURL    string `json:"artifact_url,omitempty"`
	DeliveryStatus string `json:"delivery_status,omitempty"`
	DriveFileID    string `json:"drive_file_id,omitempty"`
	DriveFolderID  string `json:"drive_folder_id,omitempty"`
}

// LocalFinalVideoArtifact is the job-owned final render assembled from the
// certified per-item overlay clips on the plan timeline.
type LocalFinalVideoArtifact struct {
	Path        string `json:"-"`
	SHA256      string `json:"sha256,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	DurationUS  int64  `json:"duration_us,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	FPS         int    `json:"fps,omitempty"`
	JoinedItems int    `json:"joined_items,omitempty"`
	PlanItems   int    `json:"plan_items,omitempty"`
}

type FinalAudioArtifact struct {
	AssetID string `json:"audio_asset_id"`
	Path    string `json:"path"`
	// DriveFileID is an in-process publication fact; DriveLink remains the
	// wire location so one fact has one owner (media-identity gate).
	DriveFileID          string `json:"-"`
	DriveLink            string `json:"drive_link,omitempty"`
	Container            string `json:"container,omitempty"`
	AudioContractVersion string `json:"audio_contract_version"`
	AudioPlanVersion     string `json:"audio_plan_version"`
	AudioPlanSHA256      string `json:"audio_plan_sha256"`
	FinalAudioSHA256     string `json:"final_audio_sha256"`
	Codec                string `json:"codec"`
	Profile              string `json:"profile"`
	SampleRate           int    `json:"sample_rate"`
	Channels             int    `json:"channels"`
	ChannelLayout        string `json:"channel_layout"`
	Bitrate              int64  `json:"bitrate"`
	DurationUS           int64  `json:"duration_us,omitempty"`
	DurationMS           int64  `json:"duration_ms"`
	StartPTS             int64  `json:"start_pts"`
	SizeBytes            int64  `json:"size_bytes"`
	FinalMix             bool   `json:"final_mix"`
	CopyEligible         bool   `json:"copy_eligible"`
}

// DocumentOverlayRef is the already-published reference to a completed render
// overlay projected into a document. It contains NO local filesystem path:
// only the public artifact URL, its integrity hash and the copy-only
// certification VeloxEditing uses to assemble the overlay without re-encoding.
type DocumentOverlayRef struct {
	ArtifactID   string                   `json:"artifact_id"`
	JobID        string                   `json:"job_id"`
	URL          string                   `json:"url,omitempty"`
	SHA256       string                   `json:"sha256,omitempty"`
	DurationUS   int64                    `json:"duration_us,omitempty"`
	ProfileID    string                   `json:"profile_id,omitempty"`
	CopyEligible bool                     `json:"copy_eligible"`
	Items        []DocumentOverlayItemRef `json:"items,omitempty"`
}

// DocumentOverlayItemRef is one independently rendered semantic overlay.
// Most runs render a plan as one artifact; phrase-heavy runs can return one
// video per phrase, so the document must preserve every published reference.
type DocumentOverlayItemRef struct {
	ItemID       string `json:"item_id"`
	JobID        string `json:"job_id"`
	ArtifactID   string `json:"artifact_id"`
	URL          string `json:"url,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
	DurationUS   int64  `json:"duration_us,omitempty"`
	CopyEligible bool   `json:"copy_eligible"`
}

// GenerationModeInfo describes the requested and actual generation
// mode for a clip-aware generation item.
type GenerationModeInfo struct {
	// RequestedMode is the mode the caller requested. For
	// source.type=clips this is always "clip_native".
	RequestedMode string `json:"requested_mode"`

	// UsedMode is the mode that actually produced the output.
	// It is "clip_native" when the model emitted scenes and
	// "prose" when the prose-fallback heuristic was used.
	UsedMode string `json:"used_mode"`

	// FallbackUsed is true when the pipeline fell back to prose
	// because the model did not produce a 1:1 clip-to-scene plan.
	FallbackUsed bool `json:"fallback_used"`
}

// GenerationProvenance records the complete provenance metadata for
// a single generation item and the document it produced.
type GenerationProvenance struct {
	// SourceType is the canonical source type ("text", "clips",
	// "catalog", "search", "curate").
	SourceType string `json:"source_type,omitempty"`

	// SourceTextHash is the SHA-256 hex digest of the source text
	// and clip evidence assembled text used for generation.
	SourceTextHash string `json:"source_text_hash,omitempty"`

	// ClipIDs lists the accepted clip IDs used in generation.
	ClipIDs []string `json:"clip_ids,omitempty"`

	// RequestedMode is the requested generation mode (e.g.
	// "clip_native" for source.type=clips).
	RequestedMode string `json:"requested_mode,omitempty"`

	// UsedMode is the actual generation mode ("clip_native" or
	// "prose").
	UsedMode string `json:"used_mode,omitempty"`

	// FallbackUsed is true when the pipeline fell back to prose.
	FallbackUsed bool `json:"fallback_used,omitempty"`

	// Model is the LLM model used for generation.
	Model string `json:"model,omitempty"`

	// PromptVersion is the prompt version used for generation.
	PromptVersion string `json:"prompt_version,omitempty"`

	// PlannerVersion is the planner version used for generation.
	PlannerVersion string `json:"planner_version,omitempty"`
}

// GenerationQuality records the editorial quality gate outcome for a
// single generation item. It is always populated so callers can
// inspect the metrics regardless of whether the gate passed.
type GenerationQuality struct {
	// LanguageRequested is the target language from the plan.
	LanguageRequested string `json:"language_requested"`

	// LanguageDetected is the language detected from the generated
	// text by the lightweight stop-word heuristic.
	LanguageDetected string `json:"language_detected"`

	// SourceTextCoverage is the ratio (0..1) of generated content
	// words that appear in the source text or clip evidence.
	SourceTextCoverage float64 `json:"source_text_coverage"`

	// SourceTextCoverageStatus makes an absent source explicit instead of
	// turning an unevaluated check into an artificial passing ratio.
	SourceTextCoverageStatus string `json:"source_text_coverage_status"`

	// ClipEvidenceCoverage is the ratio (0..1) of accepted clips
	// that are bound to a scene. For non-clip sources this is 1.0.
	ClipEvidenceCoverage float64 `json:"clip_evidence_coverage"`

	// UnsupportedClaims is the count of named entities in the
	// generated text that do not appear in the source text or clip
	// evidence.
	UnsupportedClaims int `json:"unsupported_claims"`

	// TargetWords is the requested target word count.
	TargetWords int `json:"target_words"`

	// ActualWords is the actual generated word count.
	ActualWords int `json:"actual_words"`

	// Passed is true when every quality gate check passed.
	Passed bool `json:"passed"`
}

// ScriptOutput is the canonical embedded output of script generation.
// Text is the generated BODY text, excluding protected fixed-media
// DisplayText/content. WordCount is derived from that BODY text by the
// engine. SpecScene carries the complete structured timeline breakdown,
// including fixed-media sections and their bindings.
type ScriptOutput struct {
	Text      string          `json:"text"`
	WordCount int             `json:"word_count"`
	SpecScene SpecSceneOutput `json:"specscene"`
}

// SourceTrace records where the generation input came from.
type SourceTrace struct {
	// SearchResults holds raw search hits (catalog or semantic).
	SearchResults []SearchResultItem `json:"search_results,omitempty"`
	// AcceptedClipIDs lists the clip IDs used in generation.
	AcceptedClipIDs []string `json:"accepted_clip_ids,omitempty"`
	// ResearchReport and ResearchEvidence preserve the complete web-research
	// provenance through the async generation result. They are intentionally
	// outside narration text: consumers can audit sources without feeding URLs
	// into TTS or the generated prose.
	ResearchReport   *ResearchReport       `json:"research_report,omitempty"`
	ResearchEvidence *ResearchEvidencePack `json:"research_evidence,omitempty"`
}

// CacheResult records the memory gate outcome.
type CacheResult struct {
	Status string `json:"status,omitempty"` // "exact_hit", "generated"
	Hit    bool   `json:"hit"`

	// Script mirrors Status using the cache vocabulary expected by
	// VidRush consumers ("HIT_EXACT", "MISS", ...). The historical
	// Status/Hit pair stays for compatibility.
	Script string `json:"script,omitempty"`

	// Segments exposes per-segment cache state keyed by segment_id.
	Segments map[string]SegmentCacheState `json:"segments,omitempty"`
}

// ScriptSummary is the compact script envelope surfaced by VidRush.
type ScriptSummary struct {
	Text      string `json:"text"`
	WordCount int    `json:"word_count"`
}

// ArtifactResult holds all postprocessor outputs in one typed bundle.
type ArtifactResult struct {
	// Voiceovers groups the published Drive links by language. Local
	// filesystem paths are intentionally excluded from this public surface.
	Voiceovers []VoiceoverLanguageArtifact `json:"voiceovers,omitempty"`
	// Metadata holds YouTube-style metadata.
	Metadata []VideoMetadata `json:"metadata,omitempty"`
	// Entities is the canonical typed V1 entity output (PR 3).
	// Producers MUST populate Entities directly from the
	// EntityExtractor port; consumers MUST read fields
	// (Persons / Places / Concepts) rather than parsing any
	// raw JSON.
	Entities *EntityResult `json:"entities,omitempty"`
	// EntitiesJSON holds a read-only JSON-marshalled view of
	// Entities. Populated by buildGenerationResult for
	// backward-compatibility with downstream consumers that
	// still parse raw JSON. New producers MUST NOT generate
	// entities from this field alone — see PR 3 spec:
	// "Non generare nuovi record basati esclusivamente sul
	// campo Raw". Persists only as a courtesy round-trip
	// marshalling of Entities.
	EntitiesJSON string `json:"entities_json,omitempty"`
	// Overlay is the certified semantic overlay artifact returned by the
	// RenderingGen/Chronon boundary. It is intentionally the same compact
	// public reference used by document rendering: no local path is exposed.
	Overlay *DocumentOverlayRef `json:"overlay,omitempty"`
}

// VoiceoverLanguageArtifact is the public multilingual voiceover index for
// one generated script. Links are kept per scene because each scene is a
// separate Drive audio artifact.
type VoiceoverLanguageArtifact struct {
	Language   string   `json:"language"`
	Status     string   `json:"status"`
	DriveLinks []string `json:"drive_links,omitempty"`
}

// GenerationEnvelopeResult is the canonical typed envelope
// returned by the script.generate job handler. PR 7 contract:
//
//   - Version is ALWAYS EnvelopeVersion (2).
//   - OK is derived from per-item outcomes.
//   - Items holds exactly one entry per input item. For a
//     single-item run, len(Items)==1 with the canonical
//     GenerationResult embedded.
//   - Summary holds the aggregate counts. For a single-item run,
//     Total=Succeeded+Failed=1.
//   - Warnings holds non-per-item observations.
//
// The legacy `Single` field is GONE. Single-item runs and
// multi-item runs now emit the same canonical shape.
//
// No durable field uses any, any, or map[string]any.
type GenerationEnvelopeResult struct {
	// Version tracks the envelope schema_version. Bumped when the
	// shape changes incompatibly. Always EnvelopeVersion (2)
	// today.
	Version int `json:"version"`

	// OK is true when every item succeeded (Summary.Failed == 0).
	OK bool `json:"ok"`

	// Items holds per-item outcomes. Always populated; even a
	// single-item run has len(Items)==1.
	Items []GenerationEnvelopeItem `json:"items"`

	// Summary aggregates the per-item counts. For single items:
	// Total=Succeeded+Failed=1.
	Summary GenerationEnvelopeSummary `json:"summary"`

	// Warnings carries non-per-item observations.
	Warnings []string `json:"warnings,omitempty"`
}

// GenerationEnvelopeItem records the outcome of a single item within
// a multi-item result. PR 7 (June 2026) unifies the typed shape
// with the application-layer per-item record so callers no longer
// need distinct decoder paths for single vs batch outcomes.
//
// Any field addition must update both the canonical type and the
// alias declaration below.
type GenerationEnvelopeItem struct {
	ItemID    string            `json:"item_id"`
	Result    *GenerationResult `json:"result,omitempty"`
	Error     string            `json:"error,omitempty"`
	ErrorCode string            `json:"error_code,omitempty"`
}

// GenerateManyItemResult is the canonical alias for the
// application-layer per-item record (GenerateManyResult.Items).
// PR 7 (June 2026) consolidation: the two are the same typed
// object; aliasing removes the parallel-struct drift. To add a
// field, edit GenerationEnvelopeItem (above); the alias flows
// through automatically.
type GenerateManyItemResult = GenerationEnvelopeItem

// GenerationEnvelopeSummary holds aggregate counts for a multi-item
// result. Always emitted (even for single-item runs) so callers can
// apply uniform shape-sensitivity without conditional paths.
//
// PR 7 change: Summary is now a value type, not a pointer.
// Empty values still marshal to the JSON present key.
type GenerationEnvelopeSummary struct {
	Total     int `json:"total"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

// ImportantSentence is an extractive narration sentence ranked by importance.
type ImportantSentence struct {
	Index      int      `json:"index"`
	Text       string   `json:"text"`
	Importance float64  `json:"importance"`
	Centrality float64  `json:"centrality"`
	Novelty    float64  `json:"novelty"`
	StartSec   *float64 `json:"start,omitempty"`
	EndSec     *float64 `json:"end,omitempty"`
}

// PhraseImpactResult is the extractive editorial summary of a generated
// narration: one summary paragraph, a short ordered bullet list, and the
// ranked heavy sentences it was derived from. Every field is extracted from
// the source text, so nothing in it is a generated, unsupported claim.
//
// It lives in the kernel package because the capability that produces it and
// the platform adapter that computes it (a Rust worker) must agree on one
// shape, and a platform adapter must never import a capability.
// SceneBulletSpan is an extractive sentence span inside one scene.
type SceneBulletSpan struct {
	SentenceStart int    `json:"sentence_start"`
	SentenceEnd   int    `json:"sentence_end"`
	Text          string `json:"text"`
}

// ScenePhraseSpan is a short verbatim overlay candidate with exact offsets.
type ScenePhraseSpan struct {
	SentenceIndex  int     `json:"sentence_index"`
	StartByte      int     `json:"start_byte"`
	EndByte        int     `json:"end_byte"`
	Text           string  `json:"text"`
	Score          float64 `json:"score"`
	VisualEligible bool    `json:"visual_eligible"`
}

// SceneHighlight is the per-scene editorial product. Title is nil when
// TitleStatus is "unavailable"; no fabricated public title is ever emitted.
type SceneHighlight struct {
	SceneID         string            `json:"scene_id"`
	Title           *string           `json:"title,omitempty"`
	TitleStatus     string            `json:"title_status"`
	TitleSource     string            `json:"title_source"`
	Bullets         []SceneBulletSpan `json:"bullets"`
	Highlights      []ScenePhraseSpan `json:"highlights"`
	ChartValues     []string          `json:"chart_values,omitempty"`
	GloballyIndexed bool              `json:"globally_indexed"`
}

// EditorialBulletPoint preserves the source sentence and optional audio timing
// behind the legacy text-only BulletPoints projection.
type EditorialBulletPoint struct {
	SentenceIndex int      `json:"sentence_index"`
	Text          string   `json:"text"`
	StartSec      *float64 `json:"start,omitempty"`
	EndSec        *float64 `json:"end,omitempty"`
}

// IntroTopic is one ranked, non-spoiler sentence offered for the opening.
// The span is verbatim so a consumer never re-segments the transcript.
type IntroTopic struct {
	Text          string  `json:"text"`
	SentenceIndex int     `json:"sentence_index"`
	StartByte     int     `json:"start_byte"`
	EndByte       int     `json:"end_byte"`
	SceneIndex    *int    `json:"scene_index,omitempty"`
	Importance    float64 `json:"importance"`
}

type PhraseImpactResult struct {
	Summary         string                 `json:"summary"`
	BulletPoints    []string               `json:"bullet_points"`
	BulletDetails   []EditorialBulletPoint `json:"bullet_details,omitempty"`
	HeavySentences  []ImportantSentence    `json:"heavy_sentences"`
	ChapterManifest ChapterManifest        `json:"chapter_manifest,omitempty"`
	SceneHighlights []SceneHighlight       `json:"scene_highlights,omitempty"`
	// IntroAgenda carries 3–5 non-spoiler topics for the opening; absent when
	// fewer than three remain.
	IntroAgenda []IntroTopic `json:"intro_agenda,omitempty"`
	// SceneHighlightsCertified is false when scene identity was incoherent:
	// the manifest must not be treated as certified (video still continues).
	SceneHighlightsCertified bool `json:"scene_highlights_certified,omitempty"`
	// Timings is the Rust worker's OWN stage breakdown for this analysis, in
	// milliseconds. It is telemetry and never changes the summary, bullets or
	// heavy sentences. The embedding stage is the only part of this path that
	// is not local CPU work (it is the E5 passage embedder, local model or
	// HTTP), so a deployment reads its real cost here instead of guessing it.
	// A zero value means the worker reported no breakdown, never a fabricated
	// 0 ms sample.
	Timings PhraseImpactTimings `json:"timings,omitempty"`
}

// ChapterManifestEntry is a deterministic, extractive chapter with references
// into the original sentence sequence. Timestamps remain absent until speech
// alignment supplies certified timing for those sentence ranges.
type ChapterManifestEntry struct {
	Title       string `json:"title"`
	TitleSource string `json:"title_source"`
	// An authored title is editorial authorship, not a transcript quote, so a
	// consumer must not require it to ground verbatim in the narration.
	StartSentence int             `json:"start_sentence"`
	EndSentence   int             `json:"end_sentence"`
	StartMS       *int64          `json:"start_ms,omitempty"`
	EndMS         *int64          `json:"end_ms,omitempty"`
	Bullets       []ChapterBullet `json:"bullets"`
	// OpeningSceneID is the scene holding the chapter's first sentence. The
	// chapter card opens there, never on the first scene that happens to quote
	// a bullet.
	OpeningSceneID string `json:"opening_scene_id,omitempty"`
}

// ChapterBullet is a contiguous extractive sentence span within one chapter.
type ChapterBullet struct {
	StartSentence int    `json:"start_sentence"`
	EndSentence   int    `json:"end_sentence"`
	Text          string `json:"text"`
}

type ChapterManifest struct {
	SchemaVersion string                 `json:"schema_version"`
	Chapters      []ChapterManifestEntry `json:"chapters"`
	// Mode, StyleFamily and DurationMS are the chapter policy the worker
	// applied to this manifest. They are echoed from the request directive so
	// the overlay planner sees the same chapter layer the manifest was built
	// with; empty/zero means the producer declared no policy and the automatic
	// transcript-grounded chapter applies.
	Mode        string `json:"mode,omitempty"`
	StyleFamily string `json:"style_family,omitempty"`
	DurationMS  int64  `json:"duration_ms,omitempty"`
	// ChapterOnlySceneIDs names the scenes that admit the chapter and nothing
	// else (`chapter_only`). Sorted and de-duplicated by the worker.
	ChapterOnlySceneIDs []string `json:"chapter_only_scene_ids,omitempty"`
}

// PhraseImpactTimings mirrors the Rust worker's StageTimings contract.
// Every field is milliseconds and is produced by the worker, not by the Go
// adapter, so it cannot drift from the measured work.
//
// It lives in the kernel package next to PhraseImpactResult because the
// capability that consumes it and the platform adapter that decodes it must
// agree on one shape, and a platform adapter must never import a capability.
type PhraseImpactTimings struct {
	SplitMS      float64 `json:"split_ms"`
	EmbeddingMS  float64 `json:"embedding_ms"`
	SimilarityMS float64 `json:"similarity_ms"`
	RankingMS    float64 `json:"ranking_ms"`
	SummaryMS    float64 `json:"summary_ms"`
	BulletMS     float64 `json:"bullet_ms"`
	TotalMS      float64 `json:"total_ms"`
}
