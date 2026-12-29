package script

import (
	"errors"
	"testing"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// SL-16: a preparation whose envelope changed, or that outlived its TTL, must
// be replaced BEFORE FINALIZE instead of being finalized into a stale job.
func TestRemotePrepareReceiptRejectsChangedEnvelopeAndExpiredTTL(t *testing.T) {
	runID, jobID := "run-sl16", "job-sl16"
	defer func() { clearRemotePrepareReceipt(runID, jobID) }()
	now := time.Now()
	d1, err := RemotePrepareEnvelopeDigest(map[string]any{"plan": "v1", "assets": []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := RemotePrepareEnvelopeDigest(map[string]any{"plan": "v2", "assets": []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	recordRemotePrepareReceipt(runID, jobID, d1, now)
	if err := validateRemotePrepareReceipt(runID, jobID, d1, now.Add(time.Minute)); err != nil {
		t.Fatalf("live receipt rejected: %v", err)
	}
	if err := validateRemotePrepareReceipt(runID, jobID, d2, now.Add(time.Minute)); !errors.Is(err, scriptgen.ErrFinalJobStaleReceipt) {
		t.Fatalf("changed envelope err = %v, want stale receipt", err)
	}
	if err := validateRemotePrepareReceipt(runID, jobID, d1, now.Add(remotePrepareTTL+time.Second)); !errors.Is(err, scriptgen.ErrFinalJobStaleReceipt) {
		t.Fatalf("expired receipt err = %v, want stale receipt", err)
	}
}

func TestAuthoritativeExpiryWinsOverLocalTTL(t *testing.T) {
	runID, jobID := "run-master-expiry", "job-master-expiry"
	defer func() { clearRemotePrepareReceipt(runID, jobID) }()
	now := time.Now()
	result := remotejob.Result{
		JobID:          jobID,
		PrepareID:      "lease-master-expiry",
		PreparedAt:     now.Add(-12 * time.Minute),
		ExpiresAt:      now.Add(10 * time.Minute),
		EnvelopeSHA256: "sha-master",
	}
	recordAuthoritativePrepareReceipt(runID, result, "sha-master")
	if err := validateAuthoritativePrepareReceipt(runID, result, "sha-master", now); err != nil {
		t.Fatalf("a 12-minute-old receipt with a live Master expiry must pass: %v", err)
	}
	result.ExpiresAt = now.Add(-time.Second)
	if err := validateAuthoritativePrepareReceipt(runID, result, "sha-master", now); !errors.Is(err, scriptgen.ErrFinalJobStaleReceipt) {
		t.Fatalf("expired Master receipt err = %v, want stale receipt", err)
	}
}

func TestMasterEnvelopeSHAConflictFailsClosed(t *testing.T) {
	runID, jobID := "run-master-sha", "job-master-sha"
	defer func() { clearRemotePrepareReceipt(runID, jobID) }()
	now := time.Now()
	result := remotejob.Result{
		JobID:          jobID,
		PrepareID:      "lease-master-sha",
		PreparedAt:     now,
		ExpiresAt:      now.Add(time.Hour),
		EnvelopeSHA256: "sha-master",
	}
	recordAuthoritativePrepareReceipt(runID, result, "sha-master")
	result.EnvelopeSHA256 = "sha-different"
	if err := validateAuthoritativePrepareReceipt(runID, result, "sha-master", now); !errors.Is(err, scriptgen.ErrFinalJobStaleReceipt) {
		t.Fatalf("Master digest conflict err = %v, want stale receipt", err)
	}
}
