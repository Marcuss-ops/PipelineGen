// Package media — media_searcher.go is the pgvector implementation of the
// canonical search.VectorStorePort (internal/capabilities/assets/search/
// ports.go). It is the read-side twin of VectorSurfaceWriter: candidates
// are retrieved by cosine ANN over media_embeddings, hard scalar filters
// (workspace, lifecycle, source, category, media_type, language) are
// enforced INSIDE the same SQL query, and returned metadata is hydrated
// from media_assets in the same PostgreSQL SSOT — no second database, no
// projection drift, no external vector store on the media path.
//
// Scope contract (mirrors pgvector.CompileVectorFilter invariants):
//   - WorkspaceID must-clause is ALWAYS present when IsSystem is false.
//     An empty WorkspaceID with IsSystem=false fails closed; the reserved
//     "default" sentinel is rejected exactly like the pgvector compiler.
//   - LifecycleState allow-list is ALWAYS present (defaults to {"ACTIVE"}).
//   - Optional equality filters drop out when empty — no zero-value
//     predicates that would degrade the plan.
//
// MinScore semantics: pgvector cosine distance d ∈ [0,2] maps to
// similarity 1 - d (identical to the documented pgvector recipe and
// monotonic with pgvector cosine scores). Rows below MinScore are dropped.
//
// Family pinning (POSTGRES-MEDIA-CUTOVER ANN contract): every search is
// restricted to ONE registered (embedding_type, model_id) family resolved
// through the fail-closed ActiveEmbeddingFamily registry. The family
// predicate (a) keeps incompatible vector spaces out of one ranking, and
// (b) lets the planner match the per-family HNSW partial index created by
// 003_media_hnsw_indexes.sql — the ORDER BY operand is cast to the
// family's exact vector(dim), which is the expression the partial index
// is built on. Zero registered families fail closed (typed error, never
// an unscoped scan mixing every model's vectors); more than one family
// per channel fails closed too (ActiveEmbeddingFamily "ambiguous") — an
// operator must pin the production model before search.
package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	appsearch "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// annEfSearch is the HNSW candidate window used for every media query.
//
// The pgvector default (40) is enough for an unfiltered nearest-neighbour
// lookup, but the media search SQL applies the asset filters AFTER the
// HNSW index scan (media_type, source, category, lifecycle, ...). A
// selective filter can therefore discard every one of the 40 candidates
// even when the true nearest neighbour matches the filter: the index returns
// 40 images, the join keeps only videos, and the caller sees zero results.
// Raising the window keeps enough candidates for the post-index filters;
// the exact-scan fallback below covers the remaining cases (and older
// pgvector versions without the hnsw.ef_search GUC).
const annEfSearch = 400

// mediaQueryer is the read surface shared by *sql.DB and *sql.Tx. The ANN
// path runs on a transaction so SET LOCAL can tune the HNSW window for this
// query only and never leak the setting into the connection pool.
type mediaQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// MediaSearcher implements appsearch.VectorStorePort against the
// PostgreSQL media SSOT (pgvector).
type MediaSearcher struct {
	db *sql.DB
}

// Compile-time assertion: MediaSearcher satisfies the canonical port.
// Drift on the interface is a build failure, not a runtime panic.
var _ appsearch.VectorStorePort = (*MediaSearcher)(nil)

// NewMediaSearcher constructs the pgvector searcher. db is required.
func NewMediaSearcher(db *sql.DB) *MediaSearcher {
	if db == nil {
		panic("media.NewMediaSearcher: db is required")
	}
	return &MediaSearcher{db: db}
}

// SystemSearchRequest builds a cross-workspace admin/reconcile ANN
// request (IsSystem=true): the only sanctioned escape hatch from the
// workspace must-clause, mirroring pgvector.CompileVectorFilter semantics.
func SystemSearchRequest(queryVector []float32) appsearch.VectorSearchRequest {
	return appsearch.VectorSearchRequest{
		QueryVector: queryVector,
		VectorName:  appsearch.ChannelText,
		IsSystem:    true,
	}
}

// embeddingFamily is one pinned (embedding_type, model_id, dim) triple.
type embeddingFamily struct {
	embeddingType string
	modelID       string
	dim           int
}

// resolveFamily resolves THE production family for a channel through the
// fail-closed ActiveEmbeddingFamily registry contract.
func (s *MediaSearcher) resolveFamily(ctx context.Context, channel string) (embeddingFamily, error) {
	modelID, dim, err := NewVectorSurfaceWriter(s.db).ActiveEmbeddingFamily(ctx, channel)
	if err != nil {
		return embeddingFamily{}, fmt.Errorf("pgvector search: %w", err)
	}
	return embeddingFamily{embeddingType: channel, modelID: modelID, dim: dim}, nil
}

