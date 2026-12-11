package script

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestPrewarmBatcherDeduplicatesAndFlushes(t *testing.T) {
	requests := make(chan remotejob.AssetPrewarmRequest, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/assets/prewarm" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var request remotejob.AssetPrewarmRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode prewarm request: %v", err)
		}
		requests <- request
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true,"queued_assets":0,"mode":"cache_only"}`))
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-57", 0, nil)
	item := remotejob.AssetPrewarmItem{
		SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DriveFileID: "drive-1", SizeBytes: 10, Kind: "video",
	}
	batcher.offer(context.Background(), item)
	batcher.offer(context.Background(), item)
	batcher.flush(context.Background())

	select {
	case request := <-requests:
		if request.RequestID != "run-1-prewarm-1" || request.WorkerID != "worker-57" {
			t.Fatalf("request identity = %+v", request)
		}
		if len(request.Assets) != 1 {
			t.Fatalf("deduplicated assets = %d, want 1", len(request.Assets))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("prewarm batch was not sent")
	}
}

func TestPrewarmBatcherRefreshesAConflictOnce(t *testing.T) {
	const staleSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const freshSHA = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	var mu sync.Mutex
	var requests []remotejob.AssetPrewarmRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request remotejob.AssetPrewarmRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode prewarm request: %v", err)
		}
		mu.Lock()
		requests = append(requests, request)
		count := len(requests)
		mu.Unlock()
		if count == 1 {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"ok":false,"error":"Drive source content does not match the submitted plan"}`))
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true,"queued_assets":1,"mode":"cache_only"}`))
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-57", 0,
		func(_ context.Context, sent []remotejob.AssetPrewarmItem) map[string]remotejob.AssetPrewarmItem {
			refreshed := make(map[string]remotejob.AssetPrewarmItem, len(sent))
			for _, item := range sent {
				item.SHA256 = freshSHA
				item.SizeBytes = 2048
				refreshed[staleSHA] = item
			}
			return refreshed
		})
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256: staleSHA, DriveFileID: "drive-1", SizeBytes: 1024, Kind: "video",
	})
	batcher.flush(context.Background())

	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		count := len(requests)
		mu.Unlock()
		if count >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("prewarm requests = %d, want 2 (conflict + refreshed resend)", len(requests))
	}
	if got := requests[0].Assets[0]; got.SHA256 != staleSHA || got.SizeBytes != 1024 {
		t.Fatalf("first request identity = %+v", got)
	}
	if requests[1].RequestID != "run-1-prewarm-1-refresh" {
		t.Fatalf("refresh request id = %q", requests[1].RequestID)
	}
	if got := requests[1].Assets[0]; got.SHA256 != freshSHA || got.SizeBytes != 2048 {
		t.Fatalf("refreshed identity = %+v", got)
	}
}

func TestPrewarmBatcherDoesNotReplayAnUnchangedConflict(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"ok":false,"error":"Drive source content does not match the submitted plan"}`))
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-57", 0,
		func(context.Context, []remotejob.AssetPrewarmItem) map[string]remotejob.AssetPrewarmItem {
			return nil
		})
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DriveFileID: "drive-1", SizeBytes: 1024, Kind: "video",
	})
	batcher.flush(context.Background())
	time.Sleep(300 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("prewarm requests = %d, want 1 (the stale identity must not be replayed)", got)
	}
}

// Ticket asset-semantic-hardening/05: the batcher used to launch one HTTP
// goroutine per full batch, so a render burst could put 13 requests on the
// Master at once. The shared ceiling keeps the speculative path at two.
func TestPrewarmBatcherCapsSharedInFlightRequests(t *testing.T) {
	var inFlight, maxInFlight, calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		current := inFlight.Add(1)
		for {
			observed := maxInFlight.Load()
			if current <= observed || maxInFlight.CompareAndSwap(observed, current) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		inFlight.Add(-1)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true,"queued_assets":1,"mode":"cache_only"}`))
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-57", 0, nil)
	for i := 0; i < 6; i++ {
		batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
			SHA256:      fmt.Sprintf("%064x", i+1),
			DriveFileID: fmt.Sprintf("drive-%d", i+1),
			SizeBytes:   10,
			Kind:        "video",
		})
		batcher.flush(context.Background())
	}
	deadline := time.Now().Add(3 * time.Second)
	for calls.Load() < 6 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := calls.Load(); got != 6 {
		t.Fatalf("prewarm calls = %d, want 6", got)
	}
	if got := maxInFlight.Load(); got > finalJobPrewarmMaxInFlight {
		t.Fatalf("max concurrent prewarm requests = %d, want <= %d", got, finalJobPrewarmMaxInFlight)
	}
}

// A 429 must be retried after Retry-After and must not disable the whole
// speculative path for the run.
func TestPrewarmBatcherRetries429WithoutDisabling(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"ok":false,"error":"too many requests"}`))
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true,"queued_assets":1,"mode":"cache_only"}`))
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-57", 0, nil)
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DriveFileID: "drive-1", SizeBytes: 10, Kind: "video",
	})
	batcher.flush(context.Background())

	deadline := time.Now().Add(4 * time.Second)
	for calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("prewarm calls = %d, want 2 (429 + retry)", got)
	}
	batcher.mu.Lock()
	defer batcher.mu.Unlock()
	if batcher.disabled {
		t.Fatal("a 429 burst must not disable prewarm for the run")
	}
	if batcher.failures != 0 {
		t.Fatalf("failure counter = %d, want 0 after a successful retry", batcher.failures)
	}
}

func TestPrewarmBatcherDoesNotSendWithoutWorker(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "", 0, nil)
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DriveFileID: "drive-1", SizeBytes: 10, Kind: "video",
	})
	batcher.flush(context.Background())
	time.Sleep(100 * time.Millisecond)
	if called {
		t.Fatal("prewarm without an explicit worker reached the Master")
	}
}
