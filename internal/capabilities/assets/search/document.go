// Package search — document.go holds the canonical typed envelope that
// bridges the three search territories (SemanticEnrichment,
// IndexProjection, MediaSearch) and the hydration shape (MediaAsset)
// (PR-SEARCH-PORTS-SPLIT, 2026-07-04).
//
// Pre-split, SearchDocument + AsPayloadMap + MediaAsset lived in the
// historical 674-LoC ports.go god file alongside the SearchBackend
// interface, BackendRegistry struct, 8 sentinels, 2 ports, and the
// Logger type. The split surfaces it as a single-purpose capability
// file per AGENTS.md Pattern 5.
//
// What lives here:
//   - SearchDocument + AsPayloadMap (pgvector IndexSchema payload envelope)
//   - MediaAsset (SQLite hydration shape, declared in Commit 3-A)
//
// Shape rationale (godlike/06 "one owner per fact" + the VECTOR-001
// locator-leak rule): the struct is the SSOT for the pgvector IndexSchema
// payload — every field except VectorPointID is mirrored 1:1 to a
// payload key by internal/platform/postgres/media/payload_mapper.go.
// No server-internal locator (LocalPath, DriveLink, DriveFileID,
// InternalRootURL, FileSystemPath, raw collection/vector names) is
// allowed in this struct; a locator leak here would flow through every
// downstream surface and break the VECTOR-004 acceptance criterion
// ("Nessun path locale o secret esposto").
//
// Producers (SemanticEnrichment territory) MUST populate all payload
// fields they expect to be filterable on; consumers (IndexProjection +
// MediaSearch) MUST treat missing fields as zero-value gracefully.
// SchemaVersion tracks forward-compatible evolution of the payload —
// readers reject unknown versions.
package search

// SearchDocument is the canonical typed envelope that bridges the three
// search territories (SemanticEnrichment, IndexProjection, MediaSearch).
//
// See package doc for the shape rationale (godlike/06 + VECTOR-001
// locator-leak rule).
type SearchDocument struct {
	// SchemaVersion is the version of this document contract. Currently
	// always 1. Bumped if a structural field is added.
	SchemaVersion int

	// AssetID is the canonical asset identifier (UUID). Mirrors the
	// media_assets.id column.
	AssetID string

	// VectorPointID is the per-asset pgvector point identifier (set by
	// the IndexProjection territory after a successful Upsert). It is
	// the read-side correlation key for retrievals + cleanups; absent
	// from freshly-produced SearchDocuments (no external vector store write yet).
	VectorPointID string

	// Payload fields (every key mirrors the pgvector IndexSchema's
	// payload) — see infra/pgvector/schema/schema.go for the canonical
	// names. All fields are json-stable strings / string-lists so the
	// payload_mapper conversion is lossless.
	Source         string   // "youtube" | "artlist" | "local" | ...
	Name           string   // human-readable asset name
	Category       string   // taxonomy category slug
	MediaType      string   // "video" | "image" | "audio"
	Style          string   // visual style (optional)
	Language       string   // BCP-47 (optional, drive by content)
	YouTubeVideoID string   // canonical YouTube video identifier (optional)
	YouTubeURL     string   // canonical YouTube web URL (optional)
	StartTime      string   // HH:MM:SS(.mmm) — for clip-style assets
	EndTime        string   // HH:MM:SS(.mmm) — for clip-style assets
	Tags           []string // free-form tags (lowercased, deduped)
	SearchText     string   // semantic-search text (title+summary+topics)
}

// AsPayloadMap flattens a SearchDocument into the canonical pgvector
// payload map. Mirrors the field-to-key contract — same string for
// each name as in infra/pgvector/schema/schema.go (canonical truth) and
// infra/pgvector/payload_mapper.go (read-side). The SchemaVersion is
// NOT included (pgvector does not version its payload; version is
// tracked separately in infra indexer logs).
//
// images/metadata_service) so the write surface and read surface
// agree byte-for-byte. The MediaSearch side reads payload via the
// infra pgvector/payload_mapper.go's read path — never via this
// function (the direction is wrong for retrieval).

// MediaAsset is the canonical typed envelope for SQLite hydration.
// Shape mirrors the legacy `mediasearch.MediaAsset` 1:1
// (gofmt-stable, JSON-tag-stable). Server-internal locators
// (DriveLink, LocalPath) are guarded by `json:"-"` tags so they
// never leak through default serialisation; the search result
// mapper explicitly copies DriveLink to searchResultItem.DriveLink
// per PR-SEARCH-DRIVELINK (July 2026).
//
// LifecycleState is `json:"-"` because clients have no business
// knowing internal lifecycle semantics; if a row reaches a Candidate
// it is by definition searchable. The post-query guard layers
// defence-in-depth on top of the SQL allowStates filter.
type MediaAsset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Title is the human-readable asset title carried by media_assets.title
	// (e.g. the source video title of a Stock clip). It is NOT the same fact as
	// Name (the canonical filename-derived name), and the search result mapper
	// prefers it for display so a clip never shows up as "clip_010.mp4" when the
	// catalog knows its real title.
	Title  string `json:"title,omitempty"`
	Source string `json:"source"`
	// AssetKind / SemanticRole are the canonical taxonomy dimensions
	// (media_assets.asset_kind / semantic_role), distinct from Source
	// (physical provenance). A stock clip acquired from YouTube carries
	// Source="youtube" AND AssetKind="stock_video"; without this field a
	// caller could only tell them apart by inspecting the id prefix.
	AssetKind    string   `json:"asset_kind,omitempty"`
	SemanticRole string   `json:"semantic_role,omitempty"`
	MediaType    string   `json:"media_type"`
	Category     string   `json:"category"`
	Tags         []string `json:"tags,omitempty"`
	Language     string   `json:"language,omitempty"`
	DurationMs   int      `json:"duration_ms,omitempty"`
	Width        int      `json:"width,omitempty"`
	Height       int      `json:"height,omitempty"`
	// Assembly facts measured at ingest, rebuilt from the same metadata_json
	// the local search reads. AssemblyReady stays nil when the row was never
	// measured: unknown is not ready, and it is not a measured "false".
	AssemblyReady       *bool  `json:"assembly_ready,omitempty"`
	AssemblyReadyReason string `json:"assembly_ready_reason,omitempty"`
	ExtradataSHA256     string `json:"extradata_sha256,omitempty"`
	HasBFrames          int    `json:"has_b_frames,omitempty"`
	FPS                 string `json:"fps,omitempty"`
	SearchText          string `json:"search_text,omitempty"`
	DriveLink           string `json:"-"` // PR-SEARCH-DRIVELINK: in-memory enrichment only
	LifecycleState      string `json:"-"`
}
