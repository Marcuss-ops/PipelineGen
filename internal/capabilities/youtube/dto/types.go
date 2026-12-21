// Package types holds shared YouTube domain types extracted from the
// the legacy internal/capabilities/youtube mega-package during PR3 Phase 2 (June 2026).
//
// These types are used across multiple files in the parent youtube package
// (metadata_enrich.go, manifest.go, intelligence_sync.go, enrichment.go,
// tag_utils.go, extractor_clean.go) and have been extracted here per
// AGENTS.md Pattern 5 to reduce the parent package's file count.
//
// The parent package re-exports these via zero-copy type aliases
// (type ClipMetadataFile = types.ClipMetadataFile) so existing callers
// compile without rename churn.
//
// PR5 Phase 3 (June 2026): extraction DTOs (ExtractRequest, ExtractResponse,
// ExtractItem, FolderInfo, ExtractStats, DestinationRequest) moved here so
// the new youtube/extraction/ capability service can import them without
// creating an import cycle with the parent youtube package.
//
// PR-G Phase 1b (June 2026): package renamed types→dto during the
// youtube/{types,extraction,metadata,segments,search,tagutil} → 7-way
// sub-package taxonomy melt.
package dto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
)

// ClipMetadataFile is the human-readable metadata saved alongside each clip.
// It is serialized as JSON (metadata_<clip_id>.json) next to the clip MP4 and
// uploaded to Drive alongside the video file.

// LocalizedClipText carries a single localized text resource
// (transcript, description, summary, or title) for a clip segment.
// It is the wire format accepted by the extraction API and is
// converted to domain TextTrack rows during the YouTube write path.
type LocalizedClipText struct {
	LanguageCode       string  `json:"language_code"`
	SourceLanguageCode string  `json:"source_language_code,omitempty"`
	Transcript         string  `json:"transcript,omitempty"`
	Description        string  `json:"description,omitempty"`
	Summary            string  `json:"summary,omitempty"`
	Title              string  `json:"title,omitempty"`
	SourceType         string  `json:"source_type"`
	IsOriginal         bool    `json:"is_original,omitempty"`
	ModelName          string  `json:"model_name,omitempty"`
	ModelVersion       string  `json:"model_version,omitempty"`
	Confidence         float64 `json:"confidence,omitempty"`
}

// Segment represents a time-bounded clip segment with metadata
// extracted from the segment analysis pipeline.
type Segment struct {
	Start            string              `json:"start"`
	End              string              `json:"end"`
	Name             string              `json:"name"`
	Category         string              `json:"category,omitempty"`
	SourceTitle      string              `json:"source_title,omitempty"`
	SourceChannel    string              `json:"source_channel,omitempty"`
	Tags             []string            `json:"tags,omitempty"`
	Summary          string              `json:"summary,omitempty"`
	Topics           []string            `json:"topics,omitempty"`
	Speakers         []string            `json:"speakers,omitempty"`
	MentionedPeople  []string            `json:"mentioned_people,omitempty"`
	Hook             string              `json:"hook,omitempty"`
	QualityScore     float64             `json:"quality_score,omitempty"`
	SearchVisibility string              `json:"search_visibility,omitempty"`
	Texts            []LocalizedClipText `json:"texts,omitempty"`
}

// ── PR5 Phase 3: Extraction DTOs moved from parent package ──────────────

