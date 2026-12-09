// Package search — types_query.go holds the canonical request-side
// types for the search capability (PR-SEARCH-PORTS-SPLIT, 2026-07-04).
//
// Pre-split, these types lived in types.go alongside the response-side
// types (Candidate + Result). The split separates them by concern so
// the canonical "what callers send" surface is co-located and the
// canonical "what callers receive" surface lives in types_result.go.
//
// What lives here (request-side):
//   - Capability enum (advertises which MediaTypes a SearchBackend serves)
//   - SearchMode enum (ANN vs. hybrid toggle)
//   - Filters (unified search filter set)
//   - Cursor (opaque pagination token; wire format in cursor.go)
//   - DefaultLimit + MaxLimit (centralised limit bounds)
//   - Actor (tenant identity; promoted to canonical via Commit 2)
//   - Query (canonical orchestrator input)
//
// What lives in types_result.go (response-side): Candidate + Result.
//
// What moved to errors.go: ErrInvalidCursor + ErrEmptyCandidate
// (godlike/06 SSOT — every sentinel in one place).
package search

import (
	"context"
	"strings"
	"time"
)

// ExternalCandidate is a provider result before canonical asset hydration.
// Providers supply source_type + source_ref; only the registry may populate
// KnownAssetID.
type ExternalCandidate struct {
	SourceType   string
	SourceRef    string
	Title        string
	URL          string
	KnownAssetID string
}

type CanonicalIdentity struct {
	AssetID    string
	SourceType string
	SourceRef  string
	Resolved   bool
}

type CanonicalIdentityResolver interface {
	ResolveSource(ctx context.Context, sourceType, sourceRef string) (CanonicalIdentity, error)
	ResolveContent(ctx context.Context, contentSHA256 string) (CanonicalIdentity, error)
}

type noopCanonicalIdentityResolver struct{}

func NewNoopCanonicalIdentityResolver() CanonicalIdentityResolver {
	return noopCanonicalIdentityResolver{}
}

func (noopCanonicalIdentityResolver) ResolveSource(_ context.Context, sourceType, sourceRef string) (CanonicalIdentity, error) {
	return CanonicalIdentity{SourceType: sourceType, SourceRef: sourceRef}, nil
}

func (noopCanonicalIdentityResolver) ResolveContent(_ context.Context, _ string) (CanonicalIdentity, error) {
	return CanonicalIdentity{}, nil
}

// ── Capability enum ────────────────────────────────────────────────
//
// Capability advertises which MediaTypes a SearchBackend serves.
// Aggregator.Eligible filters backends by Query.MediaTypes ∩ Backend.Capabilities.
type Capability string

const (
	CapVideo Capability = "video"
	CapImage Capability = "image"
	CapAudio Capability = "audio"
	CapMusic Capability = "music"
)

// ── RetrievalMode enum ─────────────────────────────────────────────
//
// RetrievalMode selects HOW the catalog is searched: ANN (dense vector
// nearest-neighbour) vs hybrid (dense + sparse BM25 RRF fusion). It is
// intentionally a SEPARATE axis from SearchUniverse (WHERE the search
// runs). RetrievalMode is only meaningful for catalog backends that
// own an embedding pipeline (the semantic backend); discovery
// backends ignore it.
//
// PR-SEARCH-UNIVERSE (2026-08): the historical SearchMode was renamed
// to RetrievalMode to remove the naming collision with SearchUniverse.
// SearchMode + SearchModeANN + SearchModeHybrid remain as deprecated
// aliases so existing callers keep compiling during the migration
// window (same Go-level identity, errors.Is / type comparison
// transparent).
type RetrievalMode string

const (
	RetrievalModeANN    RetrievalMode = "ann"
	RetrievalModeHybrid RetrievalMode = "hybrid"
)

// SearchMode is the deprecated alias of RetrievalMode. New code MUST
// use RetrievalMode; the alias exists only for migration compatibility.
type SearchMode = RetrievalMode

const (
	// Deprecated: use RetrievalModeANN.
	SearchModeANN = RetrievalModeANN
	// Deprecated: use RetrievalModeHybrid.
	SearchModeHybrid = RetrievalModeHybrid
)

// ParseRetrievalMode maps a wire mode string to a typed RetrievalMode.
// Empty or unknown values default to RetrievalModeHybrid. This keeps
// mode mapping in the canonical search package so transport code does
// not hardcode the constants.
func ParseRetrievalMode(s string) RetrievalMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(RetrievalModeANN):
		return RetrievalModeANN
	case string(RetrievalModeHybrid):
		return RetrievalModeHybrid
	default:
		return RetrievalModeHybrid
	}
}

