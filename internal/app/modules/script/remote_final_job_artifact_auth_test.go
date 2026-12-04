package script

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// TestArtifactCredentialPrefersTheJobM2MToken pins Ticket 07's auth contract:
// the artifact route is owned by the M2M token that submitted the job; the admin
// bearer is only a legacy fallback.
func TestArtifactCredentialPrefersTheJobM2MToken(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{
		client:        &remotejob.Client{Token: "m2m-jobs-submit"},
		artifactToken: "legacy-admin",
	}
	if got := adapter.artifactCredential(); got != "m2m-jobs-submit" {
		t.Fatalf("credential = %q, want the M2M job token", got)
	}
	adapter.client.Token = ""
	if got := adapter.artifactCredential(); got != "legacy-admin" {
		t.Fatalf("credential = %q, want the legacy admin fallback", got)
	}
}

// TestProbeArtifactTreats401AsTerminal pins that a rejected credential is not
// silently downgraded to "origin does not support ranges" (the old
// `size, ranges = 0, false` path that hid a 401 as a slow download).
func TestProbeArtifactTreats401AsTerminal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	_, _, err := probeArtifact(context.Background(), server.Client(), server.URL, "rejected")
	if !errors.Is(err, errArtifactUnauthorized) {
		t.Fatalf("err = %v, want errArtifactUnauthorized", err)
	}
}
