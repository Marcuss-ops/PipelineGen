package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

)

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
		ORDER BY updated_at_ts DESC, id ASC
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
		ORDER BY updated_at_ts DESC, id ASC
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
		ORDER BY l.updated_at_ts DESC, l.is_primary DESC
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