// ParseMode is the deprecated alias of ParseRetrievalMode.
func ParseMode(s string) RetrievalMode { return ParseRetrievalMode(s) }

// ── SearchUniverse enum ────────────────────────────────────────────
//
// SearchUniverse selects WHERE the search runs — the orthogonal axis to
// RetrievalMode. It closes the historical "ogni volta risultati
// diversi" class by making the catalog/discovery separation explicit:
//
//   - SearchCatalog   : canonical index only (pgvector → SQLite hydrate;
//     the local SQLite backend). NO live provider call. Reproducible.
//     images). NO pgvector call. Produces ExternalCandidate-shaped hits.
//   - SearchBlended   : catalog + discovery, deduped via the canonical
//     identity resolver (source_type|source_ref).
//
// Empty Universe defaults to SearchCatalog (the canonical default for
// source.search, script generation, VidRush, automatic clip selection
// and existing-stock reuse). SearchBlended is a QUERY-level value only:
// a SearchBackend reports SearchCatalog or SearchDiscovery, never
// SearchBlended.
type SearchUniverse string

const (
	SearchCatalog   SearchUniverse = "catalog"
	SearchDiscovery SearchUniverse = "discovery"
	SearchBlended   SearchUniverse = "blended"
)

// IsValidUniverse reports whether s (trimmed, case-insensitive) is one
// of the canonical closed-set values. Empty input is NOT valid here —
// the empty→catalog default is applied by EffectiveUniverse/ParseUniverse,
// while transport code uses IsValidUniverse to reject a non-empty
// unknown value with 400.
func IsValidUniverse(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(SearchCatalog), string(SearchDiscovery), string(SearchBlended):
		return true
	default:
		return false
	}
}

// ParseUniverse maps a wire universe string to a typed SearchUniverse.
// Empty or unknown values default to SearchCatalog (the canonical
// default — unknown values are NOT silently widened to blended).
func ParseUniverse(s string) SearchUniverse {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(SearchDiscovery):
		return SearchDiscovery
	case string(SearchBlended):
		return SearchBlended
	default:
		return SearchCatalog
	}
}

// ── Filters ─────────────────────────────────────────────────────────
//
// Filters is the unified search filter set.
// Bidirectional alias: mediasearch.MediaSearchFilter = search.Filters.
//
// Field names match legacy MediaSearchFilter 1:1 (Source / MediaType /
// Category / Language / Tags / DurationMsMin) so the byte-equivalence
// test on /internal/v1/media/search survives both PR 8 (alias-only) and
// PR 10 (alias-with-removed-local-def). Sort and PublishedAfter are optional
// discovery-provider controls and do not alter catalog filtering.
type Filters struct {
	Source    string
	MediaType string
	Category  string
	Language  string
	Tags      []string // AND semantics: every tag must be present
	// AssetKind / SemanticRole are the canonical TAXONOMY dimensions
	// (media_assets.asset_kind / semantic_role).
	//
	// They are NOT interchangeable with Source. Source is physical
	// script, …); AssetKind/SemanticRole are the asset FAMILY and its usage
	// intent. A stock clip acquired from YouTube is source="youtube" with
	// asset_kind="stock_video" / semantic_role="stock", so a family query
	// MUST be expressible without overloading Source — otherwise the only
	// way to ask for "stock clips" is to ask for provenance, which silently
	// excludes every YouTube-acquired stock clip.
	//
	// Both are equality filters, trimmed, and empty means "no constraint".
	AssetKind     string
	SemanticRole  string
	DurationMsMin int // inclusive lower bound on duration (videos only)
	DurationMsMax int // inclusive upper bound on duration (videos only)
	// AssemblyReady is tri-state: nil keeps every row, true keeps only rows
	// whose measured bitstream is VELOX_ASSEMBLY_READY_V1, false keeps only
	// rows that are measured and not ready. Unmeasured rows never satisfy
	// either boolean: "unknown" is not "ready".
	AssemblyReady *bool
	// SourceID is an exact provider identity (YouTube video id, Drive file id,
	// or catalog asset id). A free-text query cannot answer "this exact clip".
	SourceID string
	// FolderID scopes the catalog read to one folder; FolderRecursive includes
	// every descendant folder. This is what makes "what is inside this Drive
	// folder?" answerable without listing the tree by hand (ticket 10).
	FolderID        string
	FolderRecursive bool
	// Sort is forwarded to discovery providers that support native sorting.
	Sort string
	// PublishedAfter is forwarded to providers with native publication-date filters.
	PublishedAfter *time.Time
}

