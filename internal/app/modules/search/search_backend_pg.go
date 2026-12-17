// Package search — search_backend_pg.go is the PostgreSQL replacement for the
// legacy SQLite localSearchBackend (search_backend_local.go). MEDIA-SSOT P1-6:
// local/hash/keyword media search MUST read the same PostgreSQL media_assets
// SSOT as semantic search, never a SQLite mirror. The legacy backend stays
// registered only when the media plane is intentionally disabled.
package search

import (
	"context"
	"fmt"
	"math"
	"strings"

	search "github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/search"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"go.uber.org/zap"
)

// PostgresLocalSearchPort is the canonical PostgreSQL lexical/hash media read
// surface. *pgmedia.MediaSearcher (the single media read authority)
// implements it.
type PostgresLocalSearchPort interface {
	SearchLocal(ctx context.Context, req pgmedia.LocalMediaSearchRequest) ([]pgmedia.MediaAssetRecord, error)
	FindAllByHash(ctx context.Context, hash string, limit int) ([]pgmedia.MediaAssetRecord, error)
}

type pgLocalSearchBackend struct {
	store  PostgresLocalSearchPort
	scorer search.LocalScorer
	log    *zap.Logger
}

var _ search.SearchBackend = (*pgLocalSearchBackend)(nil)

func (b *pgLocalSearchBackend) Name() string { return "local" }

func (b *pgLocalSearchBackend) Capabilities() []search.Capability {
	return []search.Capability{
		search.CapVideo,
		search.CapImage,
		search.CapAudio,
		search.CapMusic,
	}
}

// Universe reports SearchCatalog: the backend reads the canonical catalog (no
// live provider call).
func (b *pgLocalSearchBackend) Universe() search.SearchUniverse {
	return search.SearchCatalog
}

func (b *pgLocalSearchBackend) Search(ctx context.Context, q search.Query) ([]search.Candidate, error) {
	if q.Hash != "" {
		return b.searchByHash(ctx, q)
	}
	return b.searchByText(ctx, q)
}

func (b *pgLocalSearchBackend) searchByHash(ctx context.Context, q search.Query) ([]search.Candidate, error) {
	hits, err := b.store.FindAllByHash(ctx, q.Hash, q.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]search.Candidate, 0, len(hits))
	for i := range hits {
		rec := &hits[i]
		candidate := mediaCandidate(rec, 1.0)
		candidate.Hash = q.Hash
		out = append(out, candidate)
	}
	return out, nil
}