// ExtractRequest is the payload for a YouTube clip extraction request.
type ExtractRequest struct {
	URL            string    `json:"url"`
	Segments       []Segment `json:"segments"`
	ForceKeyframes bool      `json:"force_keyframes"`
	KeepAudio      *bool     `json:"keep_audio,omitempty"`
	// write_summary was removed (2026-12-10): the field was decoded and then
	// never read, so payloads that set it advertised a cost control that did
	// not exist. Unknown JSON keys are ignored, so historical payloads still
	// decode; a summary is the responsibility of metadata.enrich.requested.
	Strategy    ExtractionStrategy  `json:"strategy,omitempty"`
	Concurrency int                 `json:"concurrency,omitempty"`
	Destination *DestinationRequest `json:"destination,omitempty"`
	// LocalOnly explicitly opts out of Drive publication. Without this flag a
	// resolved Drive folder is required before extraction can report success.
	LocalOnly bool `json:"local_only,omitempty"`
	// Probe cuts the segment locally and returns path+SHA only: no Drive
	// publication, no media_assets commit, no outbox event (ticket 24).
	Probe bool `json:"probe,omitempty"`
	// Register=false is the explicit "local cut, no catalog row" mode. nil
	// preserves the historical contract (always register). Probe implies false.
	Register            *bool                       `json:"register,omitempty"`
	SubtitleDestination *SubtitleDestinationRequest `json:"subtitle_destination,omitempty"`
	// RequireTranscriptReady makes subtitle/transcript acquisition a hard
	// pre-commit requirement. When true, a segment is never committed or
	// indexed without a READY transcript track.
	RequireTranscriptReady *bool `json:"require_transcript_ready,omitempty"`
	// Selection configures how segments are selected. nil (or
	// selection.mode="explicit") uses the caller-supplied Segments;
	// selection.mode="important" derives segments from the video
	// transcript via an LLM analyzer and flows them through the SAME
	// canonical extraction pipeline.
	Selection *SegmentSelection `json:"selection,omitempty"`
	// RequireAllLanguagesBeforeVideo overrides the global multilingual gate
	// for this extraction job. false allows a clip to commit with the
	// available transcript language(s) only.
	RequireAllLanguagesBeforeVideo *bool `json:"require_all_languages_before_video,omitempty"`
	Shuffle                        bool  `json:"shuffle,omitempty"`
	// Copyright is the opt-in treatment for copyrighted sources (zoom, mirror,
	// old-TV audio). It mirrors mediaexec.v2's `copyright` object
	// (BrainRust/contract/mediaexec.v2/request.schema.json) and the Rust
	// executor's CopyrightTransform. Before this field existed the block was
	// decoded away and silently ignored, so a successful job produced an
	// untreated clip (ticket rossella-izzo-clips-20261212/04).
	Copyright *CopyrightTransform `json:"copyright,omitempty"`
}

// CopyrightTransform is the canonical anti-rematch treatment declared by the
// mediaexec.v2 contract. The Go side validates and forwards it; the Rust
// executor applies it at cut time.
type CopyrightTransform struct {
	ZoomPercent float64 `json:"zoom_percent"`
	Mirror      bool    `json:"mirror"`
	OldTVAudio  bool    `json:"old_tv_audio"`
}

// Validate enforces the contract limits (zoom 0..25). Keeping the same bounds
// as BrainRust/pipelinegen-muscles/src/config.rs is deliberate: a value the
// executor rejects must be a 400 here, not a failed job later.
func (c *CopyrightTransform) Validate() error {
	if c == nil {
		return nil
	}
	if math.IsNaN(c.ZoomPercent) || math.IsInf(c.ZoomPercent, 0) {
		return fmt.Errorf("copyright.zoom_percent must be a finite number")
	}
	if c.ZoomPercent < 0 || c.ZoomPercent > 25 {
		return fmt.Errorf("copyright.zoom_percent must be between 0 and 25, got %v", c.ZoomPercent)
	}
	return nil
}

// Active reports whether the block asks for any treatment. The executor treats
// an all-off block as a no-op, so an inert block must not force a re-encode.
func (c *CopyrightTransform) Active() bool {
	return c != nil && (c.ZoomPercent > 0 || c.Mirror || c.OldTVAudio)
}

// SegmentSelectionMode is the typed value for SegmentSelection.Mode.
type SegmentSelectionMode string

const (
	// SegmentSelectionModeExplicit is the default: the caller-supplied
	// Segments field is used verbatim.
	SegmentSelectionModeExplicit SegmentSelectionMode = "explicit"
	// SegmentSelectionModeImportant derives segments from the video
	// transcript via the LLM analyzer (SegmentSelectionResolver).
	SegmentSelectionModeImportant SegmentSelectionMode = "important"
)

// SegmentSelection configures how the clip segments for an extraction
// request are selected. Explicit mode (the default) consumes the
// request's Segments field; important mode runs the transcript + LLM
// analyzer pipeline and returns the derived segments into the same
// canonical extraction pipeline (ExtractionService → extractFanOut →
// ProcessYouTubeSegmentUseCase).
type SegmentSelection struct {
	Mode          string `json:"mode"`                     // "explicit" (default) | "important"
	Language      string `json:"language,omitempty"`       // transcript language for important mode (empty → "und")
	MaxSegments   int    `json:"max_segments,omitempty"`   // max important segments (default 5)
	PolicyVersion string `json:"policy_version,omitempty"` // clip-ID policy version (default v1)
}

