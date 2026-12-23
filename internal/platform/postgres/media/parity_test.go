// Package media — parity_test.go: behavioral parity between
// PostgresMediaCommitter and the SQLite canonical writer
// (internal/platform/sqlite/assets/imagesregistry).
//
// Each test mirrors the canonical SQLite test suite
// (media_committer_test.go) and asserts identical observable outcomes:
// same Created identity resolution, same taxonomy projection, same
// provenance/registry/text-track/outbox write counts, same rollback
// semantics, same provider-scoped idempotency keys, same terminal-status
// surfacing, same fail-closed mutations.
package media_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediacommit"
	capregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/embedding"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

func newPostgresCommitter(t *testing.T) (*pgmedia.PostgresMediaCommitter, *sql.DB) {
	t.Helper()
	db := newMediaTestDB(t)

	box := pgmedia.NewOutboxRepository(db)
	ledger, err := pgmedia.NewRegistry(db)
	if err != nil {
		t.Fatalf("new registry: %v", err)
	}
	return pgmedia.NewPostgresMediaCommitter(db, box, ledger, nil), db
}

// fullCommitRequest mirrors the canonical SQLite fixture (media_committer_test.go).
func fullCommitRequest() mediacommit.CommitMediaAssetRequest {
	return mediacommit.CommitMediaAssetRequest{
		Asset: mediacommit.AssetDraft{
			AssetID:        "yt_abc123_10_60_v1",
			Source:         "youtube",
			Name:           "Funny Moment",
			Filename:       "clip.mp4",
			MediaType:      "video",
			ContentHash:    "sha256:content",
			Description:    "A funny moment",
			SearchText:     "funny moment",
			LifecycleState: "ACTIVE",
			IndexState:     "DISCOVERED",
		},
		Source: mediacommit.AssetSourceDraft{
			SourceType:    "youtube",
			SourceURI:     "https://www.youtube.com/watch?v=abc123",
			SourceVersion: "sha256:content",
			IsPrimary:     true,
		},
		Taxonomy: capregistry.AssetTaxonomy{
			Namespace:  "stock",
			MediaType:  capregistry.MediaVideo,
			AssetKind:  capregistry.AssetClip,
			SourceType: "youtube",
		},
		Content: &mediacommit.ContentIdentity{ContentSHA256: "sha256:bytes"},
		TextTracks: []mediacommit.TextTrack{
			{LanguageCode: "en", TextKind: "transcript", TextContent: "hello world"},
		},
		IndexPolicy: mediacommit.IndexPolicy{Indexable: true},
		Actor:       "test",
	}
}

