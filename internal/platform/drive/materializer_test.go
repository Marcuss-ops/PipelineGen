package drive

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

type materializerReader struct {
	content []byte
	calls   int
}

func (r *materializerReader) DownloadFile(context.Context, string) (io.ReadCloser, string, error) {
	r.calls++
	return io.NopCloser(bytesReader(r.content)), "video/mp4", nil
}
func (*materializerReader) GetFileMD5(context.Context, string) (string, error)     { return "", nil }
func (*materializerReader) GetFileMeta(context.Context, string) (*FileMeta, error) { return nil, nil }
func (*materializerReader) ListFiles(context.Context, string) ([]DriveFileInfo, error) {
	return nil, nil
}
func (*materializerReader) FindFileByName(context.Context, string, string) (ExistingFileLookup, error) {
	return ExistingFileLookup{}, nil
}
func (*materializerReader) FileIsNotTrashed(context.Context, string) (bool, error) { return true, nil }
func (*materializerReader) FileExists(context.Context, string) (bool, error)       { return true, nil }
func (*materializerReader) SearchFiles(context.Context, string) ([]DriveFileInfo, error) {
	return nil, nil
}

type byteReader struct {
	data []byte
	off  int
}

type overlappingMaterializerReader struct {
	content []byte
	calls   atomic.Int32
	gate    chan struct{}
	close   sync.Once
}

func (r *overlappingMaterializerReader) DownloadFile(context.Context, string) (io.ReadCloser, string, error) {
	if r.calls.Add(1) == 2 {
		r.close.Do(func() { close(r.gate) })
	}
	return io.NopCloser(&gatedByteReader{data: r.content, gate: r.gate}), "video/mp4", nil
}
func (*overlappingMaterializerReader) GetFileMD5(context.Context, string) (string, error) {
	return "", nil
}
func (*overlappingMaterializerReader) GetFileMeta(context.Context, string) (*FileMeta, error) {
	return nil, nil
}
func (*overlappingMaterializerReader) ListFiles(context.Context, string) ([]DriveFileInfo, error) {
	return nil, nil
}
func (*overlappingMaterializerReader) FindFileByName(context.Context, string, string) (ExistingFileLookup, error) {
	return ExistingFileLookup{}, nil
}
func (*overlappingMaterializerReader) FileIsNotTrashed(context.Context, string) (bool, error) {
	return true, nil
}
func (*overlappingMaterializerReader) FileExists(context.Context, string) (bool, error) {
	return true, nil
}
func (*overlappingMaterializerReader) SearchFiles(context.Context, string) ([]DriveFileInfo, error) {
	return nil, nil
}

type gatedByteReader struct {
	data []byte
	off  int
	gate <-chan struct{}
}

func (r *gatedByteReader) Read(p []byte) (int, error) {
	<-r.gate
	if r.off == len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}

func bytesReader(data []byte) *byteReader { return &byteReader{data: data} }
func (r *byteReader) Read(p []byte) (int, error) {
	if r.off == len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}

func materializerHash(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h[:])
}

func TestCanonicalAssetMaterializer_CreatesContentAddressedDirectoryAndWritesArtifact(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("deterministic artifact bytes")
	expected := materializerHash(content)
	reader := &materializerReader{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}

	result, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID:        "asset-1",
		DriveFileID:    "drive-1",
		ExpectedSHA256: expected,
		Extension:      ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(scratch, "assets", expected, "source.mp4")
	if result.LocalPath != want {
		t.Fatalf("path = %q, want %q", result.LocalPath, want)
	}
	if result.SHA256 != expected {
		t.Fatalf("hash = %q, want %q", result.SHA256, expected)
	}
	if result.SizeBytes != int64(len(content)) {
		t.Fatalf("size = %d, want %d", result.SizeBytes, len(content))
	}
	if reader.calls != 1 {
		t.Fatalf("downloads = %d, want 1", reader.calls)
	}
	if _, err := os.Stat(filepath.Dir(want)); err != nil {
		t.Fatalf("CAS directory missing: %v", err)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("artifact content = %q, want %q", got, content)
	}
	if _, err := os.Stat(want + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file remains: %v", err)
	}
}

func TestCanonicalAssetMaterializer_CASHitAvoidsSecondWrite(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("cached artifact")
	expected := materializerHash(content)
	reader := &materializerReader{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	req := MaterializeRequest{AssetID: "asset-2", DriveFileID: "drive-2", ExpectedSHA256: expected, Extension: ".wav"}
	first, err := m.Materialize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Materialize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.FromCache {
		t.Fatal("second materialization should be a cache hit")
	}
	if first.LocalPath != second.LocalPath {
		t.Fatalf("paths differ: %q vs %q", first.LocalPath, second.LocalPath)
	}
	if reader.calls != 1 {
		t.Fatalf("downloads = %d, want 1", reader.calls)
	}
}

func TestCanonicalAssetMaterializer_ConcurrentProcessesDoNotSharePartFile(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("concurrent CAS artifact")
	expected := materializerHash(content)
	reader := &overlappingMaterializerReader{content: content, gate: make(chan struct{})}
	m1, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	req := MaterializeRequest{AssetID: "asset-concurrent", DriveFileID: "drive-concurrent", ExpectedSHA256: expected, Extension: ".mp4"}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, m := range []*CanonicalAssetMaterializer{m1, m2} {
		wg.Add(1)
		go func(m *CanonicalAssetMaterializer) {
			defer wg.Done()
			_, materializeErr := m.Materialize(context.Background(), req)
			errs <- materializeErr
		}(m)
	}
	wg.Wait()
	close(errs)
	for materializeErr := range errs {
		if materializeErr != nil {
			t.Fatal(materializeErr)
		}
	}

	final := filepath.Join(scratch, "assets", expected, "source.mp4")
	got, err := os.ReadFile(final)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("concurrent CAS artifact = %q, want %q", got, content)
	}
	parts, err := filepath.Glob(filepath.Join(filepath.Dir(final), ".source-*.part"))
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 0 {
		t.Fatalf("temporary CAS files remain: %v", parts)
	}
}