// ToleratedExtractPayloadFields are payload keys that were removed on purpose
// and are still accepted from historical callers. They are STRIPPED before the
// strict decode, never applied: the HTTP handler logs each dropped name, and
// the job handler strips them before decoding a queued payload.
//
// `write_summary` was removed on 2026-12-10 (decoded, never read).
var ToleratedExtractPayloadFields = []string{"write_summary"}

// StripToleratedExtractFields removes the tolerated keys from a raw payload.
// Callers that decode with DisallowUnknownFields MUST run this first, otherwise
// a historical payload fails where it used to be accepted.
func StripToleratedExtractFields(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	changed := false
	for _, name := range ToleratedExtractPayloadFields {
		if _, ok := fields[name]; ok {
			delete(fields, name)
			changed = true
		}
	}
	if !changed {
		return raw, nil
	}
	return json.Marshal(fields)
}

// UnmarshalJSON rejects the pre-destination wire shape instead of silently
// dropping its folder fields. The extraction worker consumes this DTO after
// the async enqueue boundary, so accepting those legacy fields would enqueue
// a job that falls back to the default Drive hierarchy.
func (r *ExtractRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	legacyDestinationFields := []string{
		"group",
		"folder_id",
		"folder_path",
		"subfolder_name",
		"create_subfolder",
	}
	present := make([]string, 0, len(legacyDestinationFields))
	for _, field := range legacyDestinationFields {
		if _, ok := fields[field]; ok {
			present = append(present, field)
		}
	}
	if len(present) > 0 {
		return fmt.Errorf("destination fields must be nested under destination: %s", strings.Join(present, ", "))
	}

	// The alias decode MUST stay strict. A custom UnmarshalJSON short-circuits
	// the caller's json.Decoder, so encoding/json never applies the outer
	// DisallowUnknownFields to this type: a plain json.Unmarshal here made
	// `{"campo_inventato":1}` a 200 that silently ignored the field — exactly
	// the false-green the strict decode exists to remove (ticket
	// rossella-izzo-clips-20261212/04).
	type extractRequestAlias ExtractRequest
	var decoded extractRequestAlias
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*r = ExtractRequest(decoded)
	return nil
}

// DestinationRequest specifies the target folder for extraction output.
type DestinationRequest struct {
	Group           string `json:"group,omitempty"`
	FolderID        string `json:"folder_id,omitempty"`
	FolderPath      string `json:"folder_path,omitempty"`
	SubfolderName   string `json:"subfolder_name,omitempty"`
	CreateSubfolder bool   `json:"create_subfolder"`
}

// SubtitleDestinationRequest describes the optional Drive root used for the
// per-clip subtitle sidecar files. It is deliberately separate from the
// media destination: clips and subtitle artifacts may live in different
// Drive trees while remaining part of the same atomic indexed asset.
type SubtitleDestinationRequest struct {
	FolderID          string `json:"folder_id,omitempty"`
	FolderPath        string `json:"folder_path,omitempty"`
	CreateSubfolder   bool   `json:"create_subfolder"`
	PerClipSubfolders bool   `json:"per_clip_subfolders"`
}

// ExtractResponse is the result of a clip extraction operation.
type ExtractResponse struct {
	OK              bool          `json:"ok"`
	SourceURL       string        `json:"source_url"`
	VideoID         string        `json:"video_id,omitempty"`
	Folder          *FolderInfo   `json:"folder,omitempty"`
	Stats           *ExtractStats `json:"stats,omitempty"`
	Items           []ExtractItem `json:"items"`
	Error           string        `json:"error,omitempty"`
	DriveFolderID   string        `json:"drive_folder_id,omitempty"`
	DriveFolderPath string        `json:"drive_folder_path,omitempty"`
	// Delivery is the job-level delivery barrier verdict (ticket 21).
	// terminal=false means at least one required Drive upload or index
	// transition is still pending; such a job must not be reported as a
	// plain success.
	Delivery *DeliverySummary `json:"delivery,omitempty"`
}