// appendFamilyScope binds the family predicate placeholders and extends
// the WHERE fragment with them. The family placeholders occupy the NEXT
// two positions after the base scope args (len(args)+1 / len(args)+2);
// every later placeholder must be computed AFTER this call.
func appendFamilyScope(where string, args []any, f embeddingFamily, tableAlias string) (string, []any) {
	args = append(args, f.embeddingType)
	args = append(args, f.modelID)
	where = fmt.Sprintf("%s\n\t\t  AND %s.embedding_type = $%d\n\t\t  AND %s.model_id = $%d",
		where, tableAlias, len(args)-1, tableAlias, len(args))
	return where, args
}

// Search runs a cosine ANN query over the pinned production family of the
// requested channel with hard scalar filters compiled in-query. The
// ORDER BY operand carries the typed vector(dim) cast — the exact
// expression of the per-family HNSW partial index (003) — so the planner
// can prove the partial predicate matches and plan an Index Scan instead
// of a Seq Scan.
func (s *MediaSearcher) Search(ctx context.Context, req appsearch.VectorSearchRequest) ([]appsearch.VectorSearchResult, error) {
	channel := strings.TrimSpace(req.VectorName)
	if channel == "" {
		channel = appsearch.ChannelText
	}
	family, err := s.resolveFamily(ctx, channel)
	if err != nil {
		return nil, err
	}
	where, args, err := compileMediaSearchWhere(req.WorkspaceID, req.IsSystem, mediaSearchFilterDims{
		source: req.Source, category: req.Category, mediaType: req.MediaType, language: req.Language,
		assetKind: req.AssetKind, semanticRole: req.SemanticRole,
		folderID: req.FolderID, folderRecursive: req.FolderRecursive,
		sourceID: req.SourceID,
	}, req.LifecycleState)
	if err != nil {
		return nil, err
	}
	limit, err := normalizeSearchLimit(req.Limit)
	if err != nil {
		return nil, err
	}
	if len(req.QueryVector) == 0 {
		return nil, fmt.Errorf("pgvector search: query vector is required")
	}
	vec, err := pgVectorLiteral(req.QueryVector)
	if err != nil {
		return nil, fmt.Errorf("pgvector search: %w", err)
	}
	if len(req.QueryVector) != family.dim {
		return nil, fmt.Errorf("pgvector search: query vector dim %d does not match registered %s family dim %d (model %s)",
			len(req.QueryVector), channel, family.dim, family.modelID)
	}

	// Family scope FIRST: its two placeholders precede the vector/limit
	// bindings, and the WHERE fragment gains the family predicate.
	where, args = appendFamilyScope(where, args, family, "e")
	// The vector literal is bound ONCE and referenced by both the
	// similarity projection and the ORDER BY (same placeholder index).
	vecPlaceholder := len(args) + 1
	limitPlaceholder := vecPlaceholder + 1
	query := fmt.Sprintf(`
		SELECT e.asset_id,
		       1 - (e.embedding::vector(%[1]d) <=> $%[2]d::vector) AS similarity,
		       %[3]s
		FROM media_embeddings e
		JOIN media_assets a ON a.id = e.asset_id
		%[4]s
		ORDER BY e.embedding::vector(%[1]d) <=> $%[2]d::vector
		LIMIT $%[5]d
	`, family.dim, vecPlaceholder, mediaSearcherHydrationColumns, where, limitPlaceholder)
	args = append(args, vec, limit)

	return s.runANNQuery(ctx, query, args, req.MinScore)
}

