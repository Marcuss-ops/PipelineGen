package script

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestPrewarmPolicyMissingSuppressesEquivalentBatchesUntilCapabilityRecheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad_request","reason":"source policy is not configured","code":"source_uri_rejected","index":0}`))
	}))
	defer server.Close()
	batcher := newFinalJobPrewarmBatcher(remotejob.New(server.URL, "token"), "run-1", "worker-1", 0, nil)
	batcher.offer(context.Background(), remotejob.AssetPrewarmItem{
		SHA256: strings.Repeat("a", 64), SizeBytes: 10, DriveFileID: "drive-1", Kind: "video",
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		batcher.mu.Lock()
		suppressed := batcher.policySuppressed
		batcher.mu.Unlock()
		if suppressed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	batcher.mu.Lock()
	suppressed := batcher.policySuppressed
	batcher.mu.Unlock()
	if !suppressed {
		t.Fatal("missing source policy must suppress equivalent batches")
	}
	batcher.ClearPolicySuppression()
	batcher.mu.Lock()
	suppressed = batcher.policySuppressed
	batcher.mu.Unlock()
	if suppressed {
		t.Fatal("a positive capability check must re-open the speculative path")
	}
}
