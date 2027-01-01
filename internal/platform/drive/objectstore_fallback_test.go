package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeObjectSource stands in for the content-addressed store: it answers one
// address with fixed bytes and counts the calls so a test can prove the
// fallback ran (or did not).
type fakeObjectSource struct {
	content []byte
	err     error
	calls   int
	lastSHA string
}

func (f *fakeObjectSource) DownloadObject(_ context.Context, sha256 string) (io.ReadCloser, int64, error) {
	f.calls++
	f.lastSHA = sha256
	if f.err != nil {
		return nil, 0, f.err
	}
	return io.NopCloser(strings.NewReader(string(f.content))), int64(len(f.content)), nil
}

// TestCanonicalAssetMaterializer_ObjectStoreFallbackWithoutDriveSource pins the
// 2026-12-08 regression: a rendered asset (cliprender_*) has no local copy and
// no Drive original, only a SHA-256. The materializer must fetch it from the
// store and cache it under the same content address the Drive path uses, so a
// sequence joins its sibling renders without a manual local_path.
func TestCanonicalAssetMaterializer_ObjectStoreFallbackWithoutDriveSource(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("rendered clip bytes")
	expected := materializerHash(content)
	reader := &materializerReader{content: []byte("drive must not be used")}
	objects := &fakeObjectSource{content: content}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.WithObjectStore(objects)

	req := MaterializeRequest{AssetID: "cliprender_abc123", ExpectedSHA256: expected, Extension: ".mp4"}
	result, err := m.Materialize(context.Background(), req)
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
	if result.Branch != "objectstore_download" {
		t.Fatalf("branch = %q, want objectstore_download", result.Branch)
	}
	if reader.calls != 0 {
		t.Fatalf("Drive downloads = %d, want 0", reader.calls)
	}
	if objects.calls != 1 || objects.lastSHA != expected {
		t.Fatalf("object store calls = %d (sha %q), want 1 (%q)", objects.calls, objects.lastSHA, expected)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatalf("artifact content = %q, want %q", got, content)
	}

	// The bytes are now in the shared CAS: a second sequence must not hit the
	// store again.
	second, err := m.Materialize(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !second.FromCache {
		t.Fatalf("second materialization must be a cache hit, branch = %q", second.Branch)
	}
	if objects.calls != 1 {
		t.Fatalf("object store calls after cache hit = %d, want 1", objects.calls)
	}
}

func TestCanonicalAssetMaterializer_ObjectStoreHashMismatchFailsClosed(t *testing.T) {
	scratch := t.TempDir()
	expected := materializerHash([]byte("expected bytes"))
	objects := &fakeObjectSource{content: []byte("different bytes")}
	m, err := NewCanonicalAssetMaterializer(&materializerReader{}, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.WithObjectStore(objects)

	_, err = m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "cliprender_bad", ExpectedSHA256: expected, Extension: ".mp4",
	})
	if err == nil {
		t.Fatal("hash mismatch should fail")
	}
	final := filepath.Join(scratch, "assets", expected, "source.mp4")
	if _, statErr := os.Stat(final); !os.IsNotExist(statErr) {
		t.Fatalf("mismatched artifact published: %v", statErr)
	}
	parts, globErr := filepath.Glob(filepath.Join(filepath.Dir(final), ".source-*.part"))
	if globErr != nil {
		t.Fatal(globErr)
	}
	if len(parts) != 0 {
		t.Fatalf("temporary files remain: %v", parts)
	}
}