func countWhere(t *testing.T, db *sql.DB, table, col, val string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, table, col), val).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// countOutboxEvent counts outbox rows of one event_type for one aggregate. The
// committer also records an asset.certification.decision audit event, so the
// index-event assertions must filter by event type.
func countOutboxEvent(t *testing.T, db *sql.DB, aggregateID, eventType string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = $2`, aggregateID, eventType).Scan(&n); err != nil {
		t.Fatalf("count outbox %s: %v", eventType, err)
	}
	return n
}

// ── 8-step canonical commit ─────────────────────────────────────────────

func TestParity_CommitMediaAsset_HappyPath_AllEightSteps(t *testing.T) {
	c, db := newPostgresCommitter(t)

	res, err := c.CommitMediaAsset(context.Background(), fullCommitRequest())
	if err != nil {
		t.Fatalf("CommitMediaAsset: %v", err)
	}
	if !res.Created {
		t.Fatal("expected Created=true for first commit")
	}
	if res.SourceID == "" || res.AssetID != "yt_abc123_10_60_v1" {
		t.Fatalf("unexpected result identity: %+v", res)
	}
	if res.ContentSHA256 != "sha256:bytes" {
		t.Fatalf("ContentSHA256 = %q, want sha256:bytes", res.ContentSHA256)
	}
	if res.RegistrySeq <= 0 {
		t.Fatalf("RegistrySeq = %d, want > 0", res.RegistrySeq)
	}

	// Asset row + taxonomy dimensions + content link.
	var namespace, assetKind, sourceType, contentSHA string
	if err := db.QueryRow(`SELECT namespace, asset_kind, source_type, content_sha256 FROM media_assets WHERE id = $1`, res.AssetID).
		Scan(&namespace, &assetKind, &sourceType, &contentSHA); err != nil {
		t.Fatalf("scan media_assets: %v", err)
	}
	if namespace != "stock" || assetKind != "clip" || sourceType != "youtube" {
		t.Fatalf("taxonomy mismatch: ns=%q kind=%q source_type=%q", namespace, assetKind, sourceType)
	}
	if contentSHA != "sha256:bytes" {
		t.Fatalf("content_sha256 = %q, want sha256:bytes", contentSHA)
	}

	// Source row.
	if got := countWhere(t, db, "media_asset_sources", "asset_id", res.AssetID); got != 1 {
		t.Fatalf("source rows = %d, want 1", got)
	}
	// Registry event.
	if got := countWhere(t, db, "registry_events", "asset_id", res.AssetID); got != 1 {
		t.Fatalf("registry events = %d, want 1", got)
	}
	// Text track.
	if got := countWhere(t, db, "asset_text_tracks", "asset_id", res.AssetID); got != 1 {
		t.Fatalf("current text tracks = %d, want 1", got)
	}
	// Outbox index request.
	if got := countOutboxEvent(t, db, res.AssetID, "asset.index.requested"); got != 1 {
		t.Fatalf("asset.index.requested events = %d, want 1", got)
	}
}

func TestParity_CommitMediaAsset_SecondCommit_NotCreated_NoDuplicateSource(t *testing.T) {
	c, db := newPostgresCommitter(t)

	if _, err := c.CommitMediaAsset(context.Background(), fullCommitRequest()); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	res, err := c.CommitMediaAsset(context.Background(), fullCommitRequest())
	if err != nil {
		t.Fatalf("second commit: %v", err)
	}
	if res.Created {
		t.Fatal("expected Created=false for second commit")
	}
	if got := countWhere(t, db, "media_asset_sources", "asset_id", res.AssetID); got != 1 {
		t.Fatalf("source rows after re-commit = %d, want 1", got)
	}
	if got := countWhere(t, db, "registry_events", "asset_id", res.AssetID); got != 1 {
		t.Fatalf("registry events after replay = %d, want 1 (deterministic event id)", got)
	}
}

func TestParity_CommitMediaAsset_NotIndexable_SkipsOutbox(t *testing.T) {
	c, db := newPostgresCommitter(t)

	req := fullCommitRequest()
	req.IndexPolicy = mediacommit.IndexPolicy{Indexable: false}
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := countOutboxEvent(t, db, req.Asset.AssetID, "asset.index.requested"); got != 0 {
		t.Fatalf("asset.index.requested events = %d, want 0 for non-indexable asset", got)
	}
}

func TestParity_CommitMediaAsset_UnknownContentAllowedForNonIndexableAsset(t *testing.T) {
	c, db := newPostgresCommitter(t)
	req := fullCommitRequest()
	req.Asset.ContentHash = ""
	req.Content = nil
	req.IndexPolicy = mediacommit.IndexPolicy{Indexable: false}
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatalf("Drive-only commit with unknown content: %v", err)
	}
	var contentSHA string
	if err := db.QueryRow(`SELECT content_sha256 FROM media_assets WHERE id = $1`, req.Asset.AssetID).Scan(&contentSHA); err != nil {
		t.Fatalf("read content hash: %v", err)
	}
	if contentSHA != "" {
		t.Fatalf("content_sha256 = %q, want unknown empty value", contentSHA)
	}
}

func TestParity_CommitMediaAsset_RollsBackAllStepsOnLateFailure(t *testing.T) {
	c, db := newPostgresCommitter(t)
	req := fullCommitRequest()
	req.TextTracks = []mediacommit.TextTrack{{TextKind: "transcript"}}
	if _, err := c.CommitMediaAsset(context.Background(), req); err == nil {
		t.Fatal("expected invalid text track error")
	}
	for _, table := range []string{"media_assets", "media_asset_sources", "registry_events", "outbox_events"} {
		col := map[string]string{"media_assets": "id", "media_asset_sources": "asset_id", "registry_events": "asset_id", "outbox_events": "aggregate_id"}[table]
		if got := countWhere(t, db, table, col, req.Asset.AssetID); got != 0 {
			t.Fatalf("%s rows = %d after rollback, want 0", table, got)
		}
	}
}

func TestParity_CommitMediaAsset_Validation(t *testing.T) {
	c, _ := newPostgresCommitter(t)

	req := fullCommitRequest()
	req.Asset.AssetID = ""
	if _, err := c.CommitMediaAsset(context.Background(), req); err == nil {
		t.Fatal("expected validation error for empty asset id")
	}
}

func TestParity_CommitLegacy(t *testing.T) {
	c, db := newPostgresCommitter(t)

	res, err := c.CommitLegacy(context.Background(), persistence.CommitRequest{
		AssetID:        "legacy_asset_1",
		Source:         "youtube",
		Filename:       "legacy.mp4",
		MediaType:      "video",
		ContentHash:    "sha256:legacy",
		LifecycleState: "ACTIVE",
		EmitIndexEvent: true,
	})
	if err != nil {
		t.Fatalf("CommitLegacy: %v", err)
	}
	if res.AssetID != "legacy_asset_1" {
		t.Fatalf("asset id = %q", res.AssetID)
	}
	if got := countOutboxEvent(t, db, res.AssetID, "asset.index.requested"); got != 1 {
		t.Fatalf("asset.index.requested events = %d, want 1", got)
	}
}

// ── persistence.AssetCommitter port surface ─────────────────────────────

func TestParity_CompatibilityPortPreservesCallerTransaction(t *testing.T) {
	c, db := newPostgresCommitter(t)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	req := fullCommitRequest()
	commitResult, err := c.CommitTx(context.Background(), tx, persistence.CommitRequest{
		AssetID: req.Asset.AssetID, Source: req.Asset.Source, Filename: req.Asset.Filename,
		MediaType: req.Asset.MediaType, ContentHash: req.Asset.ContentHash,
		LifecycleState: req.Asset.LifecycleState, SearchText: req.Asset.SearchText,
		SourceVideoID: "abc123", SourceURL: req.Asset.SourceURL, EmitIndexEvent: true,
	})
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("CommitTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit caller tx: %v", err)
	}
	if commitResult.AssetRowsAffected != 1 || commitResult.OutboxEventKey == "" {
		t.Fatalf("unexpected compatibility result: %+v", commitResult)
	}
	if got := countWhere(t, db, "media_assets", "id", req.Asset.AssetID); got != 1 {
		t.Fatalf("committed asset rows = %d, want 1", got)
	}
}

func TestParity_CommitAndIndex_LocationsUpgradedAndIdempotent(t *testing.T) {
	c, db := newPostgresCommitter(t)

	locations := []persistence.LocationCommit{
		{Kind: "local", Provider: "local", URI: "/data/clips/a.mp4", MimeType: "video", ContentSHA256: "sha256:loc"},
		{Kind: "drive", Provider: "drive", ExternalID: "drive-123", URI: "drive://drive-123",
			WebViewLink: "https://drive.example/123", DownloadURL: "https://dl.example/123",
			MimeType: "video/mp4", FileSizeBytes: 11078716, ContentSHA256: "sha256:loc", IsPrimary: true},
	}
	req := persistence.CommitRequest{
		AssetID: "loc_asset_1", Source: "youtube", Name: "Located", Filename: "located.mp4",
		MediaType: "video", ContentHash: "sha256:loc", LifecycleState: "ACTIVE",
		SearchText: "located", Locations: locations, EmitIndexEvent: true,
	}
	res, err := c.CommitAndIndex(context.Background(), req)
	if err != nil {
		t.Fatalf("CommitAndIndex: %v", err)
	}
	if res.AssetRowsAffected != 1 || res.OutboxEventKey == "" {
		t.Fatalf("unexpected result: %+v", res)
	}

	// Both locations persisted; the drive projection columns on media_assets
	// mirror the primary location (same convention as SQLite).
	var driveCols int
	if err := db.QueryRow(`SELECT COUNT(*) FROM asset_locations WHERE asset_id = $1`, req.AssetID).Scan(&driveCols); err != nil {
		t.Fatal(err)
	}
	if driveCols != 2 {
		t.Fatalf("asset_locations rows = %d, want 2", driveCols)
	}
	var driveFileID, driveLink string
	if err := db.QueryRow(`SELECT drive_file_id, drive_link FROM media_assets WHERE id = $1`, req.AssetID).Scan(&driveFileID, &driveLink); err != nil {
		t.Fatal(err)
	}
	if driveFileID != "drive-123" || driveLink != "https://drive.example/123" {
		t.Fatalf("primary drive projection mismatch: %q / %q", driveFileID, driveLink)
	}

	// The Drive location must carry the artifact's REAL size and type.
	//
	// Observed live (2026-09-16) on yt_gT0amKtXWdU_0_10_v1: the Drive object
	// measured 11,078,716 bytes while asset_locations recorded
	// file_size_bytes=0 and mime_type='' — a row indistinguishable from one
	// whose Drive artifact was never measured. The YouTube clip writer now
	// threads the Step 5 stat through ClipAssetDrive, so this assertion is the
	// end-to-end proof that the fact reaches the table.
	var locationSize int64
	var locationMime string
	if err := db.QueryRow(`SELECT file_size_bytes, mime_type FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'`, req.AssetID).Scan(&locationSize, &locationMime); err != nil {
		t.Fatal(err)
	}
	if locationSize != 11078716 {
		t.Errorf("asset_locations.file_size_bytes = %d, want the real artifact size 11078716 (0 makes a known size look unmeasured)", locationSize)
	}
	if locationMime != "video/mp4" {
		t.Errorf("asset_locations.mime_type = %q, want \"video/mp4\"", locationMime)
	}

	// Re-commit with a moved drive file AND a new size: the upsert must refresh
	// the identity columns in place, not only uri/external_id.
	req.Locations[1].ExternalID = "drive-456"
	req.Locations[1].URI = "drive://drive-456"
	req.Locations[1].FileSizeBytes = 22222222
	if _, err := c.CommitAndIndex(context.Background(), req); err != nil {
		t.Fatalf("re-commit: %v", err)
	}
	var uri string
	if err := db.QueryRow(`SELECT uri, file_size_bytes FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'`, req.AssetID).Scan(&uri, &locationSize); err != nil {
		t.Fatal(err)
	}
	if uri != "drive://drive-456" {
		t.Fatalf("drive location not upgraded: %q", uri)
	}
	if locationSize != 22222222 {
		t.Errorf("file_size_bytes after re-commit = %d, want the refreshed 22222222 (the ON CONFLICT clause must carry the identity columns, not only uri)", locationSize)
	}
	if got := countWhere(t, db, "asset_locations", "asset_id", req.AssetID); got != 2 {
		t.Fatalf("asset_locations rows after re-commit = %d, want 2 (idempotent upsert)", got)
	}
}