// DeliverySummary aggregates the asynchronous delivery obligations of an
// extraction job: Drive bytes and the pgvector index transition.
type DeliverySummary struct {
	Drive       DriveDeliveryCounts `json:"drive"`
	Index       IndexDeliveryCounts `json:"index"`
	Terminal    bool                `json:"terminal"`
	CompletedAt string              `json:"completed_at,omitempty"`
}

// DriveDeliveryCounts is the Drive publication channel. Required=false means
// the job did not incur a Drive obligation (local_only/probe).
type DriveDeliveryCounts struct {
	Uploaded int  `json:"uploaded"`
	Pending  int  `json:"pending"`
	Failed   int  `json:"failed"`
	Required bool `json:"required"`
}

// IndexDeliveryCounts is the pgvector index channel. The index obligation is
// always required for a registered clip, even in local_only mode.
type IndexDeliveryCounts struct {
	Indexed  int  `json:"indexed"`
	Pending  int  `json:"pending"`
	Failed   int  `json:"failed"`
	Required bool `json:"required"`
}

// FolderInfo holds resolved folder metadata for an extraction run.
type FolderInfo struct {
	ID               string `json:"id"`
	LocalFolderPath  string `json:"local_folder_path"`
	DriveFolderID    string `json:"drive_folder_id,omitempty"`
	DriveFolderPath  string `json:"drive_folder_path,omitempty"`
	ManifestTXTPath  string `json:"manifest_txt_path,omitempty"`
	ManifestJSONPath string `json:"manifest_json_path,omitempty"`
}

// ExtractStats tracks the outcome counts for an extraction run.
type ExtractStats struct {
	Requested int `json:"requested"`
	Processed int `json:"processed"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
}

// ── PR4 Phase 1 (June 2026): TopicSearchRequest moved here from the
//     alias file types.go so the external HTTP handlers can import the
//     canonical struct via `yttypes.TopicSearchRequest` instead of
//     `youtube.TopicSearchRequest` (which was an inline-defined struct
//     in the now-deprecated shim file). After PR4-B finalisation
//     (internal sweep + ports.go/types.go deletion), this is the canonical
//     home and the alias file's struct definition is removed. ──

// TopicSearchRequest is the payload for the YouTube topic-search endpoint
// (POST /api/media/clips/search, GET .../search).
type TopicSearchRequest struct {
	Q     string `form:"q" json:"q" binding:"required"`
	Limit int    `form:"limit" json:"limit"`
	Sort  string `form:"sort" json:"sort"`
}

// ExtractItem represents a single processed clip from an extraction run.
type ExtractItem struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Start         string `json:"start"`
	End           string `json:"end"`
	StartSeconds  int    `json:"start_seconds,omitempty"`
	EndSeconds    int    `json:"end_seconds,omitempty"`
	Duration      int    `json:"duration_seconds,omitempty"`
	Filename      string `json:"filename,omitempty"`
	ContentSHA256 string `json:"content_sha256,omitempty"`
	// SizeBytes is the byte size of the cut artifact, measured by the Step 5
	// stat of the local file. It is the same byte stream whose SHA-256 is
	// ContentSHA256 and the same artifact Step 8 uploads to Drive, so it is
	// the canonical size of the Drive object (threaded into asset_locations).
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	LocalPath   string `json:"local_path,omitempty"`
	DriveLink   string `json:"drive_link,omitempty"`
	DriveFileID string `json:"drive_file_id,omitempty"`
	// DeliveryStatus reports the state of the clip's Drive archive when the
	// upload was deferred past the commit (jobs.youtube_clip_delivery_mode
	// = deferred). "pending" means the clip row is durable and the delivery
	// intent is committed in the same transaction, but the outbox worker has
	// not published the bytes yet — so DriveFileID/DriveLink are legitimately
	// empty at this point. Empty means the historical synchronous contract:
	// a successful job already uploaded the bytes.
	DeliveryStatus  string `json:"delivery_status,omitempty"`
	DownloadLink    string `json:"download_link,omitempty"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
	DriveFolderID   string `json:"drive_folder_id,omitempty"`
	DriveFolderPath string `json:"drive_folder_path,omitempty"`
	// FailureCode is the typed classification of a FAILED segment
	// (usecase.FailureCode, e.g. "duration_out_of_range", "hash_failed").
	//
	// godlike/07 no-fake-availability + godlike/06 SSOT (Sept 2026): the
	// per-segment fail-closed path already KNOWS the verdict, so it travels
	// as a typed field instead of being re-derived downstream by scanning
	// Error text. The job-side classifier reads this first and only falls
	// back to the historical transient-marker taxonomy when the field is
	// absent (rows/payloads produced by an older server).
	FailureCode string `json:"failure_code,omitempty"`
	// Retryable mirrors ExtractionError.Retryable for this item: true =
	// transient (worth a broker retry), false = terminal (a retry cannot
	// change the outcome). nil means "no typed verdict" — either the item
	// did not fail, or it came from a producer that only set Error (the
	// classifier then uses the legacy marker taxonomy).
	Retryable *bool `json:"retryable,omitempty"`
}

