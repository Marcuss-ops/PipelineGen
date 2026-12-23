package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCheckFinalJobRoutesRefusesMissingPREPARE pins the 2026-12-23 incident:
// the Master advertised the capability inventory from one process while a
// different binary (without /api/v1/jobs/pre) answered the requests. Every
// route the final-job handoff calls must be probed side-effect free before
// submit.
func TestCheckFinalJobRoutesRefusesMissingPREPARE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodOptions {
			t.Errorf("route probe must not create a job, got %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Path == "/api/v1/jobs/pre" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := New(server.URL, "token").CheckFinalJobRoutes(context.Background())
	if err == nil {
		t.Fatal("a Master without PREPARE must be refused before submit")
	}
	var capability *CapabilityUnavailableError
	if !errors.As(err, &capability) || capability.Code != "final_job_route_missing" {
		t.Fatalf("error = %v, want typed final_job_route_missing", err)
	}
	if capability.IsRetryable() {
		t.Fatal("a missing route is deterministic, not retryable")
	}
}

func TestCheckFinalJobRoutesRefusesMissingPrewarm(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/assets/prewarm" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := New(server.URL, "token").CheckFinalJobRoutes(context.Background())
	var capability *CapabilityUnavailableError
	if !errors.As(err, &capability) || capability.Code != "final_job_route_missing" || !strings.Contains(capability.Message, "/api/v1/assets/prewarm") {
		t.Fatalf("error = %v, want final_job_route_missing naming prewarm", err)
	}
}

func TestCheckFinalJobRoutesAcceptsMountedRoutesAnd405(t *testing.T) {
	var probed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probed = append(probed, r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if strings.HasSuffix(r.URL.Path, "/finalize") {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	if err := New(server.URL, "token").CheckFinalJobRoutes(context.Background()); err != nil {
		t.Fatalf("mounted routes must pass: %v", err)
	}
	if len(probed) != 3 {
		t.Fatalf("probed %d paths, want PREPARE, FINALIZE and prewarm: %v", len(probed), probed)
	}
}