// HybridSearch fuses the dense ANN ranking with lexical BM25 relevance
// over media_assets.search_text (to_tsquery) using weighted RRF — the
// pgvector-native analogue of pgvector server-side BM25 fusion. The dense
// channel carries the semantic signal; the lexical channel carries exact
// term matching; the fusion is computed in-database over the same SSOT.
// The dense leg is pinned to the production family of the channel (same
// contract as Search, including the typed vector(dim) cast that exposes
// the HNSW partial index to the planner).
func (s *MediaSearcher) HybridSearch(ctx context.Context, req appsearch.HybridSearchRequest) ([]appsearch.VectorSearchResult, error) {
	channel := strings.TrimSpace(req.DenseVectorName)
	if channel == "" {
		channel = appsearch.ChannelText
	}
	family, err := s.resolveFamily(ctx, channel)
	if err != nil {
		return nil, err
	}
	where, args, err := compileMediaSearchWhere(req.WorkspaceID, req.IsSystem, mediaSearchFilterDims{
		source: req.Source, category: req.Category, mediaType: req.MediaType, language: req.Language,
		assetKind: req.AssetKind, semanticRole: req.SemanticRole,
		folderID: req.FolderID, folderRecursive: req.FolderRecursive,
		sourceID: req.SourceID,
	}, req.LifecycleState)
	if err != nil {
		return nil, err
	}
	limit, err := normalizeSearchLimit(req.Limit)
	if err != nil {
		return nil, err
	}
	if len(req.DenseVector) == 0 {
		return nil, fmt.Errorf("pgvector hybrid search: dense vector is required")
	}
	vec, err := pgVectorLiteral(req.DenseVector)
	if err != nil {
		return nil, fmt.Errorf("pgvector hybrid search: %w", err)
	}
	if len(req.DenseVector) != family.dim {
		return nil, fmt.Errorf("pgvector hybrid search: dense vector dim %d does not match registered %s family dim %d (model %s)",
			len(req.DenseVector), channel, family.dim, family.modelID)
	}

	// The sparse-text path (SparseText) is the canonical live-retrieval
	// surface (PR2 parity). A pre-computed SparseVector has no pgvector
	// translation and is rejected fail-closed.
	if strings.TrimSpace(req.SparseText) == "" {
		return nil, fmt.Errorf("pgvector hybrid search: SparseText is required (pre-computed sparse vectors are not supported)")
	}

	// Placeholder map (computed in binding order): base scope args, then
	// family type/model, then dense vector, limit, sparse text.
	denseWhere, args := appendFamilyScope(where, args, family, "e")
	vecPh := len(args) + 1
	limitPh := vecPh + 1
	sparsePh := vecPh + 2

	// Weighted reciprocal-rank fusion, computed inside the same query:
	// rank positions from the ANN leg and the ts_rank leg are fused per
	// asset, then ordered by fused score. k=1 mirrors pgvector's RRF
	// constant so score scales stay comparable across engines. Only the
	// dense leg is family-scoped (lexical ranking reads media_assets).
	query := fmt.Sprintf(`
		WITH dense AS (
		    SELECT e.asset_id,
		           row_number() OVER (ORDER BY e.embedding::vector(%[6]d) <=> $%[1]d::vector) AS rank
		    FROM media_embeddings e
		    JOIN media_assets a ON a.id = e.asset_id
		    %[2]s
		    ORDER BY e.embedding::vector(%[6]d) <=> $%[1]d::vector
		    LIMIT $%[3]d
		),
		lexical AS (
		    SELECT a.id AS asset_id,
		           row_number() OVER (ORDER BY ts_rank(to_tsvector('english', a.search_text),
		               to_tsquery('english', websearch_to_tsquery('english', $%[5]d)::text)) DESC) AS rank
		    FROM media_assets a
		    %[7]s
		      AND to_tsvector('english', a.search_text) @@ websearch_to_tsquery('english', $%[5]d)
		    LIMIT $%[3]d
		),
		fused AS (
		    SELECT asset_id, SUM(score) AS similarity
		    FROM (
		        SELECT asset_id, 1.0 / (1 + rank) AS score FROM dense
		        UNION ALL
		        SELECT asset_id, 1.0 / (1 + rank) AS score FROM lexical
		    ) scored
		    GROUP BY asset_id
		)
		SELECT f.asset_id, f.similarity, %[8]s
		FROM fused f
		JOIN media_assets a ON a.id = f.asset_id
		ORDER BY f.similarity DESC
		LIMIT $%[3]d
	`, vecPh, denseWhere, limitPh, sparsePh, sparsePh, family.dim, where, mediaSearcherHydrationColumns)
	args = append(args, vec, limit, req.SparseText)

	var out []appsearch.VectorSearchResult
	err = s.withANNQuery(ctx, func(tx *sql.Tx) error {
		var qerr error
		out, qerr = s.queryResults(ctx, tx, req.MinScore, query, args...)
		if qerr != nil || len(out) > 0 {
			return qerr
		}
		if _, exactErr := tx.ExecContext(ctx, `SET LOCAL enable_indexscan = off`); exactErr != nil {
			return qerr
		}
		out, qerr = s.queryResults(ctx, tx, req.MinScore, query, args...)
		return qerr
	})
	return out, err
}

// runANNQuery executes the ANN query on a transaction with a wider HNSW
// candidate window. When the filtered ANN leg yields no rows it retries the
// same query with the index disabled, so a selective filter can never turn a
// matching asset into a false "no results" page.
func (s *MediaSearcher) runANNQuery(ctx context.Context, query string, args []any, minScore float64) ([]appsearch.VectorSearchResult, error) {
	var out []appsearch.VectorSearchResult
	err := s.withANNQuery(ctx, func(tx *sql.Tx) error {
		var qerr error
		out, qerr = s.queryResults(ctx, tx, minScore, query, args...)
		if qerr != nil || len(out) > 0 {
			return qerr
		}
		// The HNSW index returned only candidates that the asset filters
		// removed. Fall back to an exact scan inside the same transaction;
		// correctness is owned by the query, not by the approximate index.
		if _, exactErr := tx.ExecContext(ctx, `SET LOCAL enable_indexscan = off`); exactErr != nil {
			return qerr
		}
		out, qerr = s.queryResults(ctx, tx, minScore, query, args...)
		return qerr
	})
	return out, err
}