// TestCanonicalAssetMaterializer_UnknownHashThenKnownHashDownloadsOnce pins the
// 2026-12-07 ticket 02 regression: the audio analysis resolves a clip without a
// content address, then the clip materializer resolves the same drive_file_id
// with one. The second consumer must reuse the bytes the first downloaded
// instead of paying for a second download.
func TestCanonicalAssetMaterializer_UnknownHashThenKnownHashDownloadsOnce(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("one clip, two consumers")
	expected := materializerHash(content)
	reader := &materializerReader{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}

	first, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "clip-audio", DriveFileID: "drive-shared", Extension: ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	// An unverified download is still addressed by the bytes it produced.
	if first.SHA256 != expected {
		t.Fatalf("first hash = %q, want %q", first.SHA256, expected)
	}
	if want := filepath.Join(scratch, "assets", expected, "source.mp4"); first.LocalPath != want {
		t.Fatalf("first path = %q, want %q", first.LocalPath, want)
	}

	second, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "clip-render", DriveFileID: "drive-shared", ExpectedSHA256: expected, Extension: ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !second.FromCache {
		t.Fatalf("second materialization must be a cache hit, branch = %q", second.Branch)
	}
	if second.LocalPath != first.LocalPath {
		t.Fatalf("consumers resolved different files: %q vs %q", first.LocalPath, second.LocalPath)
	}
	if reader.calls != 1 {
		t.Fatalf("downloads = %d, want 1", reader.calls)
	}
}

// TestCanonicalAssetMaterializer_DriveIndexSurvivesProcessRestart pins the
// cross-run half of ticket 02: a fresh materializer over the same cache root
// resolves by drive_file_id alone, with no content address and no download.
func TestCanonicalAssetMaterializer_DriveIndexSurvivesProcessRestart(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("clip reused by the next run")
	expected := materializerHash(content)
	first := &materializerReader{content: content}
	m1, err := NewCanonicalAssetMaterializer(first, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m1.Materialize(context.Background(), MaterializeRequest{
		AssetID: "run-1", DriveFileID: "drive-restart", Extension: ".mp4",
	}); err != nil {
		t.Fatal(err)
	}

	second := &materializerReader{content: content}
	m2, err := NewCanonicalAssetMaterializer(second, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := m2.Materialize(context.Background(), MaterializeRequest{
		AssetID: "run-2", DriveFileID: "drive-restart", Extension: ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.FromCache || result.Branch != "drive_index_cache" {
		t.Fatalf("second run branch = %q fromCache = %v, want drive_index_cache", result.Branch, result.FromCache)
	}
	if result.SHA256 != expected {
		t.Fatalf("second run hash = %q, want %q", result.SHA256, expected)
	}
	if second.calls != 0 {
		t.Fatalf("second run downloads = %d, want 0", second.calls)
	}
}

// TestCanonicalAssetMaterializer_ExtensionMismatchStillHitsTheCache covers the
// other half of ticket 02: the two consumers can derive a different suffix for
// the same bytes (the audio reader from the Drive file name, the renderer from
// the media type). The digest identifies the bytes, so the second consumer must
// hit the cache instead of downloading the clip again.
func TestCanonicalAssetMaterializer_ExtensionMismatchStillHitsTheCache(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("clip with a filename extension disagreement")
	expected := materializerHash(content)
	reader := &materializerReader{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "clip-audio", DriveFileID: "drive-ext", Extension: ".mov",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "clip-render", DriveFileID: "drive-ext", ExpectedSHA256: expected, Extension: ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !second.FromCache {
		t.Fatalf("second consumer must reuse the bytes, branch = %q", second.Branch)
	}
	if second.LocalPath != first.LocalPath {
		t.Fatalf("second consumer resolved %q, want the cached %q", second.LocalPath, first.LocalPath)
	}
	if reader.calls != 1 {
		t.Fatalf("downloads = %d, want 1", reader.calls)
	}
}

func TestCanonicalAssetMaterializer_HashMismatchDoesNotPublishArtifact(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("wrong artifact")
	wrongExpected := materializerHash([]byte("different bytes"))
	reader := &materializerReader{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "asset-3", DriveFileID: "drive-3", ExpectedSHA256: wrongExpected, Extension: ".png",
	})
	if err == nil {
		t.Fatal("hash mismatch should fail")
	}
	var mismatch *HashMismatch
	if !errors.As(err, &mismatch) || mismatch.Expected != wrongExpected || mismatch.Actual != materializerHash(content) || mismatch.StableFailureCode() != "MEDIA_LOCATION_HASH_MISMATCH" {
		t.Fatalf("lost hash evidence: %v", err)
	}
	final := filepath.Join(scratch, "assets", wrongExpected, "source.png")
	if _, statErr := os.Stat(final); !os.IsNotExist(statErr) {
		t.Fatalf("mismatched artifact published: %v", statErr)
	}
	if _, statErr := os.Stat(final + ".part"); !os.IsNotExist(statErr) {
		t.Fatalf("part file remains: %v", statErr)
	}
}