func TestParity_CommitAndIndex_OutboxKeyProviderScopedAndIdempotent(t *testing.T) {
	c, db := newPostgresCommitter(t)

	req := fullCommitRequest()
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	var key1 string
	if err := db.QueryRow(`SELECT event_key FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'asset.index.requested'`, req.Asset.AssetID).Scan(&key1); err != nil {
		t.Fatal(err)
	}
	// Provider-scoped key: asset id + source version inside the youtube scope.
	if !strings.Contains(key1, "youtube") || !strings.Contains(key1, req.Asset.AssetID) {
		t.Fatalf("event key %q is not provider-scoped", key1)
	}
	// Same source_version replay does not duplicate the event.
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatalf("replay commit: %v", err)
	}
	if got := countOutboxEvent(t, db, req.Asset.AssetID, "asset.index.requested"); got != 1 {
		t.Fatalf("asset.index.requested events after replay = %d, want 1", got)
	}
}

// Replacing media bytes without changing the embedding document must advance
// the indexed-content proof in the same commit, without asking the outbox to
// produce the same vector again (ticket 2026-12-11-saucedat-stock/06).
func TestParity_CommitAndIndex_ByteChangeRealignsFreshnessWithoutReembedding(t *testing.T) {
	_, db := newPostgresCommitter(t)
	raw := pgmedia.NewPostgresAssetCommitter(db, pgmedia.NewOutboxRepository(db), nil)
	const assetID = "byte-realign-stock-clip"
	const hash1 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const hash2 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	semanticHash := pgmedia.ComputeSemanticDocumentHash("same searchable text", "same title", embedding.CanonicalText.ModelID, embedding.CanonicalText.ModelRevision)
	request := persistence.CommitRequest{
		AssetID: assetID, Source: "youtube", Name: "same title", Title: "same title",
		Filename: "clip.mp4", MediaType: "video", ContentHash: hash1,
		SearchText: "same searchable text", LifecycleState: "ACTIVE", IndexState: "INDEXED",
		EmitIndexEvent: true,
		Metadata: persistence.TypedMetadata{Extra: map[string]any{
			"semantic_document_hash": semanticHash,
			"indexed_content_hash":   hash1,
		}},
	}
	if _, err := raw.CommitAndIndex(context.Background(), request); err != nil {
		t.Fatalf("initial commit: %v", err)
	}
	request.ContentHash = hash2
	result, err := raw.CommitAndIndex(context.Background(), request)
	if err != nil {
		t.Fatalf("byte-only re-commit: %v", err)
	}
	if result.OutboxInserted {
		t.Fatal("byte-only change emitted an embedding event")
	}
	var indexedHash string
	if err := db.QueryRow(`SELECT metadata_json::jsonb->>'indexed_content_hash' FROM media_assets WHERE id = $1`, assetID).Scan(&indexedHash); err != nil {
		t.Fatal(err)
	}
	if indexedHash != hash2 {
		t.Fatalf("indexed_content_hash = %q, want %q", indexedHash, hash2)
	}
}