// TestCanonicalAssetMaterializer_DriveSourceWinsOverObjectStore keeps the
// fallback a FALLBACK: a Drive-backed asset is still fetched from Drive, never
// from a store that happens to hold a copy.
func TestCanonicalAssetMaterializer_DriveSourceWinsOverObjectStore(t *testing.T) {
	scratch := t.TempDir()
	content := []byte("drive bytes")
	expected := materializerHash(content)
	reader := &materializerReader{content: content}
	objects := &fakeObjectSource{content: []byte("store bytes")}
	m, err := NewCanonicalAssetMaterializer(reader, scratch, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.WithObjectStore(objects)

	result, err := m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "clip-drive", DriveFileID: "drive-1", ExpectedSHA256: expected, Extension: ".mp4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.FromCache || result.OriginTag() != "download" {
		t.Fatalf("branch = %q fromCache = %v, want a Drive download", result.Branch, result.FromCache)
	}
	if reader.calls != 1 {
		t.Fatalf("Drive downloads = %d, want 1", reader.calls)
	}
	if objects.calls != 0 {
		t.Fatalf("object store calls = %d, want 0", objects.calls)
	}
	got, readErr := os.ReadFile(result.LocalPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != string(content) {
		t.Fatalf("artifact content = %q, want the Drive bytes %q", got, content)
	}
}

func TestCanonicalAssetMaterializer_ObjectStoreMissIsTyped(t *testing.T) {
	expected := materializerHash([]byte("missing"))
	objects := &fakeObjectSource{err: fmt.Errorf("object %s: %w", expected, ErrObjectNotFound)}
	m, err := NewCanonicalAssetMaterializer(&materializerReader{}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.WithObjectStore(objects)

	_, err = m.Materialize(context.Background(), MaterializeRequest{
		AssetID: "cliprender_missing", ExpectedSHA256: expected, Extension: ".mp4",
	})
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("error = %v, want ErrObjectNotFound", err)
	}
}

func TestHTTPObjectStoreSource_DownloadsByContentAddress(t *testing.T) {
	payload := []byte("object store bytes")
	sha := materializerHash(payload)
	var gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	src, err := NewHTTPObjectStoreSource(server.URL+"/", "store-token")
	if err != nil {
		t.Fatal(err)
	}
	rc, size, err := src.DownloadObject(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/objects/"+sha {
		t.Fatalf("path = %q, want %q", gotPath, "/objects/"+sha)
	}
	if gotAuth != "Bearer store-token" {
		t.Fatalf("authorization = %q, want Bearer token", gotAuth)
	}
	if size != int64(len(payload)) {
		t.Fatalf("size = %d, want %d", size, len(payload))
	}
	if string(body) != string(payload) {
		t.Fatalf("body = %q, want %q", body, payload)
	}
}

func TestHTTPObjectStoreSource_NotFoundIsTyped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	src, err := NewHTTPObjectStoreSource(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = src.DownloadObject(context.Background(), strings.Repeat("a", 64))
	if !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("error = %v, want ErrObjectNotFound", err)
	}
}

func TestNewHTTPObjectStoreSource_RejectsInvalidBaseURL(t *testing.T) {
	for _, raw := range []string{"", "not-a-url", "ftp://store.example", "://bad"} {
		if _, err := NewHTTPObjectStoreSource(raw, ""); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}

func TestHTTPObjectStoreSource_RejectsNonContentAddress(t *testing.T) {
	src, err := NewHTTPObjectStoreSource("https://store.example", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := src.DownloadObject(context.Background(), "cliprender_2179d79e"); err == nil {
		t.Fatal("a non sha256 address must be rejected before any HTTP call")
	}
}

func TestDriveMismatchOnlyAcceptsVerifiedReplacement(t *testing.T) {
	for _, valid := range []bool{true, false} {
		content := []byte("canonical")
		objects := &fakeObjectSource{content: content}
		if !valid {
			objects.content = []byte("also wrong")
		}
		m, err := NewCanonicalAssetMaterializer(&materializerReader{content: []byte("wrong revision")}, t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m.WithObjectStore(objects)
		req := MaterializeRequest{AssetID: "clip", DriveFileID: "drive", ExpectedSHA256: materializerHash(content), Extension: ".mp4"}
		got, err := m.Materialize(context.Background(), req)
		if objects.calls != 1 || objects.lastSHA != req.ExpectedSHA256 {
			t.Fatal("wrong alternate address")
		}
		if !valid {
			var mismatch *HashMismatch
			if got != nil || !errors.As(err, &mismatch) {
				t.Fatal("accepted bad replacement")
			}
			continue
		}
		if err != nil || got.SHA256 != req.ExpectedSHA256 {
			t.Fatalf("bad recovery: %v", err)
		}
		cached, err := m.Materialize(context.Background(), req)
		if err != nil || !cached.FromCache || objects.calls != 1 {
			t.Fatal("verified replacement not reused")
		}
	}
}
