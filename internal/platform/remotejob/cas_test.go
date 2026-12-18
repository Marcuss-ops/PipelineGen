package remotejob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestMissingBlobsAsksOnlyForMissing(t *testing.T) {
	var got []CASBlobRef
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/cas/missing" {
			http.NotFound(w, r)
			return
		}
		_ = r.Body.Close()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"missing":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`))
	}))
	defer server.Close()
	client := New(server.URL, "t")
	refs := []CASBlobRef{
		{SHA256: strings.Repeat("a", 64), SizeBytes: 10},
		{SHA256: strings.Repeat("b", 64), SizeBytes: 20},
	}
	_ = got
	missing, err := client.MissingBlobs(context.Background(), refs)
	if err != nil {
		t.Fatalf("MissingBlobs error = %v", err)
	}
	if len(missing) != 1 || missing[0] != strings.Repeat("a", 64) {
		t.Fatalf("missing = %v", missing)
	}
}

func TestPutBlobStreamsVerifiedBytes(t *testing.T) {
	data := []byte("fragment-bytes")
	digest := sha256.Sum256(data)
	sha := hex.EncodeToString(digest[:])

	var mu sync.Mutex
	var gotPath, gotType string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		gotPath = r.URL.Path
		gotType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client := New(server.URL, "t")

	if err := client.PutBlob(context.Background(), sha, int64(len(data)), bytes.NewReader(data)); err != nil {
		t.Fatalf("PutBlob error = %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotPath != "/api/v1/cas/blobs/"+sha {
		t.Fatalf("path = %q", gotPath)
	}
	if gotType != "application/octet-stream" {
		t.Fatalf("content-type = %q", gotType)
	}
	if !bytes.Equal(gotBody, data) {
		t.Fatalf("body = %q, want %q", gotBody, data)
	}
}

func TestPutBlobRefusesChecksumMismatchBeforeSending(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client := New(server.URL, "t")
	sha := strings.Repeat("a", 64)

	err := client.PutBlob(context.Background(), sha, 5, bytes.NewReader([]byte("wrong")))
	if !errors.Is(err, ErrCASChecksumMismatch) {
		t.Fatalf("PutBlob error = %v, want ErrCASChecksumMismatch", err)
	}
	if called {
		t.Fatal("a mismatched blob was sent to the Master")
	}
}

func TestCASUnsupportedLatchesOn404(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.NotFound(w, r)
	}))
	defer server.Close()
	client := New(server.URL, "t")

	if _, err := client.MissingBlobs(context.Background(), []CASBlobRef{{SHA256: strings.Repeat("a", 64), SizeBytes: 1}}); !errors.Is(err, ErrCASUnsupported) {
		t.Fatalf("first MissingBlobs error = %v, want ErrCASUnsupported", err)
	}
	if _, err := client.MissingBlobs(context.Background(), []CASBlobRef{{SHA256: strings.Repeat("b", 64), SizeBytes: 1}}); !errors.Is(err, ErrCASUnsupported) {
		t.Fatalf("latched MissingBlobs error = %v, want ErrCASUnsupported", err)
	}
	if calls != 1 {
		t.Fatalf("HTTP calls = %d, want the unsupported probe attempted once", calls)
	}
}
