package vidrush

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
	"go.uber.org/zap"
)

func unreachableSourceCandidate(assetID, hash string) scriptpkg.SegmentAssetCandidate {
	return scriptpkg.SegmentAssetCandidate{
		AssetID:       assetID,
		Provider:      scriptpkg.VidRushProviderInternetImages,
		Query:         "entity portrait",
		ContentSHA256: hash,
		SourceURL:     "http://127.0.0.1:1/never-served",
	}
}

// TestAcquireResolvesFromLocalCASBeforeTheProvider is the first leg of the
// local-first order (CAS → Drive → Internet): a warm run that still has the
// bytes must not open a network download, which is what made a repeated run
// re-fetch, re-verify and re-finalize images it had already acquired.
func TestAcquireResolvesFromLocalCASBeforeTheProvider(t *testing.T) {
	payload := []byte("entity-image-bytes")
	store := newTestCASStore(t)
	object, err := store.Put(context.Background(), bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	provider := &vidRushInternetImageProvider{cas: store, log: zap.NewNop()}

	artifact, err := provider.Acquire(context.Background(), unreachableSourceCandidate("entity-image-1", object.SHA256))
	if err != nil {
		t.Fatalf("Acquire from CAS: %v", err)
	}
	wantPath, err := store.LocalPath(object.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if artifact.LocalPath != wantPath {
		t.Fatalf("local path = %q, want the CAS object %q", artifact.LocalPath, wantPath)
	}
	if artifact.ContentSHA256 != object.SHA256 {
		t.Fatalf("content address = %q, want %q", artifact.ContentSHA256, object.SHA256)
	}
	if artifact.SizeBytes != int64(len(payload)) {
		t.Fatalf("size = %d, want %d", artifact.SizeBytes, len(payload))
	}
	// The source URL is unreachable on purpose: reaching it would have failed
	// the call, so a successful return proves the network was never used.
}

func TestAcquireFromCASThenVerifyPreservesObjectBytesAndMtime(t *testing.T) {
	var encoded bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 640, 360))
	for y := 0; y < 360; y++ {
		for x := 0; x < 640; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: uint8((x + y) % 255), A: 255})
		}
	}
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	store := newTestCASStore(t)
	object, err := store.Put(context.Background(), bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatalf("put JPEG in CAS: %v", err)
	}
	path, err := store.LocalPath(object.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash, beforeSize, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}

	provider := &vidRushInternetImageProvider{cas: store, log: zap.NewNop()}
	candidate := unreachableSourceCandidate("entity-image-cas-verify", object.SHA256)
	artifact, err := provider.Acquire(context.Background(), candidate)
	if err != nil {
		t.Fatalf("Acquire from CAS: %v", err)
	}
	verified, err := provider.Verify(context.Background(), artifact)
	if err != nil {
		t.Fatalf("Verify CAS artifact: %v", err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	afterHash, afterSize, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	if verified.LocalPath != path {
		t.Fatalf("verified local path = %q, want immutable CAS path %q", verified.LocalPath, path)
	}
	if beforeHash != object.SHA256 || afterHash != beforeHash || afterSize != beforeSize {
		t.Fatalf("CAS content changed during Verify: before=%s/%d after=%s/%d", beforeHash, beforeSize, afterHash, afterSize)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("CAS mtime changed during Verify: before=%s after=%s", before.ModTime(), after.ModTime())
	}
}

type fakeImageDriveRecovery struct {
	result *drive.MaterializeResult
	err    error
	req    drive.MaterializeRequest
	calls  int
}

func (f *fakeImageDriveRecovery) Materialize(_ context.Context, req drive.MaterializeRequest) (*drive.MaterializeResult, error) {
	f.calls++
	f.req = req
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

// TestAcquireRecoversArchivedBytesFromDriveBeforeTheInternet is the second leg
// of the local-first order: with the CAS wiped (new host, evicted cache) the
// permanent archive must answer, so the run does not repeat the Internet
// search the ticket exists to avoid.
func TestAcquireRecoversArchivedBytesFromDriveBeforeTheInternet(t *testing.T) {
	payload := []byte("archived-image-bytes")
	hash := digest.SHA256Bytes(payload)
	dir := t.TempDir()
	path := filepath.Join(dir, "archived.jpg")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	recovery := &fakeImageDriveRecovery{result: &drive.MaterializeResult{
		LocalPath: path, SHA256: hash, SizeBytes: int64(len(payload)),
	}}
	provider := &vidRushInternetImageProvider{drive: recovery, log: zap.NewNop()}
	candidate := unreachableSourceCandidate("entity-image-2", hash)
	candidate.DriveLink = urlutil.DriveFileURL("drive-file-2")

	artifact, err := provider.Acquire(context.Background(), candidate)
	if err != nil {
		t.Fatalf("Acquire from Drive: %v", err)
	}
	if recovery.calls != 1 {
		t.Fatalf("Drive recovery calls = %d, want 1", recovery.calls)
	}
	if recovery.req.DriveFileID != "drive-file-2" || recovery.req.ExpectedSHA256 != hash {
		t.Fatalf("materialize request = %+v, want the archived file id and content address", recovery.req)
	}
	if artifact.LocalPath != path || artifact.ContentSHA256 != hash {
		t.Fatalf("artifact = %+v, want the recovered bytes", artifact)
	}
}

// TestAcquireFromDriveRejectsBytesThatDoNotMatchTheArchiveIdentity keeps the
// content address authoritative: a Drive file whose bytes drifted must never be
// accepted as the archived image.
func TestAcquireFromDriveRejectsBytesThatDoNotMatchTheArchiveIdentity(t *testing.T) {
	payload := []byte("archived-image-bytes")
	hash := digest.SHA256Bytes(payload)
	path := filepath.Join(t.TempDir(), "archived.jpg")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	recovery := &fakeImageDriveRecovery{result: &drive.MaterializeResult{
		LocalPath: path, SHA256: digest.SHA256Bytes([]byte("other bytes")), SizeBytes: int64(len(payload)),
	}}
	provider := &vidRushInternetImageProvider{drive: recovery, log: zap.NewNop()}
	candidate := unreachableSourceCandidate("entity-image-3", hash)
	candidate.DriveLink = urlutil.DriveFileURL("drive-file-3")

	if _, ok := provider.acquireFromDrive(context.Background(), candidate); ok {
		t.Fatal("bytes that do not match the content address must not be accepted")
	}
}

// TestAcquireFromDriveWithoutALocatorFallsThrough pins the graceful miss: an
// image that has no Drive locator yet (the archive worker has not run) must
// fall through to the provider instead of failing acquisition.
func TestAcquireFromDriveWithoutALocatorFallsThrough(t *testing.T) {
	recovery := &fakeImageDriveRecovery{}
	provider := &vidRushInternetImageProvider{drive: recovery, log: zap.NewNop()}
	candidate := unreachableSourceCandidate("entity-image-4", digest.SHA256Bytes([]byte("bytes")))

	if _, ok := provider.acquireFromDrive(context.Background(), candidate); ok {
		t.Fatal("an image without a Drive locator cannot be recovered from Drive")
	}
	if recovery.calls != 0 {
		t.Fatalf("Drive recovery calls = %d, want 0", recovery.calls)
	}
}
