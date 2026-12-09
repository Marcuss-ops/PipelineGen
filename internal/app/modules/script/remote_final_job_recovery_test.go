package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// recoveryServer serves one artifact payload. The recovery path must verify the
// bytes against the receipt's SHA before promoting a FAILED job.
func recoveryServer(t *testing.T, payload []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			return
		}
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	return server
}

func recoveryAdapter(t *testing.T, server *httptest.Server) *RemoteFinalJobAdapter {
	t.Helper()
	return &RemoteFinalJobAdapter{
		tempRoot:      t.TempDir(),
		artifactToken: "test-admin-token",
		client:        &remotejob.Client{HTTP: server.Client()},
	}
}

// TestWithDownloadedArtifactPromotesAVerifiedFailedReceipt is the v6 case: the
// Master's finalize gate failed after the bytes were published, and the
// verified artifact is the render. Discarding it would spend a full re-render
// on work that already succeeded.
func TestWithDownloadedArtifactPromotesAVerifiedFailedReceipt(t *testing.T) {
	payload := []byte("the-composite-that-outlived-its-probe")
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])
	server := recoveryServer(t, payload)
	adapter := recoveryAdapter(t, server)

	receipt, err := adapter.withDownloadedArtifact(context.Background(), scriptgen.RemoteFinalJobResult{
		JobID:       "job-v6",
		Status:      "FAILED",
		ArtifactURL: server.URL,
		SHA256:      wantSHA,
	})
	if err != nil {
		t.Fatalf("recovery: %v", err)
	}
	if receipt.Status != "SUCCEEDED" || receipt.RecoveredFrom != "FAILED" {
		t.Fatalf("status=%q recovered_from=%q, want SUCCEEDED/FAILED", receipt.Status, receipt.RecoveredFrom)
	}
	if receipt.ArtifactPath == "" || receipt.SHA256 != wantSHA {
		t.Fatalf("recovered artifact = path %q sha %q, want the verified local copy", receipt.ArtifactPath, receipt.SHA256)
	}
}

// TestWithDownloadedArtifactRefusesAFailedReceiptWithoutSHA keeps the promotion
// fail-closed: bytes that cannot be checked against a receipt identity are not
// a certified render.
func TestWithDownloadedArtifactRefusesAFailedReceiptWithoutSHA(t *testing.T) {
	server := recoveryServer(t, []byte("unverifiable"))
	adapter := recoveryAdapter(t, server)

	receipt, err := adapter.withDownloadedArtifact(context.Background(), scriptgen.RemoteFinalJobResult{
		JobID:       "job-no-sha",
		Status:      "FAILED",
		ArtifactURL: server.URL,
	})
	if err != nil {
		t.Fatalf("an unverifiable receipt must not fail the attach: %v", err)
	}
	if receipt.Status != "FAILED" || receipt.RecoveredFrom != "" || receipt.ArtifactPath != "" {
		t.Fatalf("receipt = %+v, want the original FAILED receipt", receipt)
	}
}

func TestWithDownloadedArtifactRefusesBytesThatDoNotMatchTheSHA(t *testing.T) {
	server := recoveryServer(t, []byte("truncated"))
	adapter := recoveryAdapter(t, server)

	receipt, err := adapter.withDownloadedArtifact(context.Background(), scriptgen.RemoteFinalJobResult{
		JobID:       "job-mismatch",
		Status:      "FAILED",
		ArtifactURL: server.URL,
		SHA256:      "0000000000000000000000000000000000000000000000000000000000000000",
	})
	if err == nil {
		t.Fatal("a sha mismatch must fail closed")
	}
	if receipt.Status != "FAILED" || receipt.RecoveredFrom != "" {
		t.Fatalf("receipt = %+v, want the original FAILED receipt", receipt)
	}
}

// TestAttachFinalJobAdoptsAFailedJobWithAVerifiedArtifact is the end-to-end
// adapter proof: the Master reports FAILED, the artifact verifies, and the
// attach returns a SUCCEEDED receipt with NO wait error. Without the
// suppression the runner would still fail a run whose render exists.
func TestAttachFinalJobAdoptsAFailedJobWithAVerifiedArtifact(t *testing.T) {
	payload := []byte("recovered-composite")
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])
	artifact := recoveryServer(t, payload)
	master := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"job_id":"master-v6","status":"FAILED","artifact_url":%q,"sha256":%q}`, artifact.URL, wantSHA)
	}))
	t.Cleanup(master.Close)
	client := remotejob.New(master.URL, "test-token")
	client.PollInterval = 5 * time.Millisecond
	client.PollTimeout = 2 * time.Second
	adapter := &RemoteFinalJobAdapter{client: client, tempRoot: t.TempDir()}

	receipt, err := adapter.AttachFinalJob(context.Background(), "master-v6", true)
	if err != nil {
		t.Fatalf("attach must adopt the verified artifact, got %v", err)
	}
	if receipt.Status != "SUCCEEDED" || receipt.RecoveredFrom != "FAILED" {
		t.Fatalf("receipt = %+v, want a promoted receipt", receipt)
	}
}

// TestWithDownloadedArtifactPromotesADrivePublishedFailedReceipt covers the
// master-owned delivery lane: the Master already published the exact artifact,
// so there is nothing to download and its Drive identity is the verification.
func TestWithDownloadedArtifactPromotesADrivePublishedFailedReceipt(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	receipt, err := adapter.withDownloadedArtifact(context.Background(), scriptgen.RemoteFinalJobResult{
		JobID:          "job-drive",
		Status:         "FAILED",
		DeliveryStatus: "SUCCEEDED",
		DriveFileID:    "file-123",
		ArtifactURL:    "https://drive.google.com/file/d/file-123/view",
	})
	if err != nil {
		t.Fatalf("a Drive-published artifact must not need download credentials: %v", err)
	}
	if receipt.Status != "SUCCEEDED" || receipt.RecoveredFrom != "FAILED" || receipt.DriveFileID != "file-123" {
		t.Fatalf("receipt = %+v, want a promoted Drive receipt", receipt)
	}
}
