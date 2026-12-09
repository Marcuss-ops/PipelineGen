package finaljob

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// availabilityProbeServer answers HEAD for every object, records how many
// probes overlap, and can refuse specific content addresses.
type availabilityProbeServer struct {
	server   *httptest.Server
	missing  map[string]bool
	heads    atomic.Int32
	inFlight atomic.Int32
	maxSeen  atomic.Int32
	mu       sync.Mutex
}

func newAvailabilityProbeServer(t *testing.T, missing ...string) *availabilityProbeServer {
	t.Helper()
	probe := &availabilityProbeServer{missing: make(map[string]bool, len(missing))}
	for _, sha := range missing {
		probe.missing[sha] = true
	}
	probe.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("method = %s, want HEAD", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		current := probe.inFlight.Add(1)
		defer probe.inFlight.Add(-1)
		probe.mu.Lock()
		if current > probe.maxSeen.Load() {
			probe.maxSeen.Store(current)
		}
		probe.mu.Unlock()

		probe.heads.Add(1)
		// Hold the probe long enough for a concurrent window to overlap.
		time.Sleep(3 * time.Millisecond)
		sha := strings.TrimPrefix(r.URL.Path, "/objects/")
		if probe.missing[sha] {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", "10")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(probe.server.Close)
	t.Setenv("RENDERINGGEN_STORE_URL", probe.server.URL)
	t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example")
	return probe
}

func availabilitySHA(index int) string {
	return fmt.Sprintf("%064x", index)
}

func TestVerifyFinalJobRuntimeAssetAvailabilityIsBounded(t *testing.T) {
	probe := newAvailabilityProbeServer(t)

	const unique = 40
	assets := make([]kerneljob.RuntimeAssetV1, 0, unique+3)
	for index := 0; index < unique; index++ {
		assets = append(assets, kerneljob.RuntimeAssetV1{
			AssetID: fmt.Sprintf("clip-%d", index), Role: "clip",
			SHA256: availabilitySHA(index), SizeBytes: 10,
		})
	}
	// One duplicate content address and one stock asset add no probe.
	assets = append(assets,
		kerneljob.RuntimeAssetV1{AssetID: "clip-0-alias", Role: "clip", SHA256: availabilitySHA(0), SizeBytes: 10},
		kerneljob.RuntimeAssetV1{AssetID: "stock", Role: "stock", SHA256: availabilitySHA(999), SizeBytes: 20},
	)

	if err := VerifyFinalJobRuntimeAssetAvailability(context.Background(), assets); err != nil {
		t.Fatalf("VerifyFinalJobRuntimeAssetAvailability: %v", err)
	}
	if got := probe.heads.Load(); got != unique {
		t.Fatalf("HEADs = %d, want %d (deduplicated SHA, stock skipped)", got, unique)
	}
	if got := probe.maxSeen.Load(); got > finalJobAvailabilityCheckConcurrency {
		t.Fatalf("max concurrent probes = %d, want <= %d", got, finalJobAvailabilityCheckConcurrency)
	} else if got < 2 {
		t.Fatalf("max concurrent probes = %d, want the probes to overlap", got)
	}
}

// Two missing objects must report the FIRST one in input order on every run:
// the completion order of the HEADs must not decide which asset the operator
// is told to restore.
func TestVerifyFinalJobRuntimeAssetAvailabilityReportsTheFirstMissingInInputOrder(t *testing.T) {
	first := availabilitySHA(1)
	second := availabilitySHA(2)
	probe := newAvailabilityProbeServer(t, first, second)

	assets := []kerneljob.RuntimeAssetV1{
		{AssetID: "first-in-plan", Role: "clip", SHA256: first, SizeBytes: 10},
		{AssetID: "second-in-plan", Role: "clip", SHA256: second, SizeBytes: 10},
	}
	for attempt := 0; attempt < 20; attempt++ {
		err := VerifyFinalJobRuntimeAssetAvailability(context.Background(), assets)
		if err == nil {
			t.Fatal("two missing objects were reported as available")
		}
		if !strings.Contains(err.Error(), `"first-in-plan"`) {
			t.Fatalf("attempt %d reported %v, want the first asset in plan order", attempt, err)
		}
	}
	if got := probe.heads.Load(); got != 40 {
		t.Fatalf("HEADs = %d, want 2 per attempt", got)
	}
}
