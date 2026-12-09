package mediasearch

// searchRequest is the JSON body. workspace_id and other auth-context fields
// are deliberately absent: tenant scope comes from authenticated context.
type searchRequest struct {
	// No binding:"required" here: the handler enforces a non-empty query with
	// one narrow exception (ticket 10), a filters.folder_id enumeration where
	// the folder scope IS the question. Validation lives in one place.
	Query    string              `json:"query"`
	Mode     string              `json:"mode,omitempty"`
	Universe string              `json:"universe,omitempty"`
	Limit    int                 `json:"limit,omitempty"`
	Filters  searchRequestFilter `json:"filters,omitempty"`
}

type searchRequestFilter struct {
	Source        string   `json:"source,omitempty"`
	MediaType     string   `json:"media_type,omitempty"`
	Category      string   `json:"category,omitempty"`
	Language      string   `json:"language,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	DurationMsMin int      `json:"duration_ms_min,omitempty"`
	// AssemblyReady is tri-state: omitted keeps every row, true keeps only
	// measured ready rows, false only measured not-ready rows. Unmeasured rows
	// match neither boolean, exactly like the catalog filter.
	AssemblyReady *bool `json:"assembly_ready,omitempty"`
	// FolderID + Recursive scope the catalog read to a folder subtree
	// (ticket 10); the tree is encoded as folder_path prefixes.
	FolderID  string `json:"folder_id,omitempty"`
	Recursive bool   `json:"recursive,omitempty"`
}

// searchResponse is derived from search.Result. Raw Drive locators never cross
// this boundary; only signed delivery URLs are public.
type searchResponse struct {
	OK            bool               `json:"ok"`
	Query         string             `json:"query"`
	Mode          string             `json:"mode"`
	Universe      string             `json:"universe"`
	Count         int                `json:"count"`
	Items         []searchResultItem `json:"items"`
	Partial       bool               `json:"partial,omitempty"`
	Degraded      bool               `json:"degraded,omitempty"`
	BackendErrors map[string]string  `json:"backend_errors,omitempty"`
	ChannelsUsed  []string           `json:"channels_used,omitempty"`
	NextCursor    string             `json:"next_cursor,omitempty"`
	IndexVersion  string             `json:"index_version,omitempty"`
}

type searchResultItem struct {
	AssetID string  `json:"asset_id"`
	Score   float64 `json:"score"`
	Title   string  `json:"title"`
	Source  string  `json:"source"`
	// AssetKind / SemanticRole are the canonical taxonomy dimensions, distinct
	// from Source (provenance). They let a caller select the asset FAMILY —
	// e.g. YouTube-native clips vs stock clips acquired from YouTube — without
	// inspecting the asset-id prefix.
	AssetKind    string `json:"asset_kind,omitempty"`
	SemanticRole string `json:"semantic_role,omitempty"`
	MediaType    string `json:"media_type"`
	PreviewURL   string `json:"preview_url"`
	DurationMs   int64  `json:"duration_ms,omitempty"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	// AssemblyReady is nil when the row was never measured. The consumer must
	// treat unknown as "not ready", never as ready.
	AssemblyReady       *bool  `json:"assembly_ready"`
	AssemblyReadyReason string `json:"assembly_ready_reason,omitempty"`
	ExtradataSHA256     string `json:"extradata_sha256,omitempty"`
	HasBFrames          int    `json:"has_b_frames,omitempty"`
	FPS                 string `json:"fps,omitempty"`
	FolderID            string `json:"folder_id,omitempty"`
	FolderPath          string `json:"folder_path,omitempty"`
}

// ReadinessReport exposes only canonical semantic-media dependencies. pgvector
// reachability and SQLite hydration were removed by POSTGRES-MEDIA-CUTOVER;
// media_postgres_ready now covers the SSOT that owns pgvector retrieval and
// media_assets hydration.
type ReadinessReport struct {
	Ready              bool   `json:"ready"`
	Embedder           bool   `json:"embedder"`
	SemanticBackend    bool   `json:"semantic_backend"`
	MediaPostgresReady bool   `json:"media_postgres_ready"`
	WorkspaceEnforced  bool   `json:"workspace_enforced"`
	Timestamp          string `json:"timestamp"`
	IndexVersion       string `json:"index_version,omitempty"`
	Failures           string `json:"failures,omitempty"`
}
