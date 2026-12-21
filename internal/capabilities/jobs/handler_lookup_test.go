package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// lookupStub embeds the canonical GetFull stub and adds the SG-46 finder
// port with in-memory maps.
type lookupStub struct {
	stubServiceForGetFull
	byIdem map[string]*job.Job
	byCorr map[string]*job.Job
}

func (s *lookupStub) FindByIdempotencyKey(_ context.Context, key string) (*job.Job, error) {
	return s.byIdem[key], nil
}

func (s *lookupStub) FindByCorrelationID(_ context.Context, id string) (*job.Job, error) {
	return s.byCorr[id], nil
}

func newLookupRouter(svc job.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewJobsHandler(svc, nil, zap.NewNop())
	r := gin.New()
	h.RegisterRoutes(r.Group("/api/jobs"))
	return r
}

func getLookup(t *testing.T, r *gin.Engine, path string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s: status=%d body=%q decode: %v", path, w.Code, w.Body.String(), err)
	}
	return w.Code, body
}

// TestLookupByIdempotencyKeyAndCorrelation pins SG-46 (Producer half): a
// watcher reconciles a lost submit by its stable key and receives the
// compact receipt; an unknown key is a JSON 404, never a bare
// route-missing page (the static segments must win over /:id).
func TestLookupByIdempotencyKeyAndCorrelation(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	found := &job.Job{
		ID: "job-lookup-1", Type: "script.generate", Status: job.StatusRunning,
		Progress: 85, CorrelationID: "corr-1", Project: "proj-1",
		CreatedAt: now, UpdatedAt: now,
	}
	stub := &lookupStub{
		byIdem: map[string]*job.Job{"villa-milano-v23-final-video-20261220": found},
		byCorr: map[string]*job.Job{"corr-1": found},
	}
	r := newLookupRouter(stub)

	code, body := getLookup(t, r, "/api/jobs/by-idempotency-key/villa-milano-v23-final-video-20261220")
	if code != http.StatusOK {
		t.Fatalf("by-idempotency-key = %d %+v, want 200", code, body)
	}
	// apiutil.OK wraps payloads; accept either the wrapped data map or a
	// flat body, but the job identity must be present and compact (no
	// events/payload keys).
	data, _ := body["data"].(map[string]any)
	if data == nil {
		data = body
	}
	if data["id"] != "job-lookup-1" || data["status"] != "RUNNING" {
		t.Fatalf("lookup receipt = %+v, want job-lookup-1 RUNNING", data)
	}
	if _, leaked := data["events"]; leaked {
		t.Fatalf("lookup receipt leaked events: %+v", data)
	}
	if _, leaked := data["payload"]; leaked {
		t.Fatalf("lookup receipt leaked payload: %+v", data)
	}

	code, body = getLookup(t, r, "/api/jobs/by-correlation/corr-1")
	if code != http.StatusOK {
		t.Fatalf("by-correlation = %d %+v, want 200", code, body)
	}

	for _, path := range []string{
		"/api/jobs/by-idempotency-key/does-not-exist",
		"/api/jobs/by-correlation/does-not-exist",
	} {
		code, _ = getLookup(t, r, path)
		if code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want JSON 404 (not route-missing)", path, code)
		}
	}
}

// TestLookupFailsClosedWhenServiceHasNoFinder: a service without the
// lookup port answers 503, never a silent empty 200.
func TestLookupFailsClosedWhenServiceHasNoFinder(t *testing.T) {
	r := newLookupRouter(&stubServiceForGetFull{})
	code, _ := getLookup(t, r, "/api/jobs/by-idempotency-key/anything")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("lookup without finder = %d, want 503", code)
	}
}
