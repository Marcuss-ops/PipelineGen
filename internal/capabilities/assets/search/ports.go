// Package search provides application-layer use cases for media asset search:
// cross-provider search across registered providers, local catalog, and local clips.
//
// Semantic search (vector/hybrid) has been consolidated into
// internal/capabilities/mediasearch This package retains the vector-store
// port types used by mediasearch (VectorStorePort, VectorSearchRequest, etc.).
package search

import (
	"context"
)

// ── SearchBackend & Logger ports ──────────────────────────────────────

type SearchBackend interface {
	Name() string
	Capabilities() []Capability
	Universe() SearchUniverse
	Search(ctx context.Context, q Query) ([]Candidate, error)
}

type Logger interface {
	Info(msg string, keysAndValues ...any)
	Warn(msg string, keysAndValues ...any)
	Debug(msg string, keysAndValues ...any)
	Error(msg string, keysAndValues ...any)
}

type noopLogger struct{}

func (noopLogger) Info(string, ...any)  {}
func (noopLogger) Warn(string, ...any)  {}
func (noopLogger) Debug(string, ...any) {}
func (noopLogger) Error(string, ...any) {}

type ChannelEncoder interface {
	EmbedTextQuery(ctx context.Context, text string) ([]float32, error)
}

type EmbeddingChannelRegistry interface {
	EmbedQuery(ctx context.Context, channel string, text string) ([]float32, error)
}

// ── Provider search ports ─────────────────────────────────────────────

// SearchRequest is the canonical search input.
type SearchRequest struct {
	Query     string
	MediaType string // "", "video", "image", "audio", "all"
	Limit     int
	Sort      string
}

// SearchCandidate is a single search result from a provider.
type SearchCandidate struct {
	SourceRef    string
	Title        string
	ThumbnailURL string
	PreviewURL   string
	Duration     float64
	Score        float64
}

// SearchResult is the output of a provider search.
type SearchResult struct {
	Candidates    []SearchCandidate
	NextPageToken string
}

// SearchProviderPort searches media from a single source.
type SearchProviderPort interface {
	Name() string
	Capabilities() []string
	Search(ctx context.Context, req SearchRequest) (*SearchResult, error)
}

// SearchProviderRegistry fans out searches across registered providers.
type SearchProviderRegistry interface {
	SearchProviders() []SearchProviderPort
}

// ── Typed cross-provider response ─────────────────────────────────────

// CrossSearchResponse is the typed result of a cross-provider search.
type CrossSearchResponse struct {
	Query   string                    `json:"query"`
	Type    string                    `json:"type"`
	Results map[string]ProviderResult `json:"results"`
}

// ProviderResult holds results from a single provider or local source.
type ProviderResult struct {
	Count   int               `json:"count"`
	Results []SearchCandidate `json:"results"`
	Source  string            `json:"source,omitempty"`
	Error   string            `json:"error,omitempty"`
}

// ── Vector store ports (used by mediasearch) ──────────────────────────

// VectorStorePort is the canonical vector store interface consumed by
// mediasearch. Implementations live in platform/pgvector.
type VectorStorePort interface {
	Search(ctx context.Context, req VectorSearchRequest) ([]VectorSearchResult, error)
	HybridSearch(ctx context.Context, req HybridSearchRequest) ([]VectorSearchResult, error)
}

// VectorSearchRequest is the input for an ANN vector search.
type VectorSearchRequest struct {
	QueryVector    []float32
	VectorName     string
	Limit          int
	MinScore       float64
	Source         string
	Category       string
	MediaType      string
	Language       string
	LifecycleState []string // searchable lifecycle allow-list propagated to the pgvector filter
	// AssetKind / SemanticRole are the canonical taxonomy equality
	// dimensions (media_assets.asset_kind / semantic_role), distinct from
	// Source (physical provenance). The PostgreSQL media plane compiles them
	// into its WHERE fragment; adapters that predate them may ignore them.
	AssetKind    string
	SemanticRole string
	// FolderID / FolderRecursive narrow the vector leg to a catalog folder
	// subtree (ticket 10). They must be compiled here too: a folder filter
	// honoured only by the lexical leg silently mixes out-of-folder clips
	// into a hybrid/ANN answer.
	FolderID        string
	FolderRecursive bool
	// SourceID is the exact identity filter (catalog id, provider video id,
	// or Drive file id). It must reach BOTH the lexical and ANN/Hybrid legs:
	// a source-scoped text query that drops it returns the whole catalog
	// instead of the requested video's clips (ticket 22).
	SourceID    string
	WorkspaceID string // VECTOR-004: tenant isolation filter (applied to pgvector payload)
	IsSystem    bool   // ADMIN scope bypass — skips workspace isolation for admin users
}

