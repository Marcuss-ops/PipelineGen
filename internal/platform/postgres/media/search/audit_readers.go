// Package media — audit_readers.go: the media reads the operator audit
// commands depend on (clip-drive divergence, broken references, structured
// asset identity).
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20): these readers replace the
// media_assets scans cmd/admin used to run on the operational SQLite handle.
// media_assets is PostgreSQL-owned and that mirror holds no committed media
// rows, so every one of those audits was grading an empty table. Each reader
// exposes ONLY the media-owned columns its command needs, so the audit cannot
// quietly re-acquire a second media engine; none of them write.
//
// The three readers share a file because they are one concern (read the media
// SSOT for an operator audit) and the package sits at its file-count budget.
package search

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/operator"
	"go.uber.org/zap"
)

// ClipAuditRow is the projection of a canonical YouTube clip row that the
// clip-drive audit compares against the live Drive tree.
type ClipAuditRow struct {
	ID           string
	DriveFileID  string
	DriveLink    string
	DownloadLink string
	FolderID     string
	FolderPath   string
}

// ClipDriveAuditReader answers the clip-drive audit's media reads from the
// PostgreSQL media SSOT.
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20): this replaces the retired
// SQLite reads in `cmd/admin/internal/audit/clip_drive_audit.go`. The audit
// compares committed media_assets rows against the live Google Drive tree, and
// media_assets is PostgreSQL-owned — reading it from the operational SQLite
// store could only ever report every Drive clip as missing. The audit is
// read-only (no --apply), so no write surface moves here.
//
// One query serves all three former reads (per-clip rows, the drive_file_id
// set, and the drive_link/download_link set): they share the same row scope
// (source='youtube' AND id LIKE 'yt_%') and only differ in which columns the
// caller consumes and whether a LIMIT applies. Collapsing them removes the
// possibility of the three scopes drifting apart.
type ClipDriveAuditReader struct {
	db *sql.DB
}

// NewClipDriveAuditReader binds the reader to the media SSOT handle. A nil
// handle returns nil so composition fails closed rather than silently reading
// a second engine (godlike/07 no-fake-availability).
func NewClipDriveAuditReader(db *sql.DB) *ClipDriveAuditReader {
	if db == nil {
		return nil
	}
	return &ClipDriveAuditReader{db: db}
}

const clipAuditSelectColumns = `
	SELECT id,
	       COALESCE(drive_file_id, ''),
	       COALESCE(drive_link, ''),
	       COALESCE(download_link, ''),
	       COALESCE(folder_id, ''),
	       COALESCE(folder_path, '')
	FROM media_assets
	WHERE source = 'youtube'
	  AND id LIKE 'yt_%'
	  AND COALESCE(lifecycle_state, '') <> 'DELETED'
	ORDER BY id
`

// ListYouTubeClipRows returns the canonical YouTube clip rows, bounded by
// limit when limit > 0. A non-positive limit means "no bound" — the audit's
// orphan/untracked comparison must see the full row set or a bounded run would
// mislabel reachable Drive files as orphans.
func (r *ClipDriveAuditReader) ListYouTubeClipRows(ctx context.Context, limit int) ([]ClipAuditRow, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("postgres clip-drive audit: media reader unavailable")
	}
	query := clipAuditSelectColumns
	var args []any
	if limit > 0 {
		query += "\tLIMIT $1\n"
		args = append(args, limit)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres clip-drive audit: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ClipAuditRow
	for rows.Next() {
		var rec ClipAuditRow
		if err := rows.Scan(&rec.ID, &rec.DriveFileID, &rec.DriveLink, &rec.DownloadLink, &rec.FolderID, &rec.FolderPath); err != nil {
			return nil, fmt.Errorf("postgres clip-drive audit: scan: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres clip-drive audit: iterate: %w", err)
	}
	return out, nil
}

// MediaDriveRef is one media asset that carries a Drive identity pointer.
//
// The location field is typed `json:"-"` on purpose: it is a RUNTIME value
// copied out of the SSOT for one in-process comparison and never crosses a
// serialization boundary. The audit's report DTOs are separate types, so no
// consumer can read the location as data. That is the shape the media-identity
// invariant asks for (one owner per fact): the durable location lives in
// asset_locations, not in this row.
type MediaDriveRef struct {
	AssetID     string
	DriveFileID string `json:"-"`
}

// MediaLocalPathRef is one media asset that carries a local file path. See
// MediaDriveRef for why the path is confined to the process by its tag.
type MediaLocalPathRef struct {
	AssetID   string
	LocalPath string `json:"-"`
}

// MediaReferenceAuditReader answers the broken-reference audit's media reads
// from the PostgreSQL media SSOT.
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20): this replaces the
// media_assets rows that cmd/admin's broken-references audit used to sweep out
// of the operational SQLite handle (its `tablesWithColumn("drive_file_id")` and
// `tablesWithColumn("local_path")` loops, plus its pgvector eligibility scan).
// media_assets is PostgreSQL-owned; the operational mirror holds no committed
// media rows, so every media reference looked "resolvable" simply because there
// were no rows to check.
//
// The non-media tables those loops sweep stay on the operational handle — this
// reader deliberately exposes ONLY the media-owned columns, so the audit cannot
// quietly re-acquire a second media engine.
type MediaReferenceAuditReader struct {
	db *sql.DB
}

