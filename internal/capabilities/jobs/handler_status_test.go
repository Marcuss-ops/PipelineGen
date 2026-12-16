package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// statusStub embeds the existing job.Service stub and adds the lightweight
// StatusReader port. getCalls proves the status endpoint never takes the
// full /full read path (payload/result/events hydrated).
type statusStub struct {
	stubServiceForGetFull
	mu             sync.Mutex
	view           job.JobStatusView
	getStatusCalls int
	getCalls       int
}

func (s *statusStub) GetStatus(_ context.Context, _ string) (*job.JobStatusView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getStatusCalls++
	view := s.view
	return &view, nil
}

func (s *statusStub) Get(ctx context.Context, id string) (*job.Job, error) {
	s.mu.Lock()
	s.getCalls++
	s.mu.Unlock()
	return s.stubServiceForGetFull.Get(ctx, id)
}

func (s *statusStub) setView(view job.JobStatusView) {
	s.mu.Lock()
	s.view = view
	s.mu.Unlock()
}

func newStatusRouter(stub *statusStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewJobsHandler(stub, nil, zap.NewNop())
	r := gin.New()
	r.GET("/api/jobs/:id/status", h.GetStatus)
	return r
}

func TestGetStatusReturnsLightProjectionWithoutFullRead(t *testing.T) {
	stub := &statusStub{view: job.JobStatusView{
		ID: "job-1", Type: "script.generate", Status: job.StatusRunning,
		Progress: 42, RetryCount: 1, MaxRetries: 3, Revision: 7,
		UpdatedAt: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC),
	}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/job-1/status", nil)
	newStatusRouter(stub).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("ETag"); got != `"rev-7"` {
		t.Fatalf("ETag = %q, want %q", got, `"rev-7"`)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode status JSON: %v", err)
	}
	for _, forbidden := range []string{"payload", "result", "events", "stages", "timing"} {
		if _, ok := body[forbidden]; ok {
			t.Fatalf("status projection must not carry %q: %s", forbidden, rec.Body.String())
		}
	}
	if body["revision"].(float64) != 7 {
		t.Fatalf("revision = %v, want 7", body["revision"])
	}
	if stub.getCalls != 0 {
		t.Fatalf("GetStatus took the full Get path (%d calls)", stub.getCalls)
	}
	if stub.getStatusCalls != 1 {
		t.Fatalf("GetStatus calls = %d, want 1", stub.getStatusCalls)
	}
}

func TestGetStatusLongPollWakesOnNotify(t *testing.T) {
	id := "job-longpoll-test-1"
	stub := &statusStub{view: job.JobStatusView{
		ID: id, Type: "script.generate", Status: job.StatusRunning,
		Progress: 42, Revision: 7, UpdatedAt: time.Now().UTC(),
	}}
	started := time.Now()
	go func() {
		time.Sleep(30 * time.Millisecond)
		stub.setView(job.JobStatusView{
			ID: id, Type: "script.generate", Status: job.StatusRunning,
			Progress: 43, Revision: 8, UpdatedAt: time.Now().UTC(),
		})
		job.NotifyJobChanged(id)
	}()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/"+id+"/status?wait=5s&since_revision=7", nil)
	newStatusRouter(stub).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("long-poll took %s, want wake on Notify (<50ms + scheduling slack)", elapsed)
	}
	var view job.JobStatusView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode status JSON: %v", err)
	}
	if view.Revision != 8 {
		t.Fatalf("revision = %d, want 8", view.Revision)
	}
}

func TestGetStatusLongPollTimeoutUnchangedReturnsSameRevision(t *testing.T) {
	id := "job-longpoll-test-2"
	stub := &statusStub{view: job.JobStatusView{
		ID: id, Type: "script.generate", Status: job.StatusRunning,
		Progress: 42, Revision: 7, UpdatedAt: time.Now().UTC(),
	}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/"+id+"/status?wait=1s&since_revision=7", nil)
	newStatusRouter(stub).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (JSON body with unchanged revision): %s", rec.Code, rec.Body.String())
	}
	var view job.JobStatusView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode status JSON: %v", err)
	}
	if view.Revision != 7 {
		t.Fatalf("revision = %d, want 7", view.Revision)
	}
}

func TestGetStatusLongPollReturnsImmediatelyForTerminalJob(t *testing.T) {
	id := "job-longpoll-test-3"
	stub := &statusStub{view: job.JobStatusView{
		ID: id, Type: "script.generate", Status: job.StatusFailed,
		Revision: 7, UpdatedAt: time.Now().UTC(),
	}}
	started := time.Now()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/"+id+"/status?wait=5s&since_revision=7", nil)
	newStatusRouter(stub).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("terminal job long-poll waited %s, want immediate", elapsed)
	}
}

func TestGetStatusLongPollReleasesWaiterOnClientCancel(t *testing.T) {
	id := "job-longpoll-test-4"
	stub := &statusStub{view: job.JobStatusView{
		ID: id, Type: "script.generate", Status: job.StatusRunning,
		Progress: 42, Revision: 7, UpdatedAt: time.Now().UTC(),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/"+id+"/status?wait=30s&since_revision=7", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		newStatusRouter(stub).ServeHTTP(rec, req)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("long-poll handler did not return after client cancel")
	}
}