// ── Commit C DTOs (PR-C-YouTube-Cutover, June 2026) ───────────────────────
//
// ProcessSegmentCommand is the typed input to the ProcessYouTubeSegmentUseCase.
// It carries only the per-segment fields the use case needs — the existing
// ExtractRequest is intentionally NOT reused to keep the use case decoupled
// from any URL-level aggregation the caller might perform.
//
// ProcessSegmentResult is the typed output. Item is the same ExtractItem the
// existing handlers already serialize, so back-compat is preserved without
// naming churn. The remaining fields (ID/ContentSHA256/DriveFileID/DriveLink/
// IndexedRequestID) pre-populate the most-promoted clip record fields for
// callers that want to skip the Items deserialization.

type ProcessSegmentCommand struct {
	VideoID             string
	Segment             Segment
	Index               int
	PolicyVersion       string
	OutDir              string
	DriveFolderID       string
	ParentDriveFolderID string
	DriveFolderPath     string
	VideoURL            string
	ForceKeyframes      bool
	KeepAudio           *bool
	// SourceFacts carries the immutable facts of the staged block this segment
	// is cut from, probed ONCE per block before fan-out (cut_mode_resolver.go).
	// nil means either no staging happened (per-segment yt-dlp path) or the
	// probe was unavailable/failed — the pipeline then degrades to
	// CutModeNormalize (fail-closed, no unproven stream-copy).
	SourceFacts *mediaexec.MediaFacts
	// Strategy is the typed ExtractionStrategy (Commit 2/6 #2).
	// The legacy `string` alias was promoted to a typed enum so
	// `cmd.Strategy == StrategyReplace` is a typed comparison
	// (no more string-literal typos). VideoCutRequest.Strategy
	// is still a string; the use case casts `string(cmd.Strategy)`
	// at the port boundary (process_segment.go::Execute).
	Strategy    ExtractionStrategy
	Destination *DestinationRequest
	// SubtitleFolderID is the FINAL Drive folder for subtitle sidecars,
	// resolved ONCE per extraction before fan-out (Sept 2026 N→1
	// contract): with per-clip subfolders the extraction already
	// materialised the per-video child folder, so every segment uploads
	// straight into it without any per-segment GetOrCreateFolder call.
	// Empty string means no subtitle destination — Step 6-9 skips upload.
	SubtitleFolderID string
	// PreDownloadedPath is the optional STAGED SECTION file (one merged block of
	// requested segment windows, downloaded BEFORE fanout) that this segment is
	// cut from locally instead of spawning its own yt-dlp --download-sections
	// subprocess. Empty means "no staged section" — the segment takes the
	// per-segment yt-dlp path.
	//
	// Sept 2026: staging downloads ONLY the requested windows (merged into
	// contiguous blocks, one yt-dlp call each) rather than the full source; see
	// usecase/extraction_staging.go.
	PreDownloadedPath string
	// PreDownloadedOffsetSec is the absolute SOURCE second that maps to t=0 of
	// PreDownloadedPath — i.e. the staged block's start. The pipeline seeks at
	// (segment absolute start - PreDownloadedOffsetSec) inside that file, so the
	// value is only meaningful together with PreDownloadedPath and MUST be 0
	// when it is empty. It is exact because a staged block's presentation
	// timeline starts at the requested timestamp: a stream-copied section hides
	// its keyframe pre-roll behind the MP4 edit list, and a force-keyframed one
	// starts on an IDR at t=0.
	PreDownloadedOffsetSec float64
	// PreDownloadedStreamCopied is true when the staged block was fetched with
	// ForceKeyframes=false (stream copy). The file presents t=0 at the requested
	// start, but its container carries a hidden keyframe pre-roll that the
	// accurate-seek canonical render trims; a -c copy cut would emit it instead,
	// so copy-mode eligibility must be denied for such a source.
	PreDownloadedStreamCopied bool
	// RequireAllLanguagesBeforeVideo is the per-job override propagated from
	// ExtractRequest. nil preserves the process-wide policy.
	RequireAllLanguagesBeforeVideo *bool
	RequireTranscriptReady         *bool
	// SkipRegister stops after the local cut/hash: no subtitle acquisition,
	// no Drive upload, no writer commit, no index event (probe mode, ticket 24).
	SkipRegister bool
	// MaterializeBatch, when non-nil, collects this segment's committed clip
	// instead of scheduling an immediate per-clip job. The extraction fan-out
	// flushes the collector once after every segment reaches terminal status,
	// so one source produces a batched fan-out (split into two chunks by the
	// fan-out helper) rather than one job per clip.
	MaterializeBatch MaterializeBatchSink `json:"-"`
	// Copyright is the opt-in treatment declared on the extraction request and
	// forwarded verbatim to the cut. It reaches the executor as the
	// mediaexec.v2 `copyright` object (ticket rossella-izzo-clips-20261212/04).
	Copyright *CopyrightTransform
}