func TestParity_CommitAndIndex_TerminalOutboxConflictSurfaces(t *testing.T) {
	c, db := newPostgresCommitter(t)

	req := fullCommitRequest()
	if _, err := c.CommitMediaAsset(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	// Simulate the event having been dispatched and dead-lettered.
	if _, err := db.Exec(`UPDATE outbox_events SET status = 'dead_letter' WHERE aggregate_id = $1`, req.Asset.AssetID); err != nil {
		t.Fatal(err)
	}
	// Same source_version → same event key → arbiter hits the terminal row.
	// The terminal check lives on the RAW committer's standalone path
	// (PostgresAssetCommitter.CommitAndIndex), exactly as in SQLite:
	// SQLiteAssetCommitter.CommitAndIndex performs the post-commit terminal
	// check; the aggregate SQLiteMediaCommitter wraps the same raw path.
	raw := pgmedia.NewPostgresAssetCommitter(db, pgmedia.NewOutboxRepository(db), nil)
	rawReq := persistence.CommitRequest{
		AssetID: req.Asset.AssetID, Source: req.Asset.Source, Filename: req.Asset.Filename,
		MediaType: req.Asset.MediaType, ContentHash: req.Asset.ContentHash,
		LifecycleState: req.Asset.LifecycleState,
		Metadata:       persistence.TypedMetadata{SourceVersion: req.Source.SourceVersion},
		EmitIndexEvent: true,
	}
	_, err := raw.CommitAndIndex(context.Background(), rawReq)
	if err == nil {
		t.Fatal("expected terminal-outbox error to surface")
	}
	if !strings.Contains(err.Error(), "dead_letter") {
		t.Fatalf("error should reference the terminal status: %v", err)
	}
}

// ── Mutations ───────────────────────────────────────────────────────────

func TestParity_Mutations_FailClosedOnUnknownAsset(t *testing.T) {
	c, _ := newPostgresCommitter(t)
	ctx := context.Background()
	if err := c.PatchMetadataJSON(ctx, "missing", "{}", ""); err == nil {
		t.Fatal("metadata patch on missing asset must fail closed")
	}
	if err := c.SetIndexState(ctx, "missing", "INDEXING", ""); err == nil {
		t.Fatal("index state on missing asset must fail closed")
	}
	if err := c.ReplaceMetadataJSON(ctx, "missing", "{}", ""); err == nil {
		t.Fatal("metadata replace on missing asset must fail closed")
	}
	if err := c.LinkContent(ctx, "missing", "sha256:x"); err == nil {
		t.Fatal("content link on missing asset must fail closed")
	}
	// SetIndexed is a CAS: a missing asset is a zero-row miss, not an error
	// (SQLite parity: SetMediaAssetIndexed returns ok=false, err=nil).
	ok, err := c.SetIndexed(ctx, "missing", "sha256:x", "sha256:x", "m", "v", "h")
	if err != nil || ok {
		t.Fatalf("SetIndexed on missing asset must be a CAS miss (false, nil); got ok=%v err=%v", ok, err)
	}
}

func TestParity_MutationSurface_FullRoundTrip(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()

	res, err := c.CommitMediaAsset(ctx, fullCommitRequest())
	if err != nil {
		t.Fatal(err)
	}
	id := res.AssetID

	// Metadata patch merge (jsonb || merge).
	if err := c.PatchMetadataJSON(ctx, id, `{"enrich":"v1"}`, ""); err != nil {
		t.Fatalf("patch metadata: %v", err)
	}
	var meta string
	if err := db.QueryRow(`SELECT metadata_json FROM media_assets WHERE id = $1`, id).Scan(&meta); err != nil {
		t.Fatal(err)
	}
	var metaMap map[string]any
	if err := json.Unmarshal([]byte(meta), &metaMap); err != nil {
		t.Fatalf("metadata not JSON: %v (%s)", err, meta)
	}
	if metaMap["enrich"] != "v1" || metaMap["content_hash"] != "sha256:content" {
		t.Fatalf("metadata merge lost canonical keys: %v", metaMap)
	}

	// Replace.
	if err := c.ReplaceMetadataJSON(ctx, id, `{"replaced":true}`, ""); err != nil {
		t.Fatalf("replace metadata: %v", err)
	}
	if err := db.QueryRow(`SELECT metadata_json FROM media_assets WHERE id = $1`, id).Scan(&meta); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(meta, `"replaced"`) {
		t.Fatalf("metadata replace failed: %s", meta)
	}

	// Lifecycle + search text + folder path.
	if err := c.UpdateLifecycle(ctx, id, "DELETE_REQUESTED", "2026-09-02T00:00:00Z", ""); err != nil {
		t.Fatalf("lifecycle: %v", err)
	}
	if err := c.UpdateSearchText(ctx, id, "new search", ""); err != nil {
		t.Fatalf("search text: %v", err)
	}
	if err := c.UpdateFolderPath(ctx, id, "folder-9", "/9", ""); err != nil {
		t.Fatalf("folder path: %v", err)
	}
	var lifecycle, searchText, folderID string
	if err := db.QueryRow(`SELECT lifecycle_state, search_text, folder_id FROM media_assets WHERE id = $1`, id).Scan(&lifecycle, &searchText, &folderID); err != nil {
		t.Fatal(err)
	}
	if lifecycle != "DELETE_REQUESTED" || searchText != "new search" || folderID != "folder-9" {
		t.Fatalf("mutation round-trip mismatch: %q %q %q", lifecycle, searchText, folderID)
	}

	// Orphan marker.
	if err := c.UpdateOrphanMetadata(ctx, id, time.Now().UTC(), "local"); err != nil {
		t.Fatalf("orphan metadata: %v", err)
	}

	// PersistEmbeddingJSON writes the canonical media_embeddings surface.
	if err := pgmedia.NewVectorSurfaceWriter(db).RegisterEmbeddingFamily(ctx, "visual", pgmedia.DefaultVisualModelID, pgmedia.DefaultVisualDim); err != nil {
		t.Fatalf("register visual family: %v", err)
	}
	visualVec := make([]float64, pgmedia.DefaultVisualDim)
	visualVec[0] = 0.1
	if err := c.PersistEmbeddingJSON(ctx, id, "visual", visualVec, "embedded"); err != nil {
		t.Fatalf("visual embedding: %v", err)
	}
	if err := c.PersistEmbeddingJSON(ctx, id, "bogus", nil, ""); err == nil {
		t.Fatal("unknown embedding channel must be rejected")
	}
	var visual string
	if err := db.QueryRow(`SELECT embedding::text FROM media_embeddings WHERE asset_id = $1 AND embedding_type = 'visual' AND model_id = $2`, id, pgmedia.DefaultVisualModelID).Scan(&visual); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(visual, "[0.1,0") {
		t.Fatalf("visual embedding = %q, want a vector starting with [0.1,0", visual)
	}

	// INDEXED CAS: requires INDEXING + matching source_version (parity with
	// the SQLite SetMediaAssetIndexed fence).
	var sourceVersion string
	if err := db.QueryRow(`SELECT source_version FROM media_assets WHERE id = $1`, id).Scan(&sourceVersion); err != nil {
		t.Fatal(err)
	}
	if err := c.SetIndexState(ctx, id, "INDEXING", ""); err != nil {
		t.Fatalf("set INDEXING: %v", err)
	}
	ok, err := c.SetIndexed(ctx, id, "sha256:bytes", sourceVersion, "e5", "v1", "hash1")
	if err != nil {
		t.Fatalf("SetIndexed: %v", err)
	}
	if !ok {
		t.Fatal("SetIndexed CAS should succeed with matching source_version + INDEXING")
	}
	// Replay with wrong version fails the CAS (zero rows, ok=false).
	ok, err = c.SetIndexed(ctx, id, "sha256:other", "wrong-version", "e5", "v1", "hash1")
	if err != nil {
		t.Fatalf("SetIndexed stale: %v", err)
	}
	if ok {
		t.Fatal("stale SetIndexed must be a zero-row no-op (ok=false)")
	}
}

func TestParity_UpdateDriveDeliveryByLegacyHash(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()

	// The Drive projection keys on source='image' + content_sha256, and
	// content_sha256 holds the BYTE identity (Content.ContentSHA256 =
	// "sha256:bytes") — the 010 contract repointed this lookup away from the
	// retired legacy hash bucket.
	req := fullCommitRequest()
	req.Asset.Source = "image"
	req.Asset.Filename = "image.jpg"
	req.Asset.MediaType = "image"
	req.IndexPolicy = mediacommit.IndexPolicy{Indexable: false}
	if _, err := c.CommitMediaAsset(ctx, req); err != nil {
		t.Fatal(err)
	}

	err := c.UpdateDriveDeliveryByLegacyHash(ctx, "sha256:bytes", persistence.DriveDeliveryMutation{
		DriveFileID: "drv-1", DriveLink: "https://drive.example/1", DownloadLink: "https://dl.example/1", Status: "delivered",
	})
	if err != nil {
		t.Fatalf("UpdateDriveDeliveryByLegacyHash: %v", err)
	}
	var driveFileID, deliveryStatus string
	if err := db.QueryRow(`SELECT drive_file_id, metadata_json::jsonb->>'delivery_status' FROM media_assets WHERE id = $1`, req.Asset.AssetID).Scan(&driveFileID, &deliveryStatus); err != nil {
		t.Fatal(err)
	}
	if driveFileID != "drv-1" || deliveryStatus != "delivered" {
		t.Fatalf("drive delivery mismatch: %q %q", driveFileID, deliveryStatus)
	}

	// Unknown hash fails closed.
	if err := c.UpdateDriveDeliveryByLegacyHash(ctx, "missing", persistence.DriveDeliveryMutation{Status: "delivered"}); err == nil {
		t.Fatal("unknown legacy hash must fail closed")
	}
}

func TestParity_UpdateDriveDeliveryByAssetID(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()
	req := fullCommitRequest()
	req.Asset.Source = "image"
	req.Asset.Filename = "image.jpg"
	req.Asset.MediaType = "image"
	req.IndexPolicy = mediacommit.IndexPolicy{Indexable: false}
	if _, err := c.CommitMediaAsset(ctx, req); err != nil {
		t.Fatal(err)
	}

	err := c.UpdateDriveDeliveryByAssetID(ctx, req.Asset.AssetID, persistence.DriveDeliveryMutation{
		DriveFileID: "drv-asset-id", DriveLink: "https://drive.example/asset", DownloadLink: "https://dl.example/asset", Status: "ready",
	})
	if err != nil {
		t.Fatalf("UpdateDriveDeliveryByAssetID: %v", err)
	}
	var driveFileID, deliveryStatus, locationURI, locationID string
	if err := db.QueryRow(`SELECT drive_file_id, metadata_json::jsonb->>'delivery_status' FROM media_assets WHERE id = $1`, req.Asset.AssetID).Scan(&driveFileID, &deliveryStatus); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT uri, external_id FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'`, req.Asset.AssetID).Scan(&locationURI, &locationID); err != nil {
		t.Fatal(err)
	}
	if driveFileID != "drv-asset-id" || deliveryStatus != "ready" || locationURI != "drive://drv-asset-id" || locationID != "drv-asset-id" {
		t.Fatalf("drive projection mismatch: asset=%q status=%q location=%q external=%q", driveFileID, deliveryStatus, locationURI, locationID)
	}
	if err := c.UpdateDriveDeliveryByAssetID(ctx, "missing-image", persistence.DriveDeliveryMutation{Status: "ready"}); err == nil {
		t.Fatal("unknown asset id must fail closed")
	}
}

