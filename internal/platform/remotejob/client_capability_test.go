package remotejob

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFinalizeCapabilityUnavailableIsTypedAndPermanent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/finalize") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"invalid_runtime_assets","message":"stock window preparation capability is unavailable","ok":false}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	err := client.Finalize(context.Background(), "job-capability", map[string]any{"job_id": "job-capability"})
	if err == nil {
		t.Fatal("422 capability response must be an error")
	}
	if !errors.Is(err, ErrRemoteCapabilityUnavailable) {
		t.Fatalf("error = %v, want ErrRemoteCapabilityUnavailable", err)
	}
	var capability *CapabilityUnavailableError
	if !errors.As(err, &capability) {
		t.Fatalf("error = %v, want CapabilityUnavailableError", err)
	}
	if capability.StatusCode != http.StatusUnprocessableEntity || capability.Code != "invalid_runtime_assets" {
		t.Fatalf("capability error = %#v, want status 422 and the Master code", capability)
	}
	if capability.IsRetryable() {
		t.Fatal("a missing remote capability must not be retryable")
	}
}

func TestCapabilityParserOnlyClaimsThe422Contract(t *testing.T) {
	if got := parseCapabilityUnavailableError(http.StatusInternalServerError, `{"error":"invalid_runtime_assets","message":"capability is unavailable"}`); got != nil {
		t.Fatalf("500 must stay transient, got %#v", got)
	}
	if got := parseCapabilityUnavailableError(http.StatusUnprocessableEntity, `{"error":"invalid_payload","message":"something else"}`); got != nil {
		t.Fatalf("unrelated 422 must not be claimed, got %#v", got)
	}
}

// The Producer's M2M module advertises video_source_certification.v1 as a
// constant. That advertisement is NOT evidence about the Master: an empty
// remote inventory must still fail closed and name the capability.
func TestCapabilityGateReportsBothSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"capabilities":[]}`))
	}))
	defer server.Close()

	err := New(server.URL, "test-token").CheckCapabilities(context.Background(), "video_source_certification.v1")
	if err == nil {
		t.Fatal("an empty Master inventory must reject the capability")
	}
	var unavailable *CapabilityUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("err = %v, want CapabilityUnavailableError", err)
	}
	if !strings.Contains(unavailable.Message, "video_source_certification.v1") {
		t.Fatalf("message = %q, must name the missing capability", unavailable.Message)
	}
}

func TestCheckCapabilitiesAcceptsAdvertisedStockWindowPreparation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/jobs/capabilities" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"capabilities":["video_source_certification.v1"]}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	if err := client.CheckCapabilities(context.Background(), "video_source_certification.v1"); err != nil {
		t.Fatalf("CheckCapabilities() error = %v", err)
	}
}

func TestCheckCapabilitiesFailsClosedWhenRequiredCapabilityIsAbsent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"capabilities":["clip_packet_copy"]}`))
	}))
	defer server.Close()

	err := New(server.URL, "test-token").CheckCapabilities(context.Background(), "video_source_certification.v1")
	if err == nil {
		t.Fatal("CheckCapabilities() must reject an unadvertised required feature")
	}
	if !errors.Is(err, ErrRemoteCapabilityUnavailable) {
		t.Fatalf("error = %v, want ErrRemoteCapabilityUnavailable", err)
	}
}

func TestCheckCapabilitiesFailsClosedWhenWorkerInventoryIsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	err := New(server.URL, "test-token").CheckCapabilities(context.Background(), "video_source_certification.v1")
	if err == nil {
		t.Fatal("CheckCapabilities() must reject an unsupported capability endpoint")
	}
}

func TestCheckCapabilitiesRetriesTransientProbeTimeout(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			time.Sleep(300 * time.Millisecond)
			return
		}
		_, _ = w.Write([]byte(`{"capabilities":["video_source_certification.v1"]}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	client.HTTP.Timeout = 50 * time.Millisecond
	if err := client.CheckCapabilities(context.Background(), "video_source_certification.v1"); err != nil {
		t.Fatalf("a transient capability-probe timeout must be retried: %v", err)
	}
	if calls.Load() < 2 {
		t.Fatalf("expected at least 2 attempts, got %d", calls.Load())
	}
}

func TestCheckCapabilitiesAlwaysTimeoutIsRetryableProbeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	client.HTTP.Timeout = 50 * time.Millisecond
	err := client.CheckCapabilities(context.Background(), "video_source_certification.v1")
	if err == nil {
		t.Fatal("expected an error when every probe attempt times out")
	}
	if errors.Is(err, ErrRemoteCapabilityUnavailable) {
		t.Fatalf("timeout must NOT be classified as a missing capability: %v", err)
	}
	var probe *CapabilityProbeUnavailableError
	if !errors.As(err, &probe) {
		t.Fatalf("expected CapabilityProbeUnavailableError, got %T: %v", err, err)
	}
	if !probe.IsRetryable() {
		t.Fatal("capability probe timeout must be retryable")
	}
	if probe.Code() != "REMOTE_CAPABILITY_PROBE_UNAVAILABLE" {
		t.Fatalf("code = %q, want REMOTE_CAPABILITY_PROBE_UNAVAILABLE", probe.Code())
	}
}

func TestCheckCapabilitiesCachesInventory(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"capabilities":["video_source_certification.v1"]}`))
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	for i := 0; i < 3; i++ {
		if err := client.CheckCapabilities(context.Background(), "video_source_certification.v1"); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected a single cached inventory request, got %d", calls.Load())
	}
}

func TestCheckCapabilitiesDoesNotUseExpiredInventoryWhenRefreshFails(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"capabilities":["video_source_certification.v1"]}`))
			return
		}
		http.Error(w, "worker inventory unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := New(server.URL, "test-token")
	if err := client.CheckCapabilities(context.Background(), "video_source_certification.v1"); err != nil {
		t.Fatalf("initial inventory: %v", err)
	}
	client.capMu.Lock()
	client.capCachedAt = time.Now().Add(-2 * capabilityCacheTTL)
	client.capMu.Unlock()

	err := client.CheckCapabilities(context.Background(), "video_source_certification.v1")
	var probe *CapabilityProbeUnavailableError
	if !errors.As(err, &probe) || !probe.IsRetryable() {
		t.Fatalf("expired inventory refresh error = %v, want retryable probe failure", err)
	}
	if got := calls.Load(); got != 1+capabilityProbeAttempts {
		t.Fatalf("inventory requests = %d, want initial read plus %d refresh attempts", got, capabilityProbeAttempts)
	}
}
