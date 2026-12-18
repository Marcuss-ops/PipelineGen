package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// Ticket 03 Producer-side: the batch offers HTTPS-sourced items to the Master
// CAS, pushes only the missing ones, and still sends the worker prewarm.
func TestPrewarmBatcherPushesMissingBlobsToCAS(t *testing.T) {
	payload := []byte("fragment-bytes-for-cas")
	digest := sha256.Sum256(payload)
	sha := hex.EncodeToString(digest[:])

	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer source.Close()

	var mu sync.Mutex
	var missingAsked []remotejob.CASBlobRef
	var putPaths []string
	prewarmSeen := make(chan struct{}, 1)
	master := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/cas/missing":
			var body struct {
				Items []remotejob.CASBlobRef `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			missingAsked = body.Items
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"missing":["` + sha + `"]}`))
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v1/cas/blobs/"):
			mu.Lock()
			putPaths = append(putPaths, r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/assets/prewarm":
			select {
			case prewarmSeen <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"ok":true,"queued_assets":1,"mode":"cache_only"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer master.Close()

	client := remotejob.New(master.URL, "token")
	client.HTTP = master.Client()
	batcher := newFinalJobPrewarmBatcher(client, "run-cas", "worker-57", 0, nil)
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256: sha, SourceURI: source.URL + "/fragment.mp4", SizeBytes: int64(len(payload)), Kind: "video",
	})
	batcher.flush(context.Background())

	select {
	case <-prewarmSeen:
	case <-time.After(3 * time.Second):
		t.Fatal("worker prewarm was not sent")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(missingAsked) != 1 || missingAsked[0].SHA256 != sha || missingAsked[0].SizeBytes != int64(len(payload)) {
		t.Fatalf("missing-check body = %+v", missingAsked)
	}
	if len(putPaths) != 1 || putPaths[0] != "/api/v1/cas/blobs/"+sha {
		t.Fatalf("put paths = %v", putPaths)
	}
}

// A Master without the CAS endpoints must not break the prewarm: the batcher
// degrades silently and the worker prewarm still goes out.
func TestPrewarmBatcherSurvivesCASUnsupported(t *testing.T) {
	payload := []byte("fragment")
	digest := sha256.Sum256(payload)
	sha := hex.EncodeToString(digest[:])
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer source.Close()

	prewarmSeen := make(chan struct{}, 1)
	master := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/assets/prewarm" {
			select {
			case prewarmSeen <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"ok":true,"queued_assets":1,"mode":"cache_only"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer master.Close()

	client := remotejob.New(master.URL, "token")
	client.HTTP = master.Client()
	batcher := newFinalJobPrewarmBatcher(client, "run-404", "worker-57", 0, nil)
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256: sha, SourceURI: source.URL + "/fragment.mp4", SizeBytes: int64(len(payload)), Kind: "video",
	})
	batcher.flush(context.Background())

	select {
	case <-prewarmSeen:
	case <-time.After(3 * time.Second):
		t.Fatal("worker prewarm was not sent after CAS 404")
	}
}
