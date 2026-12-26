package script

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

// remotePrepareTTL is the conservative local bound for a PREPARE receipt when
// the Master does not expose an explicit expiry. A stale preparation cannot be
// finalized; it must be replaced before FINALIZE spends a render.
const remotePrepareTTL = 10 * time.Minute

type remotePrepareReceipt struct {
	JobID      string
	Digest     string
	PreparedAt time.Time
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
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func canonicalFinalJobJSON(value any) ([]byte, error) {
	return json.Marshal(value) // encoding/json sorts map keys deterministically
}

func recordRemotePrepareReceipt(runID, jobID, digest string, at time.Time) {
	key := strings.TrimSpace(runID)
	if key == "" || strings.TrimSpace(jobID) == "" {
		return
	}
	remotePrepareMu.Lock()
	defer remotePrepareMu.Unlock()
	remotePrepareReceipts[key] = remotePrepareReceipt{JobID: jobID, Digest: digest, PreparedAt: at}
}

func validateRemotePrepareReceipt(runID, jobID, digest string, now time.Time) error {
	key := strings.TrimSpace(runID)
	if key == "" {
		return nil
	}
	remotePrepareMu.Lock()
	receipt, ok := remotePrepareReceipts[key]
	remotePrepareMu.Unlock()
	if !ok || receipt.JobID != jobID {
		return nil // no prior receipt in this process; PREPARE just created one
	}
	if receipt.Digest != digest {
		return fmt.Errorf("final_job preparation %s changed envelope (%s -> %s): %w",
			jobID, receipt.Digest, digest, scriptgen.ErrFinalJobStaleReceipt)
	}
	if now.Sub(receipt.PreparedAt) > remotePrepareTTL {
		return fmt.Errorf("final_job preparation %s is older than %s: %w",
			jobID, remotePrepareTTL, scriptgen.ErrFinalJobStaleReceipt)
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
