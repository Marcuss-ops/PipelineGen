package script

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

// remotePrepareTTL is the conservative local bound for a PREPARE receipt when
// the Master does not expose an explicit expiry. A stale preparation cannot be
// finalized; it must be replaced before FINALIZE spends a render.
const remotePrepareTTL = 10 * time.Minute

type remotePrepareReceipt struct {
	PrepareID      string
	JobID          string
	Digest         string
	EnvelopeSHA256 string
	PreparedAt     time.Time
	ExpiresAt      time.Time
}

var (
	remotePrepareMu       sync.Mutex
	remotePrepareReceipts = make(map[string]remotePrepareReceipt)
)

// RemotePrepareEnvelopeDigest hashes the FINALIZE envelope WITHOUT temporary
// URLs. Two attempts with the same plan produce the same digest; a signed URL
// rotation does not invalidate a still-live preparation.
func RemotePrepareEnvelopeDigest(finalize map[string]any) (string, error) {
	canonical, err := canonicalFinalJobJSON(finalize)
	if err != nil {
		return "", err
	}
	return digest.SHA256Bytes(canonical), nil
}

func canonicalFinalJobJSON(value any) ([]byte, error) {
	return json.Marshal(value) // encoding/json sorts map keys deterministically
}

func recordRemotePrepareReceipt(runID, jobID, digest string, at time.Time) {
	recordAuthoritativePrepareReceipt(runID, remotejob.Result{
		JobID:      jobID,
		PrepareID:  jobID,
		PreparedAt: at,
	}, digest)
}

// recordAuthoritativePrepareReceipt persists the Master's lease identity and
// expiry alongside the locally computed envelope digest. prepare_id and job_id
// are deliberately both kept: the former is the lease that can expire, the
// latter is the address FINALIZE posts to.
func recordAuthoritativePrepareReceipt(runID string, result remotejob.Result, digest string) {
	key := strings.TrimSpace(runID)
	jobID := strings.TrimSpace(result.JobID)
	if key == "" || jobID == "" {
		return
	}
	prepareID := strings.TrimSpace(result.PrepareID)
	if prepareID == "" {
		prepareID = jobID
	}
	preparedAt := result.PreparedAt
	if preparedAt.IsZero() {
		preparedAt = time.Now()
	}
	remotePrepareMu.Lock()
	defer remotePrepareMu.Unlock()
	remotePrepareReceipts[key] = remotePrepareReceipt{
		PrepareID:      prepareID,
		JobID:          jobID,
		Digest:         digest,
		EnvelopeSHA256: strings.TrimSpace(result.EnvelopeSHA256),
		PreparedAt:     preparedAt,
		ExpiresAt:      result.ExpiresAt,
	}
}

func validateRemotePrepareReceipt(runID, jobID, digest string, now time.Time) error {
	return validateAuthoritativePrepareReceipt(runID, remotejob.Result{
		JobID:      jobID,
		PrepareID:  jobID,
		PreparedAt: now,
	}, digest, now)
}

// validateAuthoritativePrepareReceipt is the single STALE decision for a
// PREPARE receipt. The Master's expiry and envelope digest win whenever they
// are present; the local 10-minute TTL remains only a compatibility fallback.
func validateAuthoritativePrepareReceipt(runID string, result remotejob.Result, localDigest string, now time.Time) error {
	key := strings.TrimSpace(runID)
	if key == "" {
		return nil
	}
	remotePrepareMu.Lock()
	receipt, ok := remotePrepareReceipts[key]
	remotePrepareMu.Unlock()
	if !ok || receipt.JobID != strings.TrimSpace(result.JobID) {
		return nil // no prior receipt in this process; PREPARE just created one
	}
	if id := strings.TrimSpace(result.PrepareID); id != "" && receipt.PrepareID != "" && id != receipt.PrepareID {
		return fmt.Errorf("final_job preparation %s changed prepare identity (%s -> %s): %w",
			receipt.JobID, receipt.PrepareID, id, scriptgen.ErrFinalJobStaleReceipt)
	}
	if sha := strings.TrimSpace(result.EnvelopeSHA256); sha != "" && receipt.EnvelopeSHA256 != "" && sha != receipt.EnvelopeSHA256 {
		return fmt.Errorf("final_job preparation %s envelope digest changed (%s -> %s): %w",
			receipt.JobID, receipt.EnvelopeSHA256, sha, scriptgen.ErrFinalJobStaleReceipt)
	}
	if receipt.EnvelopeSHA256 != "" && localDigest != "" && localDigest != receipt.EnvelopeSHA256 {
		return fmt.Errorf("final_job preparation %s local envelope digest %s differs from Master %s: %w",
			receipt.JobID, localDigest, receipt.EnvelopeSHA256, scriptgen.ErrFinalJobStaleReceipt)
	}
	if receipt.Digest != localDigest {
		return fmt.Errorf("final_job preparation %s changed envelope (%s -> %s): %w",
			receipt.JobID, receipt.Digest, localDigest, scriptgen.ErrFinalJobStaleReceipt)
	}
	deadline := result.ExpiresAt
	if deadline.IsZero() {
		deadline = receipt.ExpiresAt
	}
	fallback := deadline.IsZero()
	if fallback {
		deadline = receipt.PreparedAt.Add(remotePrepareTTL)
	}
	if now.After(deadline) {
		return fmt.Errorf("final_job preparation %s expired at %s (now=%s, fallback=%t): %w",
			receipt.JobID, deadline.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano),
			fallback, scriptgen.ErrFinalJobStaleReceipt)
	}
	return nil
}

func clearRemotePrepareReceipt(runID, jobID string) {
	remotePrepareMu.Lock()
	defer remotePrepareMu.Unlock()
	if receipt, ok := remotePrepareReceipts[runID]; ok && receipt.JobID == jobID {
		delete(remotePrepareReceipts, runID)
	}
}