// InferCategoryFromQuery applies the shared media-taxonomy vocabulary to
// natural-language queries when the caller did not provide an explicit
// category filter. It is intentionally conservative: an explicit filter
// remains authoritative and ambiguous queries remain unfiltered.
func InferCategoryFromQuery(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, term := range []string{"interview", "interviews", "press conference", "press conferences", "backstage"} {
		if strings.Contains(t, term) {
			return "interview"
		}
	}
	for _, term := range []string{"training", "train", "gym", "workout"} {
		if strings.Contains(t, term) {
			return "training"
		}
	}
	for _, term := range []string{"fight", "fights", "knockout", "knockouts", "knockdown", "ring", "boxing"} {
		if strings.Contains(t, term) {
			return "fight"
		}
	}
	return ""
}

// ── Cursor ──────────────────────────────────────────────────────────
//
// Cursor is an opaque pagination token. Wire format is base64url(JSON
// {"v":1,"items":[{"a","s","src"},…]}). Encoder/Decoder live in cursor.go.
// Empty Cursor = first page.
type Cursor string

// ── Limit bounds ────────────────────────────────────────────────────
//
// Centralised limit constants used internally by the aggregator and
// referenced by SearchAdapter impls. Handler-level defaults stay in
// each handler (legacy handler limits preserved).
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// ── Actor ────────────────────────────────────────────────────────────
//
// Actor carries the tenant identity propagated to every backend.
// PR-1 spec: "L'adapter deve inoltrare il contesto reale, senza
// forzare IsAdmin". Wire shape: middleware extracts the Identity
// (JWT, mTLS, session token), authenticates it, and sets the
// corresponding Actor fields before invoking the handler. The
// search package delegates authentication to upstream layers —
// an Actor with WorkspaceID=="" is rejected by the semantic
// backend (VECTOR-004 ErrMissingWorkspace contract) rather than
// silently degraded to admin. Field names are public so JSON
// encoding for cross-service calls stays simple.
type Actor struct {
	WorkspaceID string // tenant workspace; empty disables semantic backend
	UserID      string // optional user-level identifier for audit
	IsAdmin     bool   // admin principals may pick arbitrary workspaces
	IsSystem    bool   // explicit cross-workspace/system scope for admin/reconcile paths
}

// IsZero reports whether the Actor has no identity fields set.
// Equivalent to Actor{} but cheaper to read in hot paths; used by
// the semantic backend to decide whether to fall back to the
// composition-time default workspace.
func (a Actor) IsZero() bool {
	return a.WorkspaceID == "" && a.UserID == "" && !a.IsAdmin && !a.IsSystem
}

// ── Query ───────────────────────────────────────────────────────────
//
// Query is the canonical orchestrator input. One type for all backends.
// Text is trimmed by SearchAggregator before fanout (callers MAY pass
// already-trimmed text — idempotent). Sources []string empty = "all
// registered backends". MediaTypes []string empty = "all capabilities".
//
// PR-1 (June 2026): Actor carries tenant identity down to every
// backend. Handlers MUST set it from auth middleware; backends MUST
// forward it instead of substituting default values.
type Query struct {
	Text           string   // trimmed before fanout
	Hash           string   // PR-2 (June 2026): when non-empty, hash-match backends answer; text-match backends ignore
	Sources        []string // empty = all from registry; aliases resolved via ResolveCanonicals
	MediaTypes     []string // empty = all ("video","image","audio","music")
	Filters        Filters
	Limit          int        // 0 → aggregator defaults to DefaultLimit, capped MaxLimit
	Cursor         string     // opaque base64-JSON; "" = first page
	Mode           SearchMode // applied to the semantic backend only
	Actor          Actor      // PR-1: tenant identity forwarded to every backend
	MinScore       float64    // 0 → use backend default (semanticMinScore 0.50); >0 overrides the score floor
	AllowExternal  bool       // advisory hint: when false, external provider backends should be skipped
	CacheRead      bool       // advisory hint for backends that serve cached content
	PreferApproved bool       // advisory hint for backends that track approval state

	// Universe selects WHERE the search runs (catalog / discovery /
	// blended). Empty defaults to SearchCatalog via EffectiveUniverse.
	// This is the orthogonal axis to Mode (retrieval mode).
	Universe SearchUniverse
}

// EffectiveUniverse returns the query's universe with the canonical
// empty→catalog default applied. SearchBlended is a valid query-level
// value and is returned verbatim.
func (q Query) EffectiveUniverse() SearchUniverse {
	if q.Universe == "" {
		return SearchCatalog
	}
	return q.Universe
}