type ProcessSegmentResult struct {
	ID               string
	ContentSHA256    string
	CopyrightReceipt *mediaexec.TransformReceipt
	DriveFileID      string
	DriveLink        string
	IndexedRequestID string
	// Status is "processed" | "processed_but_index_blocked" |
	// "processed_but_text_missing" | "failed".
	//
	// "processed_but_text_missing" means the clip, its Drive artifact and its
	// index event are durable, but the transcript acquisition chain exhausted
	// every priority — so the clip has no transcript, no translations and no
	// subtitle artifacts. It is deliberately NOT reported as a bare success:
	// that state used to be indistinguishable from a complete run.
	// PR-CACHE-HIT-FINALIZATION: the legacy "skipped" cache-hit status
	// is RETIRED for this use case — a binary cache hit skips only
	// acquisition/cut and still passes through the enrichment/
	// finalization gate, so it reports "processed".
	Status string
	Error  error
	Item   ExtractItem
}

// MaterializeBatchSink collects the clips that committed during one
// extraction so the fan-out can enqueue the batched materialize work after
// all segments finish. It is an in-process seam, never serialized.
type MaterializeBatchSink interface {
	Add(clipID, sourceLanguage, plainText string)
}

// ── Commit 2/6 (PR-C-YouTube-Cutover, June 2026) ───────────────────────
//
// ExtractionStrategy, SegmentPolicy, ClipAsset, and FailureCode are
// the typed ports / DTOs the Correttezza commit introduces. They live
// here (not in the use case package) so the application-layer ports
// and the infrastructure-side adapters reference the same canonical
// types without an import cycle (usecase → dto → ports → adapters).
//
// The full clip metadata builder is Commit 4 scope; Commit 2 ships
// the typed shape + the canonical fields so the ClipAtomicWriter
// port can move to ClipAsset end-to-end without further churn.

// ExtractionStrategy is the typed value the use case reads to decide
// cache bypass / replacement semantics. The constants below are the
// only recognised values; the handler normalises unknown strings
// to StrategyVerify at the API boundary.
type ExtractionStrategy string

const (
	// StrategyVerify is the default. A binary cache hit skips only
	// acquisition/cut and still passes through the enrichment/
	// finalization gate (idempotent re-run on already-processed clips).
	StrategyVerify ExtractionStrategy = "verify"
	// StrategySkip skips re-processing even on cache miss (used by
	// the channel monitor when a video is already in the broker
	// pipeline for another reason).
	StrategySkip ExtractionStrategy = "skip"
	// StrategyReplace bypasses the cache lookup entirely so a
	// re-extract under the same clipID always re-runs the full
	// 9-step pipeline (used by the metadata-policy bump flow).
	StrategyReplace             ExtractionStrategy = "replace"
	StrategyYouTubeStockPartial ExtractionStrategy = "youtube_stock_partial"
)

