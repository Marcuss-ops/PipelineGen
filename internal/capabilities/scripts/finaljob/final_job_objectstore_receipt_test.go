package finaljob

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func receiptTestFile(t *testing.T, body []byte) (string, string, int64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fragment.mp4")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sha, size, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, sha, size
}

func receiptJSON(sha string, size int64) string {
	return fmt.Sprintf(`{"version":"objectstore.receipt.v1","sha256":%q,"size_bytes":%d,"committed_at":"2026-12-11T10:00:00Z","store_id":"test-store"}`, sha, size)
}

// TestPublishFinalJobVerifiedObjectSkipsPostPutHeadOnReceipt pins the saving:
// the pre-PUT HEAD is advisory and stays, but a valid receipt from the store is
// the authoritative acknowledgement, so the post-PUT HEAD disappears.
func TestPublishFinalJobVerifiedObjectSkipsPostPutHeadOnReceipt(t *testing.T) {
	path, sha, size := receiptTestFile(t, []byte("fragment bytes"))
	var heads, puts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			heads.Add(1)
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			puts.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, receiptJSON(sha, size))
		default:
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer ts.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", ts.URL)

	if err := publishFinalJobVerifiedObject(context.Background(), path, sha, size); err != nil {
		t.Fatalf("publishFinalJobVerifiedObject: %v", err)
	}
	if got := heads.Load(); got != 1 {
		t.Fatalf("HEAD count = %d, want 1 (pre-PUT only)", got)
	}
	if got := puts.Load(); got != 1 {
		t.Fatalf("PUT count = %d, want 1", got)
	}
}

// TestPublishFinalJobVerifiedObjectFallsBackToPostPutHeadWithoutReceipt keeps
// the client compatible with a store that predates the receipt.
func TestPublishFinalJobVerifiedObjectFallsBackToPostPutHeadWithoutReceipt(t *testing.T) {
	path, sha, size := receiptTestFile(t, []byte("legacy fragment bytes"))
	var heads, puts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			if heads.Add(1) == 1 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			puts.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer ts.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", ts.URL)

	if err := publishFinalJobVerifiedObject(context.Background(), path, sha, size); err != nil {
		t.Fatalf("publishFinalJobVerifiedObject: %v", err)
	}
	if got := heads.Load(); got != 2 {
		t.Fatalf("HEAD count = %d, want 2 (pre-PUT + legacy post-PUT)", got)
	}
	if got := puts.Load(); got != 1 {
		t.Fatalf("PUT count = %d, want 1", got)
	}
}

// TestPublishFinalJobVerifiedObjectRejectsMismatchedReceipt fails closed when
// the store acknowledges different facts than the bytes the Producer sent.
func TestPublishFinalJobVerifiedObjectRejectsMismatchedReceipt(t *testing.T) {
	path, sha, size := receiptTestFile(t, []byte("mismatch fragment bytes"))
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, receiptJSON(sha, size+1))
		}
	}))
	defer ts.Close()
	t.Setenv("RENDERINGGEN_STORE_URL", ts.URL)

	err := publishFinalJobVerifiedObject(context.Background(), path, sha, size)
	if err == nil || !strings.Contains(err.Error(), "receipt") {
		t.Fatalf("publish with mismatched receipt error = %v, want receipt mismatch", err)
	}
}