// withANNQuery pins a transaction and widens the HNSW candidate window for
// this statement only. SET LOCAL is intentionally used instead of a
// session-level SET: the database/sql pool would otherwise carry the tuning
// into unrelated requests. The vector GUC is registered by touching the
// vector type first; if the running pgvector predates hnsw.ef_search, the
// query falls back to an exact scan instead of returning a truncated page.
func (s *MediaSearcher) withANNQuery(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("pgvector search: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Loading the vector type registers the hnsw.* custom GUCs in this
	// session before SET LOCAL is parsed.
	if _, err := tx.ExecContext(ctx, `SELECT '[1]'::vector`); err != nil {
		return fmt.Errorf("pgvector search: load vector type: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL hnsw.ef_search = %d", annEfSearch)); err != nil {
		// Older pgvector: no tuning GUC. Use the exact scan rather than the
		// default 40-candidate window that can lose filtered matches.
		if _, exactErr := tx.ExecContext(ctx, `SET LOCAL enable_indexscan = off`); exactErr != nil {
			return fmt.Errorf("pgvector search: configure ANN scan: %w (exact fallback: %v)", err, exactErr)
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("pgvector search: commit: %w", err)
	}
	return nil
}

// mediaSearcherHydrationColumns is the media_assets projection the search scan
// expects, in assetRow field order. It is alias-qualified because both ranking
// queries already join media_assets AS a, which lets hydration happen in the
// SAME statement as the ranking: one query, one snapshot, and the workspace /
// lifecycle predicates that admitted the hit also apply to the hydrated row.
const mediaSearcherHydrationColumns = `
	a.id, a.name, a.title, a.source, a.media_type, a.category, a.language,
	a.tags, a.search_text, a.duration_ms, a.lifecycle_state,
	a.youtube_video_id, a.youtube_url, a.start_time, a.end_time, a.style`

// scanTargets returns the scan destinations for the hydration projection, in
// the exact order declared by mediaSearcherHydrationColumns.
func (a *assetRow) scanTargets() []any {
	return []any{
		&a.ID, &a.Name, &a.Title, &a.Source, &a.MediaType, &a.Category, &a.Language,
		&a.Tags, &a.SearchText, &a.DurationMs, &a.LifecycleState,
		&a.YouTubeVideoID, &a.YouTubeURL, &a.StartTime, &a.EndTime, &a.Style,
	}
}

// queryResults executes an (asset_id, similarity, hydration columns) query and
// returns the ranked, fully hydrated results.
//
// Hydration is part of the ranking statement instead of a per-hit follow-up
// query. The previous shape ran one fetchAsset per admitted row (N+1: 101
// statements for a 100-result page) and re-read the asset WITHOUT repeating the
// workspace/lifecycle predicates, so a concurrently retired asset could still
// be returned. Both problems disappear when the row is projected by the query
// that admitted it. Rows below MinScore are dropped after the scan.
func (s *MediaSearcher) queryResults(ctx context.Context, q mediaQueryer, minScore float64, query string, args ...any) ([]appsearch.VectorSearchResult, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("pgvector search: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]appsearch.VectorSearchResult, 0, 32)
	for rows.Next() {
		var asset assetRow
		var assetID string
		var score float64
		dest := append([]any{&assetID, &score}, asset.scanTargets()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("pgvector search: scan: %w", err)
		}
		if minScore > 0 && score < minScore {
			continue
		}
		result := assetToVectorSearchResult(&asset)
		result.Score = score
		out = append(out, result)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pgvector search: iterate: %w", err)
	}
	return out, nil
}

// assetRow is the hydration projection of media_assets.
type assetRow struct {
	ID             string
	Name           string
	Title          string
	Source         string
	MediaType      string
	Category       string
	Language       string
	Tags           string
	SearchText     string
	DurationMs     int64
	LifecycleState string
	YouTubeVideoID string
	YouTubeURL     string
	StartTime      string
	EndTime        string
	Style          string
	// AssetKind / SemanticRole are the canonical taxonomy dimensions
	// (media_assets.asset_kind / semantic_role).
	AssetKind    string
	SemanticRole string
	// MetadataJSON is scanned only by the GetMany hydration projection (the
	// ranking queries use mediaSearcherHydrationColumns + scanTargets and do
	// not select it). It carries the measured bitstream facts (ticket 09).
	MetadataJSON string
}

// assetToVectorSearchResult maps a hydrated SSOT row onto the canonical
// result DTO. The point-ID surface (VectorPointID) is intentionally left
// empty — there is no external vector store point on this path; the asset ID is the
// identity (godlike/06: PostgreSQL is the only media authority).
func assetToVectorSearchResult(a *assetRow) appsearch.VectorSearchResult {
	if a == nil {
		return appsearch.VectorSearchResult{}
	}
	return appsearch.VectorSearchResult{
		AssetID:        a.ID,
		Score:          0,
		Source:         a.Source,
		Name:           a.Name,
		Title:          a.Title,
		Category:       a.Category,
		MediaType:      a.MediaType,
		Style:          a.Style,
		Language:       a.Language,
		YouTubeVideoID: a.YouTubeVideoID,
		YouTubeURL:     a.YouTubeURL,
		StartTime:      a.StartTime,
		EndTime:        a.EndTime,
		Tags:           decodeTagsJSON(a.Tags),
		SearchText:     a.SearchText,
	}
}

// decodeTagsJSON parses a string-array column (media_assets.tags,
// search_terms…). The format contract and its codec have a single owner:
// internal/kernel/asset/detail (ParseStringArrayColumn — ” and '[]' both
// mean "no terms", malformed JSON degrades to nil, never a crash).
func decodeTagsJSON(raw string) []string {
	return detail.ParseStringArrayColumn(raw)
}

// mediaSearchFilterDims carries the scalar equality dimensions the pgvector
// WHERE fragment compiles. It is a struct rather than a positional parameter
// list so that adding a filter dimension cannot silently shift the arguments
// of an ever-longer call (the two call sites pass nine facts).
//
// The four provenance/classification dimensions and the two TAXONOMY
// dimensions are deliberately separate: source is where the bytes came from,
// while asset_kind / semantic_role are the asset family and its usage intent.
// A stock clip acquired from YouTube is source="youtube" with
// asset_kind="stock_video" / semantic_role="stock", so both must be
// expressible independently.
type mediaSearchFilterDims struct {
	source       string
	category     string
	mediaType    string
	language     string
	assetKind    string
	semanticRole string
	// folder scope (ticket 10): the ANN leg must honour the same folder
	// filter as the lexical leg, or a filtered search silently mixes clips
	// from outside the requested folder.
	folderID        string
	folderRecursive bool
	// sourceID is the exact identity filter (catalog id, provider video id,
	// Drive file id). The ANN/Hybrid legs must compile it too (ticket 22):
	// dropping it on a text query returns the whole catalog instead of the
	// requested video's clips.
	sourceID string
}

// compileMediaSearchWhere builds the WHERE fragment shared by Search and
// HybridSearch. Invariants mirror pgvector.CompileVectorFilter:
//   - workspace must-clause ALWAYS present unless IsSystem
//   - lifecycle allow-list ALWAYS present (default {"ACTIVE"})
//   - empty optional filters drop out
func compileMediaSearchWhere(workspaceID string, isSystem bool, dims mediaSearchFilterDims, lifecycleStates []string) (string, []any, error) {
	if !isSystem {
		if strings.TrimSpace(workspaceID) == "" {
			return "", nil, fmt.Errorf("pgvector search: WorkspaceID is required (set IsSystem=true for admin/reconcile paths)")
		}
		if workspaceID == "default" {
			return "", nil, fmt.Errorf(`pgvector search: WorkspaceID is the reserved "default" sentinel; set a real workspace or IsSystem=true`)
		}
	}

	clauses := []string{"a.deleted_at = ''"}
	args := make([]any, 0, 8)

	if !isSystem {
		args = append(args, workspaceID)
		clauses = append(clauses, fmt.Sprintf("a.workspace_id = $%d", len(args)))
	}

	for _, eq := range []struct {
		col   string
		value string
	}{
		{"source", strings.TrimSpace(dims.source)},
		{"category", strings.TrimSpace(dims.category)},
		{"media_type", strings.TrimSpace(dims.mediaType)},
		{"language", strings.TrimSpace(dims.language)},
		// Canonical taxonomy dimensions (GIN-indexable equality on the media
		// SSOT). Compiled in-database so the ANN/Hybrid legs narrow BEFORE
		// the LIMIT rather than being post-filtered after it.
		{"asset_kind", strings.TrimSpace(dims.assetKind)},
		{"semantic_role", strings.TrimSpace(dims.semanticRole)},
	} {
		if eq.value == "" {
			continue
		}
		args = append(args, eq.value)
		clauses = append(clauses, fmt.Sprintf("a.%s = $%d", eq.col, len(args)))
	}

	if sourceID := strings.TrimSpace(dims.sourceID); sourceID != "" {
		args = append(args, sourceID)
		idx := len(args)
		clauses = append(clauses, fmt.Sprintf("(a.id = $%d OR a.source_video_id = $%d OR a.drive_file_id = $%d)", idx, idx, idx))
	}

	if len(lifecycleStates) == 0 {
		lifecycleStates = []string{"ACTIVE"}
	}
	placeholders := make([]string, 0, len(lifecycleStates))
	for _, s := range lifecycleStates {
		args = append(args, strings.TrimSpace(s))
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	clauses = append(clauses, fmt.Sprintf("a.lifecycle_state IN (%s)", strings.Join(placeholders, ", ")))

	where := "WHERE " + strings.Join(clauses, "\n\t\t  AND ")
	where, args = appendMediaFolderScope(where, args, dims.folderID, dims.folderRecursive, "a.")
	return where, args, nil
}

// normalizeSearchLimit clamps the requested limit into the canonical
// bounds shared with the semantic backend (0 → DefaultLimit).
func normalizeSearchLimit(limit int) (int, error) {
	if limit < 0 {
		return 0, fmt.Errorf("pgvector search: limit must not be negative")
	}
	if limit == 0 {
		limit = appsearch.DefaultLimit
	}
	if limit > appsearch.MaxLimit {
		limit = appsearch.MaxLimit
	}
	return limit, nil
}

// ── absorbed from media_local_search.go ──

// LocalMediaSearchRequest is the canonical input for the PostgreSQL lexical
// (non-vector) media search: the local/hash/keyword path that previously read
// SQLite media_assets. All filters are optional; Text is matched against the
// name, search_text and search_terms columns.
type LocalMediaSearchRequest struct {
	Text string
	// AllTerms is the multi-keyword form: every term must match, which is the
	// exact AND semantics of the retired SQLite `clip_search_terms` inverted
	// index lookup (HAVING COUNT(DISTINCT term) = N). It is the PostgreSQL
	// replacement for that index: the canonical term corpus now lives on the
	// media_assets.search_terms column, so no secondary term table is needed.
	// A term only needs to appear (substring) in name, search_text or
	// search_terms; Text and AllTerms compose (both must hold).
	AllTerms  []string
	Source    string // empty or "all" means every source
	Category  string
	MediaType string
	// AssetKind / SemanticRole are the canonical TAXONOMY equality filters
	// (media_assets.asset_kind / semantic_role). They are distinct from
	// Source, which is physical PROVENANCE: a stock clip acquired from
	// YouTube is source="youtube" with asset_kind="stock_video" /
	// semantic_role="stock". Empty means "no constraint".
	AssetKind    string
	SemanticRole string
	// Language is the BCP-47 equality filter on media_assets.language
	// (migration 099). Empty means "no constraint"; the column has existed
	// since 099 but the local path did not read it until
	// TICKET-MEDIA-ASSETS-LANGUAGE-COLUMN. It is NOT a fallback to
	// original_language: an empty language row is simply not a match.
	Language            string
	Limit               int
	ExcludeUnclassified bool
	// SourceID is an exact identity filter (catalog id, Drive file id, or
	// provider video id). A free-text query cannot answer "this exact clip".
	SourceID string
	// FolderID is the catalog folder identity (Drive folder id) a caller wants
	// to enumerate. FolderRecursive also includes every descendant folder.
	// The tree is encoded as clip_folders.folder_path, so the recursive scope
	// is a path-prefix match on the root folder's recorded path (ticket 10).
	FolderID        string
	FolderRecursive bool
	// DurationMSMax is an inclusive upper bound on duration_ms.
	DurationMSMax int
	// ExcludeIDs are assets already served on earlier cursor pages; they are
	// excluded in SQL before LIMIT so pagination continues past MaxLimit.
	ExcludeIDs []string
}

// appendMediaFolderScope compiles the folder predicate shared by the lexical
// and vector search paths. prefix is "a." inside the ANN/Hybrid queries and ""
// in the single-table lexical query.
//
// The recursive form is deliberately a subquery rather than `WITH RECURSIVE`:
// clip_folders has no parent column (migration 007), so the hierarchy only
// exists as folder_path prefixes written by the ingest. Resolving the root's
// path once and matching descendants by prefix is the recursive closure of
// that encoding; the depth a LIKE can walk is bounded by the stored path, so
// there is no unbounded fan-out. Exact folder_id is always included because a
// root folder's own clips may predate (or have lost) their folder_path.
func appendMediaFolderScope(where string, args []any, folderID string, recursive bool, prefix string) (string, []any) {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" {
		return where, args
	}
	args = append(args, folderID)
	idx := len(args)
	if !recursive {
		return fmt.Sprintf("%s\n\t\t  AND %sfolder_id = $%d", where, prefix, idx), args
	}
	predicate := fmt.Sprintf(`%s
		  AND (%[1]sfolder_id = $%[2]d
		       OR %[1]sfolder_id IN (
		           WITH RECURSIVE folder_tree(folder_id) AS (
		               SELECT $%[2]d::text
		               UNION
		               SELECT e.folder_id FROM media_folder_edges e
		               JOIN folder_tree t ON e.parent_id = t.folder_id
		               WHERE e.trashed = FALSE
		                 AND e.folder_id <> t.folder_id
		                 AND e.folder_id <> e.parent_id
		           )
		           SELECT folder_id FROM folder_tree
		       )
		       OR (%[1]sfolder_path <> '' AND %[1]sfolder_path IN (
		      SELECT f.folder_path FROM clip_folders f
		      WHERE f.folder_path <> '' AND (
		        f.folder_path = (SELECT r.folder_path FROM clip_folders r WHERE r.folder_id = $%[2]d AND r.folder_path <> '' LIMIT 1)
		        OR f.folder_path LIKE (SELECT r.folder_path || '/%%' FROM clip_folders r WHERE r.folder_id = $%[2]d AND r.folder_path <> '' LIMIT 1)
		      )
		  )))`, prefix, idx)
	return where + predicate, args
}

// SearchLocal performs a bounded lexical search over the PostgreSQL media
// SSOT. It is the single non-vector media search surface; callers must not
// re-introduce a SQLite media mirror.
func (s *MediaSearcher) SearchLocal(ctx context.Context, req LocalMediaSearchRequest) ([]MediaAssetRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("postgres media: local search not wired")
	}
	query, args := buildLocalMediaSearchQuery(req)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres media: local search: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanMediaAssetRows(rows)
}

// buildLocalMediaSearchQuery compiles the single lexical-search WHERE clause.
// It is a pure function so the language predicate is testable without a
// PostgreSQL server, and so the ?-free positional contract stays in one place.
func buildLocalMediaSearchQuery(req LocalMediaSearchRequest) (string, []any) {
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	text := strings.TrimSpace(req.Text)
	pattern := "%" + strings.ToLower(text) + "%"
	source := strings.TrimSpace(req.Source)
	if source == "all" {
		source = ""
	}

	query := `
		SELECT ` + mediaAssetReadColumns + `
		FROM media_assets
		WHERE ($1 = '' OR LOWER(name) LIKE $2 OR LOWER(search_text) LIKE $2 OR LOWER(search_terms) LIKE $2)
		  AND ($3 = '' OR source = $3)
		  AND ($4 = '' OR category = $4)
		  AND ($5 = '' OR media_type = $5)
		  AND ($6 = '' OR asset_kind = $6)
		  AND ($7 = '' OR semantic_role = $7)
		  AND ($8 = '' OR language = $8)
		  AND ($9 = '' OR id = $9 OR source_video_id = $9 OR drive_file_id = $9)
		  AND ($10 = 0 OR duration_ms <= $10)`
	args := []any{text, pattern, source, strings.TrimSpace(req.Category), strings.TrimSpace(req.MediaType),
		strings.TrimSpace(req.AssetKind), strings.TrimSpace(req.SemanticRole), strings.TrimSpace(req.Language),
		strings.TrimSpace(req.SourceID), req.DurationMSMax}
	// One AND clause per term: the caller asked for every keyword to match.
	for _, term := range req.AllTerms {
		trimmed := strings.ToLower(strings.TrimSpace(term))
		if trimmed == "" {
			continue
		}
		args = append(args, "%"+trimmed+"%")
		index := len(args)
		query += fmt.Sprintf("\n\t\t  AND (LOWER(name) LIKE $%d OR LOWER(search_text) LIKE $%d OR LOWER(search_terms) LIKE $%d)", index, index, index)
	}
	if req.ExcludeUnclassified {
		query += " AND asset_kind <> ''"
	}
	if len(req.ExcludeIDs) > 0 {
		args = append(args, req.ExcludeIDs)
		query += fmt.Sprintf("\n\t\t  AND NOT (id = ANY($%d::text[]))", len(args))
	}
	lifecycleClause, lifecycleArgs := lifecycleStatePlaceholders(len(args) + 1)
	query += "\n\t\t  AND lifecycle_state IN (" + lifecycleClause + ")"
	args = append(args, lifecycleArgs...)
	// Folder scope last so every placeholder above keeps its position; the
	// LIMIT placeholder is computed after it.
	query, args = appendMediaFolderScope(query, args, req.FolderID, req.FolderRecursive, "")
	query += `
		ORDER BY ` + TimestampExpr("updated_at") + ` DESC, id ASC
		LIMIT $` + strconv.Itoa(len(args)+1)
	args = append(args, limit)
	return query, args
}

// FindAllByHash returns every asset matching the supplied fingerprint (raw hex
// or `sha256:`-prefixed). This is the PostgreSQL counterpart of the retired
// SQLite hash search.
func (s *MediaSearcher) FindAllByHash(ctx context.Context, hash string, limit int) ([]MediaAssetRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("postgres media: local search not wired")
	}
	candidates := mediaHashCandidates(hash)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("postgres media: hash is required")
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+mediaAssetReadColumns+`
		FROM media_assets
		WHERE binary_sha256 = $1 OR content_sha256 = $1 OR content_sha256 = $1
		   OR binary_sha256 = $2 OR content_sha256 = $2 OR content_sha256 = $2
		ORDER BY `+TimestampExpr("updated_at")+` DESC, id ASC
		LIMIT $3
	`, candidates[0], candidates[len(candidates)-1], limit)
	if err != nil {
		return nil, fmt.Errorf("postgres media: find all by hash: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanMediaAssetRows(rows)
}

func scanMediaAssetRows(rows *sql.Rows) ([]MediaAssetRecord, error) {
	out := make([]MediaAssetRecord, 0, 16)
	for rows.Next() {
		rec, err := scanMediaAssetRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres media: scan media row: %w", err)
		}
		out = append(out, *rec)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("postgres media: iterate media rows: %w", err)
	}
	return out, nil
}

// ── absorbed from media_drive_location_size.go ──

// ErrDriveLocationIdentityMismatch reports that the location row belongs to
// an asset whose recorded content address is not the one the caller is
// certifying. The location size must not be reused in that case: combining a
// new SHA with an old size is exactly the identity conflict that failed jobs
// at 70% (ticket asset-semantic-hardening/03).
var ErrDriveLocationIdentityMismatch = errors.New("postgres media: drive location belongs to a different content identity")

// DriveLocationSize returns the byte size this registry already recorded for a
// Drive location. Ingest writes it to asset_locations.file_size_bytes from the
// VerifiedArtifact it uploaded, so a handoff can use that fact instead of
// asking the provider for metadata the commit already knew.
//
// The lookup is scoped to the canonical asset id AND, when expectedSHA256 is
// provided, to the content address that asset currently records. The schema has
// no revision column on asset_locations, so the SHA is the strongest proof
// available that the size describes the same bytes; a mismatch is a typed
// error, never a silent fallback to a location from another revision.
//
// A missing row or an unmeasured legacy row returns (0, nil): "unknown" stays
// representable, and the caller decides whether the provider fallback is
// justified.
func (s *MediaSearcher) DriveLocationSize(ctx context.Context, assetID, fileID, expectedSHA256 string) (int64, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("postgres media: media read repository not wired")
	}
	id := strings.TrimSpace(fileID)
	asset := strings.TrimSpace(assetID)
	if id == "" || asset == "" {
		return 0, nil
	}
	var size int64
	var binarySHA, contentSHA string
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(l.file_size_bytes, 0),
		       COALESCE(a.binary_sha256, ''),
		       COALESCE(a.content_sha256, '')
		FROM asset_locations l
		JOIN media_assets a ON a.id = l.asset_id
		WHERE l.asset_id = $1
		  AND l.location_kind = 'drive'
		  AND (l.external_id = $2 OR l.uri = 'drive://' || $2)
		ORDER BY l.updated_at DESC, l.is_primary DESC
		LIMIT 1`, asset, id).Scan(&size, &binarySHA, &contentSHA)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("postgres media: drive location size %q: %w", id, err)
	}
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if expected != "" && !driveLocationIdentitiesMatch(binarySHA, contentSHA, expected) {
		recorded := strings.ToLower(strings.TrimSpace(binarySHA))
		if recorded == "" {
			recorded = strings.ToLower(strings.TrimSpace(contentSHA))
		}
		return 0, fmt.Errorf("%w: asset %s records %q, caller expected %q", ErrDriveLocationIdentityMismatch, asset, recorded, expected)
	}
	return size, nil
}

// driveLocationIdentitiesMatch is the schema-honest identity proof: the
// asset_locations table has no content address or revision column, so the
// joined media_assets row's SHA is the strongest available evidence that the
// location size belongs to the bytes being certified. An asset with neither
// hash recorded cannot prove the match and is refused when a SHA is expected.
func driveLocationIdentitiesMatch(recordedBinary, recordedContent, expected string) bool {
	expected = strings.ToLower(strings.TrimSpace(expected))
	if expected == "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(recordedBinary), expected) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(recordedContent), expected)
}