// SegmentPolicy is the duration gate applied to every segment
// (LLM-discovered or API-supplied). MinDuration/MaxDuration are
// seconds; zero means "use default" (the canonical defaults are
// 4s / 60s, matching the user-requested clip-duration window —
// no effects, no transitions are applied; the YouTube extraction
// endpoint only cuts, preserves audio, uploads to Drive, writes
// to media_assets and indexes in pgvector).
type SegmentPolicy struct {
	MinDuration int
	MaxDuration int
}

// DefaultSegmentPolicy returns the canonical Min=4s / Max=60s
// bounds. Both the LLM-discovered path and the API-supplied path
// in ProcessYouTubeSegmentUseCase.Execute apply this when the
// caller-supplied SegmentPolicy has zero values on either field.
func DefaultSegmentPolicy() SegmentPolicy {
	return SegmentPolicy{MinDuration: 4, MaxDuration: 60}
}

// ValidDuration applies Min/Max duration bounds to a derived
// segment duration (endSec - startSec). Returns nil on pass,
// typed *usecase.ExtractionError with FailureCodeDurationOutOfRange
// on fail. The caller is the use case's Step 1; the helper lives
// here so the policy is enforced in one place.
func (p SegmentPolicy) ValidDuration(duration int) bool {
	policy := p
	if policy.MinDuration == 0 {
		policy.MinDuration = DefaultSegmentPolicy().MinDuration
	}
	if policy.MaxDuration == 0 {
		policy.MaxDuration = DefaultSegmentPolicy().MaxDuration
	}
	return duration >= policy.MinDuration && duration <= policy.MaxDuration
}

// ClipAssetDrive bundles the Drive-side fields the ClipAtomicWriter
// needs in one nested struct. Keeping these out of ClipAsset's top
// level makes the DB column mapping (10 columns) explicit and
// refactor-resistant.
type ClipAssetDrive struct {
	FolderID       string
	ParentFolderID string
	FolderPath     string
	FileID         string
	WebViewLink    string
	// SizeBytes is the byte size of the artifact that was actually uploaded to
	// Drive — the same bytes Step 5 measured and hashed. The canonical
	// asset_locations row records it so a Drive-backed clip declares a real
	// object size instead of the 0 placeholder that is indistinguishable from
	// "never measured".
	SizeBytes int64
}

// ClipAssetCoordinates bundles the timestamp-derived fields the
// ClipAtomicWriter needs (start/end in seconds + total duration).
// Kept nested to match the verdict's canonical shape (commit 2 #6).
type ClipAssetCoordinates struct {
	StartSec int
	EndSec   int
	Duration int
}

// ClipAsset is the canonical, strongly-typed internal domain entity
// the use case passes to the ClipAtomicWriter. The verdict's P1 #6
// mandates "il writer deve ricevere il record canonico, non un DTO
// di risposta HTTP" — ClipAsset is that record. ExtractItem stays
// the HTTP response shape; ClipAsset is the writer-bound canonical.
type ClipAsset struct {
	ID            string
	VideoID       string
	LocalPath     string
	ContentSHA256 string
	SearchText    string
	Drive         ClipAssetDrive
	Coordinates   ClipAssetCoordinates
	Metadata      CanonicalClipMetadata
	PolicyVersion string
	// VideoFacts carries the bitstream facts measured on the artifact this
	// row points at, in the assemblyready.Metadata() alphabet
	// (video_probe, video_extradata_sha256, video_sar, …). They are written
	// into metadata_json in the SAME commit as the row, so a consumer reads
	// what the bytes are instead of re-probing the file (or guessing: a row
	// without video_probe is UNKNOWN, which the preflight reports as such).
	// Empty means the probe failed; the clip still commits.
	VideoFacts map[string]string
	// Texts carries the payload-provided localized texts (transcripts,
	// descriptions, etc.) that the ClipAtomicWriter persists as
	// asset_text_tracks in the same transaction as media_assets.
	// When non-empty, the writer converts them to domain TextTrack
	// rows and upserts them atomically. This eliminates the race
	// where a separate TextTrackResolver.Save() call could fail
	// silently after Step 9 committed.
	Texts []LocalizedClipText `json:"texts,omitempty"`
}