// ── Renditions + index event seams ──────────────────────────────────────

func TestParity_CommitRenditionTx(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()

	res, err := c.CommitMediaAsset(ctx, fullCommitRequest())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	err = c.CommitRenditionTx(ctx, tx, res.AssetID, persistence.RenditionCommit{
		Kind: "proxy", Provider: "local", URI: "/data/proxy/1.mp4",
		MimeType: "video/mp4", SizeBytes: 1234, SHA256: "sha256:rend",
		Width: 640, Height: 360, FPS: 30, Bitrate: 800, Container: "mp4", Codec: "h264",
	}, now)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("CommitRenditionTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var kind, container string
	var locationID int64
	if err := db.QueryRow(`SELECT kind, container, location_id FROM asset_renditions WHERE asset_id = $1 AND kind = 'proxy'`, res.AssetID).Scan(&kind, &container, &locationID); err != nil {
		t.Fatalf("rendition row: %v", err)
	}
	if container != "mp4" || locationID == 0 {
		t.Fatalf("rendition mismatch: container=%q location_id=%d", container, locationID)
	}
	var locationKind string
	if err := db.QueryRow(`SELECT location_kind FROM asset_locations WHERE id = $1`, locationID).Scan(&locationKind); err != nil {
		t.Fatalf("rendition location: %v", err)
	}
	if locationKind != "local" {
		t.Fatalf("rendition location kind = %q, want local", locationKind)
	}
}

// TestParity_CommitRenditionTx_PreservesPrimaryLocationFlag pins that a
// rendition write never DEMOTES the asset's primary locator.
//
// CommitRenditionTx upserts asset_locations on (asset_id, location_kind) and
// the INSERT hardcodes is_primary = 0. With `is_primary = excluded.is_primary`
// in the ON CONFLICT clause, registering a rendition that shares the primary
// location's kind cleared the flag on the exact row a reader trusts to resolve
// the Drive object — so the asset's Drive locator stayed present but stopped
// being primary. The primary locator is decided by the ASSET commit; a
// rendition only adds technical metadata about bytes that already have a home.
//
// Non-vacuity: restoring `is_primary = excluded.is_primary` fails this test.
func TestParity_CommitRenditionTx_PreservesPrimaryLocationFlag(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()

	req := persistence.CommitRequest{
		AssetID: "rend_primary_1", Source: "youtube", Name: "R", Filename: "r.mp4",
		MediaType: "video", ContentHash: "sha256:rend-primary", LifecycleState: "ACTIVE",
		SearchText: "r", EmitIndexEvent: false,
		Locations: []persistence.LocationCommit{{
			Kind: "drive", Provider: "drive", URI: "drive://primary-file",
			ExternalID: "primary-file", WebViewLink: "https://drive.example/primary-file",
			MimeType: "video/mp4", FileSizeBytes: 4096, IsPrimary: true,
		}},
	}
	if _, err := c.CommitAndIndex(ctx, req); err != nil {
		t.Fatalf("CommitAndIndex: %v", err)
	}

	var primaryBefore bool
	if err := db.QueryRow(`SELECT is_primary FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'`, req.AssetID).Scan(&primaryBefore); err != nil {
		t.Fatalf("primary before: %v", err)
	}
	if !primaryBefore {
		t.Fatalf("primary flag before the rendition write = %v, want true", primaryBefore)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Same location_kind as the primary locator: this is the collision case.
	if err := c.CommitRenditionTx(ctx, tx, req.AssetID, persistence.RenditionCommit{
		Kind: "master", Provider: "drive", FileID: "primary-file", URI: "drive://primary-file",
		MimeType: "video/mp4", SizeBytes: 4096, SHA256: "sha256:rend-primary",
		Container: "mp4", Codec: "h264", Width: 1920, Height: 1080, FPS: 24,
	}, time.Now().UTC().Format(time.RFC3339)); err != nil {
		_ = tx.Rollback()
		t.Fatalf("CommitRenditionTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var primaryAfter bool
	if err := db.QueryRow(`SELECT is_primary FROM asset_locations WHERE asset_id = $1 AND location_kind = 'drive'`, req.AssetID).Scan(&primaryAfter); err != nil {
		t.Fatalf("primary after: %v", err)
	}
	if !primaryAfter {
		t.Errorf("is_primary after committing a rendition sharing the location kind = %v, want true (a rendition must not demote the asset's primary locator)", primaryAfter)
	}

	// The rendition row itself must exist and point at that location.
	var kind, container string
	var locationID int64
	if err := db.QueryRow(`SELECT kind, container, location_id FROM asset_renditions WHERE asset_id = $1 AND kind = 'master'`, req.AssetID).Scan(&kind, &container, &locationID); err != nil {
		t.Fatalf("master rendition row: %v", err)
	}
	if container != "mp4" || locationID == 0 {
		t.Fatalf("master rendition mismatch: container=%q location_id=%d", container, locationID)
	}
}

func TestParity_CommitIndexEventTx(t *testing.T) {
	c, db := newPostgresCommitter(t)
	ctx := context.Background()

	res, err := c.CommitMediaAsset(ctx, fullCommitRequest())
	if err != nil {
		t.Fatal(err)
	}
	// Strip the existing event to prove the seam can re-emit.
	if _, err := db.Exec(`DELETE FROM outbox_events WHERE aggregate_id = $1`, res.AssetID); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CommitIndexEventTx(ctx, tx, res.AssetID, "youtube", "sha256:content", "video"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("CommitIndexEventTx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := countWhere(t, db, "outbox_events", "aggregate_id", res.AssetID); got != 1 {
		t.Fatalf("outbox events after index event = %d, want 1", got)
	}
}
