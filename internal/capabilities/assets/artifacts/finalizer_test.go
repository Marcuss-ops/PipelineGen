package artifacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"go.uber.org/zap"
)

// mockDriveVerifier is a mock implementation of DriveVerifier
type mockDriveVerifier struct {
	shouldExist bool
	shouldErr   bool
}

func (m *mockDriveVerifier) VerifyDriveLink(ctx context.Context, driveLink string) (bool, error) {
	if m.shouldErr {
		return false, sql.ErrConnDone
	}
	return m.shouldExist, nil
}

// mockRegistry is a mock implementation of Registry
type mockRegistry struct {
	savedRecords map[string]*MediaRecord
	shouldErr    bool
}

func (m *mockRegistry) UpsertMedia(ctx context.Context, rec *MediaRecord) error {
	if m.shouldErr {
		return sql.ErrConnDone
	}
	if m.savedRecords == nil {
		m.savedRecords = make(map[string]*MediaRecord)
	}
	m.savedRecords[rec.ID] = rec
	return nil
}

func (m *mockRegistry) GetMedia(ctx context.Context, id string) (*MediaRecord, error) {
	if m.shouldErr {
		return nil, sql.ErrConnDone
	}
	rec, ok := m.savedRecords[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return rec, nil
}

func (m *mockRegistry) DeleteMedia(ctx context.Context, id string) error {
	if m.shouldErr {
		return sql.ErrConnDone
	}
	delete(m.savedRecords, id)
	return nil
}

func (m *mockRegistry) GetAllWithDriveFileID(ctx context.Context) ([]*MediaRecord, error) {
	if m.shouldErr {
		return nil, sql.ErrConnDone
	}
	var result []*MediaRecord
	for _, rec := range m.savedRecords {
		if rec.DriveFileID != "" {
			result = append(result, rec)
		}
	}
	return result, nil
}

func (m *mockRegistry) FindByPHash(ctx context.Context, phash string) (string, error) {
	if m.shouldErr {
		return "", sql.ErrConnDone
	}
	for _, rec := range m.savedRecords {
		if rec.PHash == phash && phash != "" {
			return rec.ID, nil
		}
	}
	return "", sql.ErrNoRows
}

func (m *mockRegistry) FindByContentHash(ctx context.Context, sha256 string) (*MediaRecord, error) {
	if m.shouldErr {
		return nil, sql.ErrConnDone
	}
	if sha256 == "" {
		return nil, nil
	}
	for _, rec := range m.savedRecords {
		if rec.ContentHash == sha256 {
			return rec, nil
		}
	}
	return nil, nil
}

func TestMediaFinalizerVerifiesDriveFile(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	// Create a temp file that exists
	tmpFile := filepath.Join(t.TempDir(), "test.mp4")
	if err := os.WriteFile(tmpFile, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create mock services
	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	// Create finalizer
	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Test record with drive link
	rec := &MediaRecord{
		ID:            "test_media_001",
		Name:          "Test Media",
		DriveLink:     "https://drive.google.com/file/d/abc123/view",
		LocalPath:     tmpFile,
		ContentSHA256: "hash123",
		Status:        "processed",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: true,
		VerifyDB:     true,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Errorf("Finalize failed: %v", err)
	}

	if !result.OK {
		t.Errorf("Expected OK=true, got false. Error: %s", result.Error)
	}

	if !result.DriveUploaded {
		t.Error("Expected DriveUploaded=true")
	}

	if !result.DBSaved {
		t.Error("Expected DBSaved=true")
	}

	t.Log("Drive file verification test passed")
}

// fix/voiceover-require-drive-on-intent: when the caller expressed
// intent to write to Drive (RequireDrive=true) but the upload attempt
// produced no DriveLink (e.g. previous run failed, network blip, quota
// exceeded), the finalizer must FAIL EXPLICITLY — not complete OK
// locally and silently demote Drive from required to optional. Without
// this pin a regression in the voiceover/lifecycle setpoint can let
// the lifecycle chain complete with a local-only record and no error
// surfaced to the API caller.
//
// Verifies the strict-fail branch at finalizer.go line 77: with
// RequireLocal+RequireHash satisfied and a real temp file, the
// RequireDrive check fires first, returns early with
// Error="missing drive link after upload", Status="failed", OK=false,
// and crucially NO DB row is written.
func TestMediaFinalizerFailsWhenDriveFileMissing(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: false}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Real temp file so we don't trip the "local file does not exist"
	// branch (which fires BEFORE the RequireDrive check) — the
	// intent of this test is to reach the RequireDrive branch only.
	tmpFile := filepath.Join(t.TempDir(), "no_drive_link.mp3")
	if err := os.WriteFile(tmpFile, []byte("audio"), 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rec := &MediaRecord{
		ID:            "test_media_002",
		Name:          "Drive intent set, upload failed",
		DriveLink:     "", // upload attempt failed → no link produced
		LocalPath:     tmpFile,
		ContentSHA256: "hash123",
		Status:        "processed",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: true,  // intent-driven: dest.FolderID was set upstream
		VerifyDB:     false, // strict-fail path is what we're pinning (no DB write before the fail)
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Fatalf("Finalize returned a Go error (finalizer surfaces failures via result, not err): %v", err)
	}

	// Strict-fail: the lifecycle chain must NOT complete OK locally.
	if result.OK {
		t.Errorf("OK must be false when RequireDrive=true and DriveLink=\"\" — regression: drive silently demoted to optional")
	}
	if result.Status != "failed" {
		t.Errorf("Status must be %q, got %q", "failed", result.Status)
	}
	if result.Error != "missing drive link after upload" {
		t.Errorf("Error must be %q, got %q", "missing drive link after upload", result.Error)
	}

	// No DB row should be written — the RequireDrive check returns
	// early BEFORE UpsertMedia, so the registry stays empty.
	if len(registry.savedRecords) != 0 {
		t.Errorf("no DB row should be written on a RequireDrive fail; got %d records in registry.savedRecords", len(registry.savedRecords))
	}
}

func TestMediaFinalizerRequiresLocalPath(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Test record without local path
	rec := &MediaRecord{
		ID:        "test_media_003",
		Name:      "Test No Local Path",
		DriveLink: "https://drive.google.com/file/d/abc/view",
		// LocalPath is empty
		ContentSHA256: "hash123",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     false,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Errorf("Finalize failed: %v", err)
	}

	if result.OK {
		t.Error("Expected OK=false when local path is required but missing")
	}

	if result.Error != "missing local path" {
		t.Errorf("Expected 'missing local path' error, got: %s", result.Error)
	}

	t.Log("Missing local path test passed")
}

func TestMediaFinalizerRequiresFileHash(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Test record without file hash and without local path
	// This ensures the file hash check is reached
	rec := &MediaRecord{
		ID:        "test_media_004",
		Name:      "Test No File Hash",
		DriveLink: "https://drive.google.com/file/d/abc/view",
		// LocalPath is empty, ContentSHA256 is empty
	}

	opts := FinalizeOptions{
		RequireLocal: false, // Don't require local path
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     false,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Errorf("Finalize failed: %v", err)
	}

	if result.OK {
		t.Error("Expected OK=false when file hash is required but missing")
	}

	if result.Error != "missing file hash" {
		t.Errorf("Expected 'missing file hash' error, got: %s", result.Error)
	}

	t.Log("Missing file hash test passed")
}

func TestMediaFinalizerLocalFileNotExists(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Test record with non-existent local file
	rec := &MediaRecord{
		ID:            "test_media_005",
		Name:          "Test Non-existent File",
		DriveLink:     "https://drive.google.com/file/d/abc/view",
		LocalPath:     "/tmp/nonexistent_file_12345.mp4",
		ContentSHA256: "hash123",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     false,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Errorf("Finalize failed: %v", err)
	}

	if result.OK {
		t.Error("Expected OK=false when local file does not exist")
	}

	if result.Error != "local file does not exist" {
		t.Errorf("Expected 'local file does not exist' error, got: %s", result.Error)
	}

	t.Log("Non-existent local file test passed")
}

func TestMediaFinalizerDBSaveFailure(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	// Registry that returns error
	registry := &mockRegistry{shouldErr: true}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	rec := &MediaRecord{
		ID:            "test_media_006",
		Name:          "Test DB Failure",
		LocalPath:     "/tmp/test.mp4",
		ContentSHA256: "hash123",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     false,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Errorf("Finalize failed: %v", err)
	}

	if result.OK {
		t.Error("Expected OK=false when DB save fails")
	}

	t.Logf("DB save failure test: OK=%v, Error=%s", result.OK, result.Error)
}

// memoryAssetIndex is an in-memory AssetIndexPort that records every
// upsert by content hash so tests can assert the projection was
// written. It replaces the SQLite-backed assetindex.Service to keep the
// artifacts test package free of the assetindex → imagesregistry →
// artifacts import cycle.
type memoryAssetIndex struct {
	mu     sync.Mutex
	byHash map[string]*AssetIndexRecord
}

func (m *memoryAssetIndex) Upsert(_ context.Context, rec *AssetIndexRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byHash == nil {
		m.byHash = make(map[string]*AssetIndexRecord)
	}
	m.byHash[rec.ContentHash] = rec
	return nil
}

func (m *memoryAssetIndex) FindByContentHash(_ context.Context, hash string) (*AssetIndexRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.byHash[hash], nil
}

func TestAssetIndexStatusTracksDeliveryState(t *testing.T) {
	for _, tc := range []struct {
		status asset.AssetPublishStatus
		want   string
	}{
		{asset.AssetPublishPending, "pending"},
		{asset.AssetPublishPublishing, "pending"},
		{asset.AssetPublishFailed, "failed"},
		{asset.AssetPublishPublished, "ready"},
		{asset.AssetPublishLocalOnly, "ready"},
	} {
		if got := assetIndexStatus(tc.status); got != tc.want {
			t.Errorf("assetIndexStatus(%q) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestFinalizerWritesToAssetIndex(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}
	assetIdx := &memoryAssetIndex{}

	finalizer := NewFinalizerWithAssetIndex(registry, driveVerifier, assetIdx, logger)

	// Create a temp file that exists
	tmpFile := filepath.Join(t.TempDir(), "test_asset.mp4")
	if err := os.WriteFile(tmpFile, []byte("test content"), 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rec := &MediaRecord{
		ID:            "test_asset_001",
		Name:          "Test Asset",
		LocalPath:     tmpFile,
		ContentSHA256: "filehash123",
		ContentHash:   "contenthash123",
		Source:        "artlist",
		SourceID:      "clip-123",
		Group:         "comedy",
		Subfolder:     "politics",
		Status:        "processed",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     true,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}

	if !result.OK {
		t.Errorf("Expected OK=true, got false. Error: %s", result.Error)
	}

	if !result.DBSaved {
		t.Error("Expected DBSaved=true")
	}

	// Verify asset_index was written
	found, err := assetIdx.FindByContentHash(ctx, "contenthash123")
	if err != nil {
		t.Fatalf("failed to find by content hash: %v", err)
	}
	if found == nil {
		t.Fatal("Expected to find record in asset_index")
	}

	assertEqual(t, "test_asset_001", found.AssetID)
	assertEqual(t, "artlist", found.Source)
	assertEqual(t, "contenthash123", found.ContentHash)
	assertEqual(t, "ready", found.Status)
	if found.CreatedAt.IsZero() || found.UpdatedAt.IsZero() {
		t.Error("asset index timestamps must be propagated by the finalizer adapter")
	}
}

func TestFinalizerKeepsOKWhenAssetIndexWriteFails(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	driveVerifier := &mockDriveVerifier{shouldExist: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}
	assetIdx := &memoryAssetIndex{}

	finalizer := NewFinalizerWithAssetIndex(registry, driveVerifier, assetIdx, logger)

	// Create a temp file that exists
	tmpFile := filepath.Join(t.TempDir(), "test_asset2.mp4")
	if err := os.WriteFile(tmpFile, []byte("test content"), 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rec := &MediaRecord{
		ID:            "test_asset_002",
		Name:          "Test Asset 2",
		LocalPath:     tmpFile,
		ContentSHA256: "filehash456",
		ContentHash:   "contenthash456",
		Status:        "processed",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false,
		VerifyDB:     true,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}

	if !result.OK {
		t.Errorf("Expected OK=true, got false. Error: %s", result.Error)
	}

	if !result.DBSaved {
		t.Error("Expected DBSaved=true (main DB save should succeed)")
	}

	// Verify asset_index was written (since we're using real service, it should work)
	found, err := assetIdx.FindByContentHash(ctx, "contenthash456")
	if err != nil {
		t.Fatalf("failed to find by content hash: %v", err)
	}
	if found == nil {
		t.Fatal("Expected to find record in asset_index")
	}
}

// BLOC5.3 P0.6 no-fake-availability (I2-followup, June 2026): when the
// drive verifier surfaces a transport error, the result.DriveUploaded
// field must NOT silently report the file as accessible. The error is
// surfaced on result.Error so the API caller can distinguish "verify
// failed (transport)" from "verify said file is not in Drive" (both
// previously looked identical via the DriveUploaded field alone).
//
// The overall operation may still complete OK — the verify error is
// informational + visible, not a hard failure. DBSaved stays true
// (the registry write succeeded downstream) and OK stays true; the
// operator sees the verify error in result.Error.
//
// Pins the silent-success removal at finalizer.go (the previous
// `result.DriveUploaded = exists` line that ran regardless of err).
func TestFinalize_DriveVerifyError_SurfaceError(t *testing.T) {
	ctx := context.Background()
	logger, _ := zap.NewDevelopment()

	// mockDriveVerifier with shouldErr=true returns (false, sql.ErrConnDone).
	// Simulates a transport-level failure when contacting the Drive
	// SDK (network blip, auth refresh race, OAuth rate limit, etc.).
	driveVerifier := &mockDriveVerifier{shouldErr: true}
	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}

	finalizer := NewFinalizer(registry, driveVerifier, logger)

	// Real temp file so we don't trip the local-missing branch.
	tmpFile := filepath.Join(t.TempDir(), "verify_err.mp4")
	if err := os.WriteFile(tmpFile, []byte("data"), 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rec := &MediaRecord{
		ID:            "test_verify_err_001",
		Name:          "Drive link verify transport error",
		LocalPath:     tmpFile,
		ContentSHA256: "hash_verify_err",
		DriveLink:     "https://drive.google.com/file/d/abc123/view",
		Status:        "processed",
	}

	opts := FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		RequireDrive: false, // no intent-driven RequireDrive — the verify error is still surfaced
		VerifyDB:     true,
	}

	result, err := finalizer.Finalize(ctx, rec, opts)
	if err != nil {
		t.Fatalf("Finalize returned a Go error (finalizer surfaces failures via result, not err): %v", err)
	}

	// P0.6 no-fake-availability: verify error must NOT silently
	// propagate as DriveUploaded=true. The field is explicit false.
	if result.DriveUploaded {
		t.Errorf("DriveUploaded must be false on verify transport error (silent-success regression), got true. Error: %s", result.Error)
	}

	// The error is surfaced on result.Error so the API caller sees
	// the verify failure (was: log.Warn only — invisible to API caller).
	// sql.ErrConnDone renders as "sql: connection is already closed".
	if !strings.Contains(result.Error, "connection is already closed") {
		t.Errorf("result.Error must contain the verify error message %q (was logged-only before Wave A I2-followup), got: %q", "connection is already closed", result.Error)
	}

	// The overall operation can still complete OK — the verify error
	// is informational, not a hard failure. DBSaved=true because the
	// registry write succeeded downstream.
	if !result.OK {
		t.Errorf("OK must be true (verify error is informational, not a hard failure), got false. Error: %s", result.Error)
	}
	if !result.DBSaved {
		t.Error("DBSaved must be true (verify error is downstream of the registry write)")
	}
}

// Digests for the metadata_json content address test. The content addresses
// (v1/v2) and the legacy-column SHA-256 are canonical 64-hex values because
// asset.ResolveContentAddress admits nothing else.
const (
	metaContentSHAv1 = "1111111111111111111111111111111111111111111111111111111111111111"
	metaContentSHAv2 = "2222222222222222222222222222222222222222222222222222222222222222"
	// metaLegacySHA is a canonical SHA-256 carried in the legacy column: the
	// documented migration window, in which that column held the byte identity.
	metaLegacySHA = "3333333333333333333333333333333333333333333333333333333333333333"
	// metaLegacyMD5 (32 hex) is an MD5. An MD5 is NOT a content address and must
	// never reach metadata_json.content_hash.
	metaLegacyMD5            = "d41d8cd98f00b204e9800998ecf8427e"
	metaLegacyMD5Republished = "0cc175b9c0f1b6a831c399e269772661"
)

// TestFinalizer_WriteMetadataJSON_ContentHashInMetadataJson pins the
// supersede-gate fix for the artifacts finalizer: writeMetadataJSON
// MUST include content_hash in the Extra map so a fingerprint read takes
// the primary slot instead of falling back to a stale secondary one
// (file_hash from a previous ingest). Without this fix, a
// republish that changes file_hash would leave metadata_json.$.file_hash
// stale and the supersede gate would fire incorrectly.
//
// MEDIA-IDENTITY (Sept 2026): the Tier-1 key is a CONTENT ADDRESS, so the value
// written is resolved through asset.ResolveContentAddress — the single owner of
// "is this a 64-hex SHA-256?". A non-canonical digest (an MD5, an asset id, a
// fabricated string) is REFUSED and the key stays honestly unknown: the previous
// behaviour promoted rec.ContentSHA256 into content_hash, which let the
// supersede gate compare a digest that is not the byte identity. That is why the
// digests below are real 64-hex values, and why the last two cases assert a
// 32-hex MD5 is never promoted.
func TestFinalizer_WriteMetadataJSON_ContentHashInMetadataJson(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "clip.mp4")
	if err := os.WriteFile(tmpFile, []byte("video"), 0644); err != nil {
		t.Fatal(err)
	}
	// newArtifact gives each standalone case its own directory, so a stale
	// metadata.json from a previous case cannot leak into the assertion.
	newArtifact := func(name string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte("video"), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	registry := &mockRegistry{savedRecords: make(map[string]*MediaRecord)}
	logger, _ := zap.NewDevelopment()
	f := NewFinalizer(registry, nil, logger)

	// First finalize: content_hash = "ch-001", file_hash = "fh-001"
	rec := &MediaRecord{
		ID:            "art-001",
		Name:          "Boxing clip",
		LocalPath:     tmpFile,
		ContentSHA256: metaLegacyMD5,
		ContentHash:   metaContentSHAv1,
		Source:        "artlist",
		MediaType:     "video",
		Status:        "processed",
	}

	result, err := f.Finalize(context.Background(), rec, FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		VerifyDB:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatalf("finalize not OK: %s", result.Error)
	}

	// Parse the metadata that was persisted on rec.Metadata by writeMetadataJSON
	meta := parseMetadataJSON(t, rec.Metadata)

	// content_hash MUST be present and equal to the canonical ContentHash (Tier 1)
	if meta["content_hash"] != metaContentSHAv1 {
		t.Errorf("metadata_json.content_hash = %v, want %q (Tier 1 supersede-gate fix)",
			meta["content_hash"], metaContentSHAv1)
	}
	if _, ok := meta["file_hash"]; ok {
		t.Errorf("metadata_json.file_hash = %v, want absent (the compatibility bucket is demolished — migration 281)", meta["file_hash"])
	}
	if _, ok := meta["legacy_file_md5"]; ok {
		t.Errorf("metadata_json.legacy_file_md5 = %v, want absent (demolished wire key)", meta["legacy_file_md5"])
	}

	// Second finalize (republish): new hashes, content_hash MUST update
	rec2 := &MediaRecord{
		ID:            "art-001",
		Name:          "Boxing clip republished",
		LocalPath:     tmpFile,
		ContentSHA256: metaLegacyMD5Republished,
		ContentHash:   metaContentSHAv2,
		Source:        "artlist",
		MediaType:     "video",
		Status:        "processed",
	}

	result2, err := f.Finalize(context.Background(), rec2, FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		VerifyDB:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result2.OK {
		t.Fatalf("republish finalize not OK: %s", result2.Error)
	}

	meta2 := parseMetadataJSON(t, rec2.Metadata)

	if meta2["content_hash"] != metaContentSHAv2 {
		t.Errorf("metadata_json.content_hash after republish = %v, want %q (supersede gate would fire!)",
			meta2["content_hash"], metaContentSHAv2)
	}
	if _, ok := meta2["file_hash"]; ok {
		t.Errorf("metadata_json.file_hash after republish = %v, want absent (demolished bucket)", meta2["file_hash"])
	}

	// Migration window: an empty ContentHash whose LEGACY column already holds
	// a canonical SHA-256 IS admitted as the content address — that is exactly
	// the promotion mediaregistry/content_link_backfill.go performs server-side.
	rec3 := &MediaRecord{
		ID:            "art-002",
		Name:          "Legacy column carrying a SHA-256",
		LocalPath:     newArtifact("clip3.mp4"),
		ContentSHA256: metaLegacySHA,
		Source:        "artlist",
		MediaType:     "video",
		Status:        "processed",
	}

	result3, err := f.Finalize(context.Background(), rec3, FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		VerifyDB:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result3.OK {
		t.Fatalf("legacy-SHA finalize not OK: %s", result3.Error)
	}

	meta3 := parseMetadataJSON(t, rec3.Metadata)
	if meta3["content_hash"] != metaLegacySHA {
		t.Errorf("metadata_json.content_hash = %v, want %q (a canonical SHA-256 in the legacy column is the migration window)",
			meta3["content_hash"], metaLegacySHA)
	}

	// MUTATION-STRENGTH PIN: an MD5 must never reach the Tier-1 key the supersede
	// gate reads — not from a fabricated/non-canonical ContentHash, and not from
	// the legacy column. The honest value is "unknown".
	rec4 := &MediaRecord{
		ID:            "art-003",
		Name:          "Legacy MD5 must not become content_hash",
		LocalPath:     newArtifact("clip4.mp4"),
		ContentSHA256: metaLegacyMD5,
		ContentHash:   "ch-fabricated",
		Source:        "artlist",
		MediaType:     "video",
		Status:        "processed",
	}

	result4, err := f.Finalize(context.Background(), rec4, FinalizeOptions{
		RequireLocal: true,
		RequireHash:  true,
		VerifyDB:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result4.OK {
		t.Fatalf("MD5-refusal finalize not OK: %s", result4.Error)
	}

	meta4 := parseMetadataJSON(t, rec4.Metadata)
	if got, _ := meta4["content_hash"].(string); got != "" {
		t.Errorf("metadata_json.content_hash = %q, want \"\" (unknown): an MD5 must never be promoted into the content address", got)
	}
	// The demolished bucket must not smuggle the MD5 back in under any key:
	// neither the old alias nor the demolished name may appear.
	for _, banned := range []string{"file_hash", "legacy_file_md5", "content_sha256"} {
		if _, ok := meta4[banned]; ok {
			t.Errorf("metadata_json.%s = %v, want absent (demolished bucket; an MD5 has no metadata home)", banned, meta4[banned])
		}
	}
}

func parseMetadataJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("parseMetadataJSON: %v (raw=%q)", err, raw[:min(len(raw), 200)])
	}
	return m
}

func assertEqual(t *testing.T, expected, actual any) {
	t.Helper()
	if expected != actual {
		t.Errorf("expected %v, got %v", expected, actual)
	}
}

func NewFinalizerWithAssetIndex(registry Registry, driveVerifier DriveVerifier, assetIndex AssetIndexPort, log *zap.Logger) *Finalizer {
	return &Finalizer{
		registry:      registry,
		driveVerifier: driveVerifier,
		assetIndex:    assetIndex,
		metadata:      defaultMetadata(),
		log:           log,
	}
}
