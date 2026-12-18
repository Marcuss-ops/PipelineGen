package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCancelJobUsesTheM2MCancelRoute(t *testing.T) {
	// The Master's canonical M2M surface mounts POST /api/v1/jobs/:id/cancel
	// (scope jobs.cancel, ownership-checked). The historical DELETE on the job
	// resource has no route there, so every producer cancel bounced off a 404
	// while the Master marked nothing — the propagation gap VeloxEditiingg #46
	// records. The client must speak the canonical route first.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/jobs/job_1/cancel" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Fatalf("authorization = %q", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"job_id":"job_1","status":"CANCELLED"}`))
	}))
	defer srv.Close()

	if err := New(srv.URL, "tok").Cancel(context.Background(), "job_1"); err != nil {
		t.Fatalf("cancel accepted: %v", err)
	}
}

func TestCancelJobMapsTerminalConflict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/jobs/job_1/cancel" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"job_not_cancellable"}`))
	}))
	defer srv.Close()

	err := New(srv.URL, "tok").Cancel(context.Background(), "job_1")
	if !errors.Is(err, ErrJobNotCancellable) {
		t.Fatalf("cancel conflict = %v, want ErrJobNotCancellable", err)
	}
}

func TestCancelJobFallsBackToLegacyDeleteWhenRouteMissing(t *testing.T) {
	// Cross-release fallback, owner: VeloxEditiingg #46, removal when every
	// Master runs a build with the M2M cancel route (the route already exists
	// on main): a Master older than the route answers 404/405 on POST cancel,
	// and the historical DELETE on the resource stays the only cancel surface.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/jobs/job_1/cancel" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/jobs/job_1" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := New(srv.URL, "tok").Cancel(context.Background(), "job_1"); err != nil {
		t.Fatalf("legacy delete fallback: %v", err)
	}
}

func TestCancelJobAcceptsNoContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/jobs/job_2/cancel" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := New(srv.URL, "tok").Cancel(context.Background(), "job_2"); err != nil {
		t.Fatalf("cancel accepted: %v", err)
	}
}