// VectorSearchResult is a single match from a vector search.
//
// VECTOR-001 (June 2026): LocalPath and DriveLink have been removed.
// Server-internal locators do not belong in the search contract;
// clients that need a signed URL for an asset should go through
// the delivery service (delivery.Signer.BuildAuthorizedURL).
type VectorSearchResult struct {
	AssetID       string  `json:"asset_id"`
	VectorPointID string  `json:"vector_point_id,omitempty"`
	Score         float64 `json:"score"`
	Reason        string  `json:"reason,omitempty"`
	Source        string  `json:"source"`
	Name          string  `json:"name"`
	// Title is the human-readable asset title. It is distinct from Name (the
	// canonical filename-derived name): the semantic backend prefers Title for
	// display and falls back to Name when the SSOT has no title, so a clip hit
	// reads "IRON MIKE TYSON IN ACTION" instead of "clip_010.mp4".
	Title          string   `json:"title,omitempty"`
	Category       string   `json:"category,omitempty"`
	MediaType      string   `json:"media_type,omitempty"`
	Style          string   `json:"style,omitempty"`
	Language       string   `json:"language,omitempty"`
	YouTubeVideoID string   `json:"youtube_video_id,omitempty"`
	YouTubeURL     string   `json:"youtube_url,omitempty"`
	StartTime      string   `json:"start_time,omitempty"`
	EndTime        string   `json:"end_time,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	SearchText     string   `json:"search_text,omitempty"`
}

// HybridSearchRequest combines dense and sparse vectors for hybrid search.
//
// PR2 (fix/pgvector-bm25-indexing): server-side BM25 inference is the
// canonical strategy. The orchestrator passes the raw query text via
// SparseText (plus SparseModel, defaulting to "pgvector/bm25"); pgvector
// then tokenizes + weights + projects the sparse vector on the server.
// Live hybrid retrieval supplies SparseText; pgvector performs the sparse
// projection server-side.
type HybridSearchRequest struct {
	QueryText            string
	DenseVector          []float32
	DenseVectorName      string
	TranscriptVector     []float32
	TranscriptVectorName string
	SparseVectorName     string
	// SparseText (PR2 preferred): raw text that pgvector tokenizes
	// server-side via the SparseModel. When non-empty, the adapter
	// projects it before sending the query; this is the canonical
	// path for live retrieval.
	SparseText string
	// SparseModel is the inference model used to project SparseText
	// into a sparse vector server-side. Empty falls back to
	// "pgvector/bm25" (pgvector server-side default).
	SparseModel    string
	Limit          int
	MinScore       float64
	Source         string
	Category       string
	MediaType      string
	Language       string
	LifecycleState []string // searchable lifecycle allow-list propagated to the pgvector filter
	// AssetKind / SemanticRole: see VectorSearchRequest.AssetKind.
	AssetKind    string
	SemanticRole string
	// FolderID / FolderRecursive: see VectorSearchRequest.FolderID.
	FolderID        string
	FolderRecursive bool
	// SourceID: see VectorSearchRequest.SourceID.
	SourceID    string
	WorkspaceID string // VECTOR-004: tenant isolation filter (applied to pgvector payload)
	IsSystem    bool   // admin/reconcile flag — skips workspace must-clause in CompileVectorFilter
}

// ── Local search ports ────────────────────────────────────────────────

// CatalogSearchResult is a single catalog hit.
type CatalogSearchResult struct {
	ID    string
	Name  string
	Type  string
	Score float64
}

// LocalCatalogPort searches the internal catalog.
type LocalCatalogPort interface {
	SearchAll(ctx context.Context, query string) ([]CatalogSearchResult, error)
}

// LocalClipPort searches local clips.
type LocalClipPort interface {
	SearchClips(ctx context.Context, source, query string) ([]LocalClipResult, error)
}

// LocalClipResult is a single local clip match.
type LocalClipResult struct {
	ID   string
	Name string
}

// ── Config port ───────────────────────────────────────────────────────

// VectorConfig holds named vector dimensions for search.
//
// VECTOR-004 PR1 (June 2026): SparseVectorName is the canonical BM25
// channel in the pgvector IndexSchema (default "bm25_text" — matches
// pgvector.DefaultV3Schema().SparseVectors). The orchestrator fails
// closed with ErrHybridRequiresSparse when mode=hybrid is requested
// with SparseVectorName == "" (or with a query that BM25 cannot
// tokenize into ≥1 valid token).
//
// MinInstantScore stays a single-tunable scalar; per-channel scores
// are owned by the pgvector IndexSchema + Searcher’s RRF fusion, not by
// orchestrator-side heuristics.
type VectorConfig struct {
	TextVectorName       string
	VisualVectorName     string
	AudioVectorName      string
	TranscriptVectorName string
	SparseVectorName     string
	MinInstantScore      float64
}

// ConfigPort provides vector search configuration.
type ConfigPort interface {
	VectorConfig() VectorConfig
}

// ── Canonical channel names ──────────────────────────────────────────

const (
	ChannelText       = "text"
	ChannelTranscript = "transcript"
	ChannelVisual     = "visual"
	ChannelAudio      = "audio"
	ChannelSparse     = "bm25_text"
)

// CanonicalChannelNames returns the closed set of canonical vector channel names.
func CanonicalChannelNames() []string {
	return []string{ChannelText, ChannelTranscript, ChannelVisual, ChannelAudio, ChannelSparse}
}

// QueryEmbedder embeds search queries.
type QueryEmbedder interface {
	Embed(ctx context.Context, text string) ([]float32, error)
}

type MediaReadRepository interface {
	GetMany(ctx context.Context, actor Actor, assetIDs []string) ([]MediaAsset, error)
}

type AssetDeliveryService interface {
	BuildAuthorizedURL(ctx context.Context, workspace Actor, assetID string) (string, error)
}

// SearchableLifecycleStates is the SOLE allow-list of media_assets.lifecycle_state
// values a read path may surface. It contains LifecycleState values only:
// INDEXED and READY are IndexState/AssetState values and can never match the
// lifecycle_state column, so listing them here was a dead policy entry.
var SearchableLifecycleStates = []string{"ACTIVE", "PUBLISHED"}

// IsSearchableLifecycleState is the single decision used by every read path
// (semantic, local, name search) so the allow-list cannot drift per backend.
func IsSearchableLifecycleState(state string) bool {
	for _, allowed := range SearchableLifecycleStates {
		if state == allowed {
			return true
		}
	}
	return false
}

func IsKnownChannel(ch string) bool {
	for _, c := range CanonicalChannelNames() {
		if c == ch {
			return true
		}
	}
	return false
}