// NewMediaReferenceAuditReader binds the reader to the media SSOT handle. A nil
// handle returns nil so callers fail closed rather than degrading onto the
// operational store (godlike/07 no-fake-availability).
func NewMediaReferenceAuditReader(db *sql.DB) *MediaReferenceAuditReader {
	if db == nil {
		return nil
	}
	return &MediaReferenceAuditReader{db: db}
}

// ListDriveFileRefs returns every non-deleted asset with a non-empty
// drive_file_id, ordered by id, so the audit can cross-check the reference
// against the live Drive listing without a second lookup.
func (r *MediaReferenceAuditReader) ListDriveFileRefs(ctx context.Context) ([]MediaDriveRef, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("postgres media reference audit: media reader unavailable")
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, drive_file_id
		FROM media_assets
		WHERE COALESCE(drive_file_id, '') <> ''
		  AND COALESCE(lifecycle_state, '') <> 'DELETED'
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("postgres media reference audit: query drive refs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []MediaDriveRef
	for rows.Next() {
		var rec MediaDriveRef
		if err := rows.Scan(&rec.AssetID, &rec.DriveFileID); err != nil {
			return nil, fmt.Errorf("postgres media reference audit: scan drive ref: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres media reference audit: iterate drive refs: %w", err)
	}
	return out, nil
}

// ListLocalPaths returns every non-deleted asset with a non-empty local_path,
// ordered by id.
func (r *MediaReferenceAuditReader) ListLocalPaths(ctx context.Context) ([]MediaLocalPathRef, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("postgres media reference audit: media reader unavailable")
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, local_path
		FROM media_assets
		WHERE COALESCE(local_path, '') <> ''
		  AND COALESCE(lifecycle_state, '') <> 'DELETED'
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("postgres media reference audit: query local paths: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []MediaLocalPathRef
	for rows.Next() {
		var rec MediaLocalPathRef
		if err := rows.Scan(&rec.AssetID, &rec.LocalPath); err != nil {
			return nil, fmt.Errorf("postgres media reference audit: scan local path: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres media reference audit: iterate local paths: %w", err)
	}
	return out, nil
}

// StructuredAssetIdentityRow is the media_assets projection a structured
// identity audit needs to decide membership from canonical facts (structured
// metadata, IDs, content hashes) rather than from filenames or display names.
// The Drive pointer is tagged `json:"-"`: it is a runtime value read for one
// in-process identity decision and never crosses a serialization boundary. The
// audit's report DTOs are separate types, so the durable location stays owned by
// asset_locations rather than by this projection.
type StructuredAssetIdentityRow struct {
	ID             string
	MediaType      string
	DriveFileID    string `json:"-"`
	YouTubeVideoID string
	StartMS        int64
	EndMS          int64
	ContentSHA256  string
	BinarySHA256   string
	MetadataJSON   string
}

// StructuredAssetIdentityReader answers structured-identity audits from the
// PostgreSQL media SSOT.
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-20): this replaces the retired
// `SELECT ... FROM media_assets` taken from the operational SQLite handle by
// cmd/admin's asset audits. Those audits decide membership and duplicate groups
// from committed media rows, and media_assets is PostgreSQL-owned, so the
// SQLite read could only ever enumerate the mirror — which holds no committed
// media rows — and the audit reported "0 assets" while PostgreSQL held them.
//
// The projection is deliberately the FULL non-deleted row set: the audits
// filter in Go (metadata keys, catalog candidate links, hash grouping), so
// pushing a predicate down here would move the audit's identity rules into SQL
// and let the two definitions drift.
type StructuredAssetIdentityReader struct {
	db *sql.DB
}

// NewStructuredAssetIdentityReader binds the reader to the media SSOT handle. A
// nil handle returns nil so callers fail closed rather than reading a second
// engine (godlike/07 no-fake-availability).
func NewStructuredAssetIdentityReader(db *sql.DB) *StructuredAssetIdentityReader {
	if db == nil {
		return nil
	}
	return &StructuredAssetIdentityReader{db: db}
}

const structuredAssetIdentityQuery = `
	SELECT id,
	       COALESCE(media_type, ''),
	       COALESCE(drive_file_id, ''),
	       COALESCE(NULLIF(source_video_id, ''), COALESCE(youtube_video_id, '')),
	       COALESCE(start_ms, 0),
	       COALESCE(end_ms, 0),
	       COALESCE(content_sha256, ''),
	       COALESCE(binary_sha256, ''),
	       COALESCE(metadata_json, '{}')
	FROM media_assets
	WHERE COALESCE(lifecycle_state, '') <> 'DELETED'
	ORDER BY id
`

// ListStructuredAssetIdentities returns every non-deleted media asset's
// identity facts, ordered by id.
func (r *StructuredAssetIdentityReader) ListStructuredAssetIdentities(ctx context.Context) ([]StructuredAssetIdentityRow, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("postgres structured asset identity: media reader unavailable")
	}
	rows, err := r.db.QueryContext(ctx, structuredAssetIdentityQuery)
	if err != nil {
		return nil, fmt.Errorf("postgres structured asset identity: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []StructuredAssetIdentityRow
	for rows.Next() {
		var rec StructuredAssetIdentityRow
		if err := rows.Scan(&rec.ID, &rec.MediaType, &rec.DriveFileID, &rec.YouTubeVideoID,
			&rec.StartMS, &rec.EndMS, &rec.ContentSHA256, &rec.BinarySHA256, &rec.MetadataJSON); err != nil {
			return nil, fmt.Errorf("postgres structured asset identity: scan: %w", err)
		}
		if rec.MetadataJSON == "" {
			rec.MetadataJSON = "{}"
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres structured asset identity: iterate: %w", err)
	}
	return out, nil
}

// ── absorbed from operator_inventory_reader.go ──

// OperatorInventoryReader is the PostgreSQL implementation of the operator
// read model. It is intentionally read-only and projects rows for the UI.
type OperatorInventoryReader struct {
	db  *sql.DB
	log *zap.Logger
}

// Compile-time assertion: the reader satisfies the canonical capability port.
// Drift on the interface is a build failure, not a runtime gap.
var _ operator.AssetInventoryReader = (*OperatorInventoryReader)(nil)

// NewOperatorInventoryReader constructs the read-only inventory reader on the
// PostgreSQL media database. db is required: a nil handle is a programming
// error, not a degrade path (wiring resolves it from the canonical media
// handle and leaves the port unwired when the media plane is closed).
func NewOperatorInventoryReader(db *sql.DB, log *zap.Logger) *OperatorInventoryReader {
	if db == nil {
		panic("media.NewOperatorInventoryReader: db is required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &OperatorInventoryReader{db: db, log: log}
}

// DB exposes the underlying handle so callers can assert the reader lives on
// the media SSOT.
func (r *OperatorInventoryReader) DB() *sql.DB {
	if r == nil {
		return nil
	}
	return r.db
}

// List implements operator.AssetInventoryReader.
func (r *OperatorInventoryReader) List(ctx context.Context, query operator.AssetInventoryQuery) (operator.AssetInventoryPage, error) {
	return r.list(ctx, query)
}

// Get implements operator.AssetInventoryReader.
func (r *OperatorInventoryReader) Get(ctx context.Context, assetID string) (*operator.AssetInspection, error) {
	return r.get(ctx, assetID)
}

// Facets implements operator.AssetInventoryReader.
func (r *OperatorInventoryReader) Facets(ctx context.Context) (*operator.AssetInventoryFacets, error) {
	return r.facets(ctx)
}

// facets counts every filter dimension over the non-deleted catalog and merges
// the canonical enum members in, so a value with no rows still renders as a
// zero-count option. The retired SQLite reader's facet set is reproduced
// exactly: five raw value distributions plus the derived asset_state
// projection.
func (r *OperatorInventoryReader) facets(ctx context.Context) (*operator.AssetInventoryFacets, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("postgres media: operator inventory reader is not wired")
	}
	mediaTypes := map[string]int64{}
	lifecycleStates := map[string]int64{}
	assetStates := map[string]int64{}
	indexStates := map[string]int64{}
	sources := map[string]int64{}
	providers := map[string]int64{}

	queries := []struct {
		name      string
		keyColumn string
		out       map[string]int64
	}{
		{name: "media_type", keyColumn: "media_type", out: mediaTypes},
		{name: "lifecycle_state", keyColumn: "lifecycle_state", out: lifecycleStates},
		{name: "index_state", keyColumn: "index_state", out: indexStates},
		{name: "source", keyColumn: "source", out: sources},
		{name: "provider", keyColumn: "provider", out: providers},
	}

	for _, q := range queries {
		if err := r.runFacetQuery(ctx, q.name, q.keyColumn, q.out); err != nil {
			return nil, fmt.Errorf("operatorinventory.facets %s: %w", q.name, err)
		}
	}
	if err := r.runAssetStateFacetQuery(ctx, assetStates); err != nil {
		return nil, fmt.Errorf("operatorinventory.facets asset_state: %w", err)
	}

	return &operator.AssetInventoryFacets{
		MediaTypes:      mergeCanonicalFacet(mediaTypes, operator.MediaTypeLabels()),
		LifecycleStates: mergeCanonicalFacet(lifecycleStates, operator.LifecycleStateLabels()),
		AssetStates:     mergeCanonicalFacet(assetStates, operator.AssetStateLabels()),
		IndexStates:     mergeCanonicalFacet(indexStates, operator.IndexStateLabels()),
		Sources:         facetsFromMap(sources),
		Providers:       facetsFromMap(providers),
	}, nil
}

// runAssetStateFacetQuery counts the DERIVED asset_state projection, never the
// physical compatibility column: the facet sidebar must agree with the rows the
// Content Library renders.
func (r *OperatorInventoryReader) runAssetStateFacetQuery(ctx context.Context, out map[string]int64) error {
	q := `SELECT ` + operatorAssetStateProjectionSQL("m") + ` AS k, COUNT(*) AS c
	FROM media_assets m WHERE m.lifecycle_state <> 'DELETED' GROUP BY k`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		var count int64
		if err := rows.Scan(&key, &count); err != nil {
			return err
		}
		out[key] = count
	}
	return rows.Err()
}

func (r *OperatorInventoryReader) runFacetQuery(ctx context.Context, name, keyColumn string, out map[string]int64) error {
	// keyColumn comes from the closed set above, never from caller input, so
	// interpolating it cannot become an injection surface.
	q := `SELECT COALESCE(` + keyColumn + `, '') AS k, COUNT(*) AS c
	FROM media_assets WHERE lifecycle_state <> 'DELETED' GROUP BY k`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var key string
		var count int64
		if err := rows.Scan(&key, &count); err != nil {
			return err
		}
		// An empty source/provider is a real facet ("" = unset); an empty
		// canonical enum value is not a value at all.
		if key == "" && name != "source" && name != "provider" {
			continue
		}
		out[key] = count
	}
	return rows.Err()
}

// mergeCanonicalFacet ensures every canonical value appears in the facet
// group, even when the database count is zero. Labels are supplied by helpers
// in the domain package. The returned slice is sorted by code for stable
// output.
func mergeCanonicalFacet(counts map[string]int64, labels map[string]string) []operator.FacetGroup {
	out := make([]operator.FacetGroup, 0, len(labels))
	for code, label := range labels {
		out = append(out, operator.FacetGroup{
			Code:  code,
			Label: label,
			Count: counts[code],
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// facetsFromMap renders a raw value distribution (source / provider) where the
// value IS its own label.
func facetsFromMap(m map[string]int64) []operator.FacetGroup {
	out := make([]operator.FacetGroup, 0, len(m))
	for code, count := range m {
		out = append(out, operator.FacetGroup{Code: code, Label: code, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// parseOperatorTime parses the RFC3339 / naive-timestamp TEXT columns the
// media SSOT mirrors from SQLite. An unparseable or empty stamp yields the
// zero time, exactly as the retired SQLite read model did.
func parseOperatorTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t
	}
	return time.Time{}
}
