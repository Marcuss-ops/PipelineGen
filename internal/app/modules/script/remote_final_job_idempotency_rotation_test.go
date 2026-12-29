package script

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestRotateTerminalPrepareKeysMintsFreshIdentity(t *testing.T) {
	pre := map[string]any{"idempotency_key": "creator-77-request-abc-attempt-1-ca55c9c3ace2"}
	finalize := map[string]any{"idempotency_key": "creator-77-request-abc-attempt-1-ca55c9c3ace2-finalize"}

	if !rotateTerminalPrepareKeys(pre, finalize) {
		t.Fatal("rotation refused a valid idempotency key")
	}
	gotPre, _ := pre["idempotency_key"].(string)
	gotFinalize, _ := finalize["idempotency_key"].(string)
	if gotPre == "creator-77-request-abc-attempt-1-ca55c9c3ace2" {
		t.Fatalf("PREPARE key did not rotate: %q", gotPre)
	}
	if !strings.HasPrefix(gotPre, "creator-77-request-abc-attempt-1-ca55c9c3ace2-r") {
		t.Fatalf("PREPARE key = %q, want the original key plus a retry nonce", gotPre)
	}
	if gotFinalize != gotPre+"-finalize" {
		t.Fatalf("FINALIZE key = %q, want %q", gotFinalize, gotPre+"-finalize")
	}
}

func TestRotateTerminalPrepareKeysRefusesMissingKey(t *testing.T) {
	if rotateTerminalPrepareKeys(map[string]any{}, nil) {
		t.Fatal("rotation must refuse payloads without an idempotency key")
	}
}

// A locally stale receipt is not permission to mint a second job. While the
// Master still reports the preparation as live, reconciliation attaches to it.
func TestNoRotationWhileRemoteJobIsLive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job-live","status":"RUNNING"}`))
	}))
	defer server.Close()

	adapter := &RemoteFinalJobAdapter{client: remotejob.New(server.URL, "test-token")}
	disposition, remote, err := adapter.reconcileStalePrepare(context.Background(), "job-live")
	if err != nil {
		t.Fatalf("reconcileStalePrepare: %v", err)
	}
	if disposition != prepareReconcileAttach {
		t.Fatalf("disposition = %v, want attach to the live job", disposition)
	}
	if remote.JobID != "job-live" || remote.Status != "RUNNING" {
		t.Fatalf("remote = %+v, want the live Master receipt", remote)
	}
	// The production branch at remote_final_job.go rotates keys ONLY after a
	// terminal disposition. Attaching here is what prevents a second assembly;
	// rotateTerminalPrepareKeys itself is intentionally unconditional.
}
