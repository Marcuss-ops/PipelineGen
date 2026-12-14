package operator

import (
	"context"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// AssetInventoryReader is the canonical read-only port used by the
// operator console to render the Content Library, Asset Inspector and
// filter facets. It is a projection, not a domain entity: every method
// returns already-shaped UI data and never exposes raw SQL rows.
type AssetInventoryReader interface {
	// List returns a page of assets matching the supplied query.
	List(ctx context.Context, query AssetInventoryQuery) (AssetInventoryPage, error)

	// Get returns the full operator inspection view for a single asset.
	Get(ctx context.Context, assetID string) (*AssetInspection, error)

	// Facets returns the counts used to populate the filter sidebar.
	// Values are derived from canonical Go enums and live DB rows.
	Facets(ctx context.Context) (*AssetInventoryFacets, error)
}

// AssetInventoryQuery is the filter/pagination surface for List.
//
// The *bool fields are tri-state on purpose: nil means "do not filter", so a
// remote indexer can ask for only rows with an embedding without accidentally
// excluding rows whose flag is unknown. UpdatedAfter is the incremental-sync
// watermark (rows updated at or after the instant).
type AssetInventoryQuery struct {
	Source         string
	Provider       string
	MediaType      string
	LifecycleState string
	AssetState     string
	IndexState     string
	Search         string
	UpdatedAfter   *time.Time
	HasEmbedding   *bool
	HasDriveFile   *bool
	HasSpeech      *bool
	// AssemblyReady filters on the derived VELOX_ASSEMBLY_READY_V1 verdict.
	// nil means "do not filter"; false is NOT the same as unknown (an
	// unmeasured row is not ready).
	AssemblyReady *bool
	Limit         int
	Offset        int
}

// AssetInventoryPage is the response shape for List.
type AssetInventoryPage struct {
	Items      []*AssetInventoryItem `json:"items"`
	Total      int64                 `json:"total"`
	NextCursor string                `json:"next_cursor,omitempty"`
	HasMore    bool                  `json:"has_more"`
}

// AssetInventoryItem is the single row projection shown in the Content
// Library. It deliberately keeps the three orthogonal state machines
// separate so the UI can render distinct badges instead of a single
// overloaded status.
type AssetInventoryItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Filename   string `json:"filename"`
	Source     string `json:"source"`
	Provider   string `json:"provider"`
	MediaType  string `json:"media_type"`
	DurationMS int64  `json:"duration_ms"`

	LifecycleState asset.LifecycleState `json:"lifecycle_state"`
	AssetState     asset.AssetState     `json:"asset_state"`
	IndexState     asset.IndexState     `json:"index_state"`

	IndexHealth IndexHealthView `json:"index_health"`

	HasLocalFile bool `json:"has_local_file"`
	HasDriveFile bool `json:"has_drive_file"`
	HasEmbedding bool `json:"has_embedding"`
	// HasSpeech reports a CURRENT READY transcript track (speech-to-text
	// content), which is what lets a remote indexer sync transcript coverage
	// without downloading the video.
	HasSpeech bool `json:"has_speech"`
	// AssemblyReady reports whether the indexed bitstream satisfies the
	// VELOX_ASSEMBLY_READY_V1 contract (the same verdict the stock preflight
	// and the remote assembler use). It is false for a row that was never
	// measured: unknown is not ready. AssemblyReadyKnown is what distinguishes
	// that fail-closed default from a measured rejection, so an operator knows
	// whether to re-probe the file or pick another clip (ticket 10).
	AssemblyReady      bool `json:"assembly_ready"`
	AssemblyReadyKnown bool `json:"assembly_ready_known"`
	// AssemblyReadyReason carries the preflight vocabulary (`off_gop_grid`,
	// `b_frames=2 (atteso 0)`, …) when the verdict is a MEASURED false. It is
	// empty for a ready row and for an unmeasured one.
	AssemblyReadyReason string `json:"assembly_ready_reason,omitempty"`

	ContentHash        string `json:"content_hash,omitempty"`
	IndexedContentHash string `json:"indexed_content_hash,omitempty"`
	EmbeddingVersion   string `json:"embedding_version,omitempty"`
	CollectionVersion  string `json:"collection_version,omitempty"`

	PendingOutboxEvents int    `json:"pending_outbox_events"`
	LastError           string `json:"last_error,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AssetInspection is the 360-degree operator view for a single asset.
type AssetInspection struct {
	AssetInventoryItem

	// Metadata is the raw metadata_json map surfaced for the advanced
	// tabs. It is typed so the UI does not need to parse JSON.
	Metadata map[string]any `json:"metadata,omitempty"`

	// Locations are all known physical locations for this asset.
	Locations []*asset.Location `json:"locations,omitempty"`

	// DriveFileID is the canonical media_assets.drive_file_id for this asset.
	// asset_locations carries the same identity for current rows, but a legacy
	// location can exist with no web_view_link/external_id; the column is the
	// fallback a preflight needs to project a usable drive_link.
	//
	// Process-local on purpose (archcheck media-identity invariant): identity
	// stays the AssetID, the wire carries the projected drive_link, and this
	// value never becomes a second source of truth across a boundary.
	DriveFileID string `json:"-"`

	// Processing contains the latest processing records per step.
	Processing []asset.ProcessingRecord `json:"processing,omitempty"`

	// OutboxEvents lists the recent outbox activity for the asset.
	OutboxEvents []OutboxEventProjection `json:"outbox_events,omitempty"`

	// TextTracks lists the CURRENT transcript / translation / summary rows
	// for this asset. It is single-asset only (the list projection stays
	// lean), and it is what lets a remote M2M reader with media.read see the
	// same localized text the operator console sees.
	TextTracks []TextTrackProjection `json:"text_tracks,omitempty"`

	// Vectors lists the vector families attached to this asset (model,
	// dimension, creation time), never the raw floats. This is the vector
	// identity a remote reader needs to understand how the asset is
	// searchable, without shipping a 768-float payload per row.
	Vectors []EmbeddingProjection `json:"vectors,omitempty"`

	// HasTimedCues is true when at least one current transcript track carries
	// at least one timed cue. A clip without it cannot take burned captions,
	// so the selection can exclude it before a payload names it (ticket 06).
	HasTimedCues bool `json:"has_timed_cues"`
}

// TextTrackProjection is the read-only view of one current text track.
// Audit-only historical rows (is_current=0) are excluded by the reader.
type TextTrackProjection struct {
	ID                 int64     `json:"id"`
	LanguageCode       string    `json:"language_code"`
	TextKind           string    `json:"text_kind"`
	TextContent        string    `json:"text_content"`
	SourceType         string    `json:"source_type"`
	SourceLanguageCode string    `json:"source_language_code"`
	IsOriginal         bool      `json:"is_original"`
	Provider           string    `json:"provider"`
	Status             string    `json:"status"`
	Confidence         *float64  `json:"confidence,omitempty"`
	UpdatedAt          time.Time `json:"updated_at"`
	// Cues are the timed segments of this track. They let a remote reader
	// select a temporal window without downloading the video.
	Cues []TextCueProjection `json:"cues,omitempty"`
	// HasTimedCues mirrors len(Cues) > 0 so a caller that only needs the fact
	// does not read the whole cue list.
	HasTimedCues bool `json:"has_timed_cues"`
}

// TextCueProjection is one timed cue segment (asset_text_track_segments).
type TextCueProjection struct {
	Sequence int    `json:"sequence"`
	StartMS  int64  `json:"start_ms"`
	EndMS    int64  `json:"end_ms"`
	Text     string `json:"text"`
}

// EmbeddingProjection is one vector row attached to the asset: family
// identity and dimension, never the raw vector values.
type EmbeddingProjection struct {
	EmbeddingType string    `json:"embedding_type"`
	ModelID       string    `json:"model_id"`
	Dimensions    int       `json:"dimensions"`
	CreatedAt     time.Time `json:"created_at"`
}

// OutboxEventProjection is a lightweight operator view of an outbox row.
type OutboxEventProjection struct {
	EventType    string    `json:"event_type"`
	AggregateID  string    `json:"aggregate_id"`
	EventKey     string    `json:"event_key"`
	Status       string    `json:"status"`
	AttemptCount int       `json:"attempt_count"`
	LastError    string    `json:"last_error,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AssetInventoryFacets groups filter counts. Each group is a closed
// list of canonical values so the UI never has to hardcode labels.
type AssetInventoryFacets struct {
	MediaTypes      []FacetGroup `json:"media_types"`
	LifecycleStates []FacetGroup `json:"lifecycle_states"`
	AssetStates     []FacetGroup `json:"asset_states"`
	IndexStates     []FacetGroup `json:"index_states"`
	Sources         []FacetGroup `json:"sources"`
	Providers       []FacetGroup `json:"providers"`
}

// FacetGroup is one facet value with its human-readable label and count.
type FacetGroup struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// IndexHealthCode is the canonical visual projection of the index state
// for the UI. It is not persisted; it is computed on read by the
// IndexHealthResolver.
type IndexHealthCode string

const (
	IndexHealthNotIndexable IndexHealthCode = "NOT_INDEXABLE"
	IndexHealthPending      IndexHealthCode = "PENDING"
	IndexHealthEmbedding    IndexHealthCode = "EMBEDDING"
	IndexHealthIndexing     IndexHealthCode = "INDEXING"
	IndexHealthIndexed      IndexHealthCode = "INDEXED"
	IndexHealthStale        IndexHealthCode = "STALE"
	IndexHealthRetryWait    IndexHealthCode = "RETRY_WAIT"
	IndexHealthFailed       IndexHealthCode = "FAILED"
	IndexHealthDeleted      IndexHealthCode = "DELETED"
	IndexHealthUnknown      IndexHealthCode = "UNKNOWN"
)

// IndexHealthView is the wire shape returned by the resolver.
type IndexHealthView struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Severity    string `json:"severity"`
	Description string `json:"description,omitempty"`
	Terminal    bool   `json:"terminal"`
	Retryable   bool   `json:"retryable"`
}

// StatusView is the generic badge data returned by the backend for any
// status (lifecycle, asset_state, index health). The UI only renders the
// supplied code, label and severity; it never interprets domain rules.
type StatusView struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Severity    string `json:"severity"`
	Description string `json:"description,omitempty"`
	Terminal    bool   `json:"terminal"`
	Retryable   bool   `json:"retryable"`
}
