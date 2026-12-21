package finaljob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverFinalJobRenderedClipObjectDownloadsVerifiedBytes(t *testing.T) {
	original := []byte("certified original variant bytes")
	sum := sha256.Sum256(original)
	sha := hex.EncodeToString(sum[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/objects/"+sha {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(original)
	}))
	t.Cleanup(server.Close)
	t.Setenv("RENDERINGGEN_STORE_URL", server.URL)

	shared := filepath.Join(t.TempDir(), "shared.it.mp4")
	wrong := []byte("different window variant bytes")
	if err := os.WriteFile(shared, wrong, 0o600); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := recoverFinalJobRenderedClipObject(context.Background(), sha, int64(len(original)))
	if err != nil {
		t.Fatalf("recover object: %v", err)
	}
	defer cleanup()
	if path == shared {
		t.Fatal("recovery overwrote the shared legacy path")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("recovered bytes = %q, want certified original", got)
	}
	kept, err := os.ReadFile(shared)
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != string(wrong) {
		t.Fatalf("shared path changed to %q", kept)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("recovery temp file still exists: %v", err)
	}
}

func TestRecoverFinalJobRenderedClipObjectRejectsMissingOrDifferentBytes(t *testing.T) {
	sha := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/objects/" + sha:
			w.WriteHeader(http.StatusNotFound)
		case "/objects/" + strings.Repeat("b", 64):
			_, _ = w.Write([]byte("wrong bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("RENDERINGGEN_STORE_URL", server.URL)

	if _, _, err := recoverFinalJobRenderedClipObject(context.Background(), sha, 10); err == nil {
		t.Fatal("missing object was accepted")
	}
	if _, _, err := recoverFinalJobRenderedClipObject(context.Background(), strings.Repeat("b", 64), 11); err == nil {
		t.Fatal("object with wrong digest/size was accepted")
	}
}