func (b *pgLocalSearchBackend) searchByText(ctx context.Context, q search.Query) ([]search.Candidate, error) {
	if b.scorer == nil {
		return nil, fmt.Errorf("postgres local search: Rust local scorer is not configured")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = search.DefaultLimit
	}
	if limit > search.MaxLimit {
		limit = search.MaxLimit
	}
	// Assembly facts live in metadata_json, so the exact readiness predicate
	// is applied after hydration. Over-fetch a bounded window instead of
	// returning fewer rows than the caller asked for.
	storeLimit := limit
	if q.Filters.AssemblyReady != nil {
		storeLimit = limit * 4
		if storeLimit > search.MaxLimit {
			storeLimit = search.MaxLimit
		}
	}
	mediaType := ""
	if ids := mediaTypesSingleFromString(q.Filters.MediaType); len(ids) > 0 {
		mediaType = string(ids[0])
	}
	var excludeIDs []string
	if q.Cursor != "" {
		decoded, cerr := search.DecodeCursor(q.Cursor)
		if cerr != nil {
			return nil, cerr
		}
		excludeIDs, cerr = search.CursorAssetIDs(decoded)
		if cerr != nil {
			return nil, cerr
		}
	}
	// Assembly facts live in metadata_json and are filtered after hydration.
	// When a readiness filter is active, scan forward (excluding every row we
	// have already examined, including rows rejected by the filter) until the
	// page is full or the catalog is exhausted. A single capped fetch stops
	// early whenever the top-N window is crowded with non-matching rows.
	seen := make(map[string]struct{}, len(excludeIDs))
	scannedIDs := make([]string, 0, len(excludeIDs))
	for _, id := range excludeIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		scannedIDs = append(scannedIDs, id)
	}
	out := make([]search.Candidate, 0, limit)
	for {
		hits, err := b.store.SearchLocal(ctx, pgmedia.LocalMediaSearchRequest{
			Text:     q.Text,
			Source:   sourceOrAll(q.Filters.Source),
			Category: strings.TrimSpace(q.Filters.Category),
			// Taxonomy filters, compiled into the SQL predicate so the catalog
			// leg narrows in-database. Source alone cannot express "stock clips":
			// a YouTube-acquired stock clip is source="youtube" with
			// asset_kind="stock_video".
			AssetKind:    strings.TrimSpace(q.Filters.AssetKind),
			SemanticRole: strings.TrimSpace(q.Filters.SemanticRole),
			// Language is compiled into the SQL predicate: the local backend
			// must enforce the filter it advertises, not just forward it.
			Language:            strings.TrimSpace(q.Filters.Language),
			MediaType:           mediaType,
			SourceID:            strings.TrimSpace(q.Filters.SourceID),
			FolderID:            strings.TrimSpace(q.Filters.FolderID),
			FolderRecursive:     q.Filters.FolderRecursive,
			DurationMSMax:       q.Filters.DurationMsMax,
			Limit:               storeLimit,
			ExcludeIDs:          scannedIDs,
			ExcludeUnclassified: true,
		})
		if err != nil {
			return nil, err
		}
		if len(hits) == 0 {
			break
		}
		scoreCandidates := make([]search.LocalScoreCandidate, 0, len(hits))
		for i := range hits {
			rec := &hits[i]
			scoreCandidates = append(scoreCandidates, search.LocalScoreCandidate{
				ID: rec.ID, Title: rec.Name, Tags: rec.Tags, Source: rec.Source, DurationMS: rec.DurationMS,
				Language: rec.Language,
			})
		}
		scores, err := b.scorer.ScoreLocal(ctx, search.LocalScoreQuery{
			Text: q.Text, Tags: q.Filters.Tags, Source: q.Filters.Source, MinDurationMS: q.Filters.DurationMsMin,
			Language: strings.TrimSpace(q.Filters.Language),
		}, scoreCandidates)
		if err != nil {
			return nil, fmt.Errorf("postgres local search: Rust score batch: %w", err)
		}
		if len(scores) != len(hits) {
			return nil, fmt.Errorf("postgres local search: Rust scorer returned %d scores for %d rows", len(scores), len(hits))
		}
		scoreByID := make(map[string]float64, len(scores))
		for _, result := range scores {
			if _, exists := scoreByID[result.ID]; exists {
				return nil, fmt.Errorf("postgres local search: Rust scorer returned duplicate id %q", result.ID)
			}
			if math.IsNaN(result.Score) || math.IsInf(result.Score, 0) || result.Score < 0 || result.Score > 1 {
				return nil, fmt.Errorf("postgres local search: Rust scorer returned invalid score %v for %q", result.Score, result.ID)
			}
			scoreByID[result.ID] = result.Score
		}
		for i := range hits {
			rec := &hits[i]
			if _, ok := seen[rec.ID]; ok {
				continue
			}
			seen[rec.ID] = struct{}{}
			scannedIDs = append(scannedIDs, rec.ID)
			score, ok := scoreByID[rec.ID]
			if !ok {
				return nil, fmt.Errorf("postgres local search: Rust scorer omitted id %q", rec.ID)
			}
			candidate := mediaCandidate(rec, score)
			if q.Filters.AssemblyReady != nil {
				if candidate.AssemblyReady == nil || *candidate.AssemblyReady != *q.Filters.AssemblyReady {
					continue
				}
			}
			out = append(out, candidate)
			if len(out) >= limit {
				return out, nil
			}
		}
		if len(hits) < storeLimit {
			break
		}
	}
	return out, nil
}

// mediaCandidate projects one catalog row into the public search hit and
// rebuilds the measured assembly facts the ingest wrote. A row that predates
// the bitstream audit stays AssemblyReady=nil (unknown), never false or true.
func mediaCandidate(rec *pgmedia.MediaAssetRecord, score float64) search.Candidate {
	candidate := search.Candidate{
		AssetID:      rec.ID,
		Source:       rec.Source,
		AssetKind:    rec.AssetKind,
		SemanticRole: rec.SemanticRole,
		SourceRef:    rec.ID,
		Title:        rec.TitleOrName(),
		Name:         rec.Name,
		MediaType:    rec.MediaType,
		ThumbnailURL: rec.ThumbnailURL,
		DriveLink:    rec.DriveLink,
		FolderID:     rec.FolderID,
		FolderPath:   rec.FolderPath,
		DurationMs:   rec.DurationMS,
		Score:        score,
	}
	facts, measured := assemblyready.FromMetadata(rec.MetadataString)
	if !measured {
		return candidate
	}
	ready := facts.AssemblyReady()
	candidate.AssemblyReady = &ready
	candidate.ExtradataSHA256 = facts.ExtradataSHA256
	candidate.HasBFrames = facts.HasBFrames
	candidate.Width = facts.Width
	candidate.Height = facts.Height
	candidate.FPS = facts.FPSLabel()
	if !ready {
		candidate.AssemblyReadyReason = strings.Join(facts.Deficiencies(), ", ")
	}
	return candidate
}
