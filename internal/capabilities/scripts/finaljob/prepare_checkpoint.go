package finaljob

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// ValidateDurablePrepareReceipt is the read-side half of the PREPARE
// checkpoint. A PREPARED receipt is only allowed to reach FINALIZE when the
// persisted identity matches the job id and its timestamp is inside the same
// TTL the in-memory prepare cache already uses. Legacy receipts without the
// new fields stay accepted so a rolling deploy cannot strand live jobs.
var (
	// ErrPrepareReceiptMalformed marks a receipt whose identity/timestamp shape
	// is invalid. It must not be confused with an aged receipt that is still
	// structurally sound.
	ErrPrepareReceiptMalformed = fmt.Errorf("%w: malformed receipt", ErrFinalJobStaleReceipt)
	// ErrPrepareReceiptAged marks a structurally valid receipt older than the
	// reconciliation TTL; the caller should reconcile authoritative state before
	// rotating identity.
	ErrPrepareReceiptAged = fmt.Errorf("%w: aged receipt", ErrFinalJobStaleReceipt)
)

func ValidateDurablePrepareReceipt(receipt *contract.RemoteFinalJobResult, now time.Time) error {
	if receipt == nil {
		return nil
	}
	jobID := strings.TrimSpace(receipt.JobID)
	if jobID == "" {
		return fmt.Errorf("%w: durable PREPARE receipt has no job id", ErrPrepareReceiptMalformed)
	}
	if strings.ContainsAny(jobID, " \t\r\n/\\") {
		return fmt.Errorf("%w: durable PREPARE receipt job id %q is malformed", ErrPrepareReceiptMalformed, jobID)
	}
	if prepared := strings.TrimSpace(receipt.PreparedJobID); prepared != "" && prepared != jobID {
		return fmt.Errorf("%w: durable PREPARE receipt identity %q does not match job %q", ErrPrepareReceiptMalformed, prepared, jobID)
	}
	deadline := time.Time{}
	if stamp := strings.TrimSpace(receipt.PreparedAt); stamp != "" {
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return fmt.Errorf("%w: durable PREPARE receipt has an invalid timestamp %q", ErrPrepareReceiptMalformed, stamp)
		}
		age := now.Sub(at)
		if age < -time.Minute {
			return fmt.Errorf("%w: durable PREPARE receipt timestamp %q is in the future", ErrPrepareReceiptMalformed, stamp)
		}
		deadline = at.Add(10 * time.Minute)
	}
	// The Master's explicit expiry wins over the local fallback whenever the
	// deployed protocol provides it. A malformed expiry is never silently
	// ignored: it must fail closed like any other malformed receipt fact.
	if expiry := strings.TrimSpace(receipt.PreparedExpiresAt); expiry != "" {
		at, err := time.Parse(time.RFC3339Nano, expiry)
		if err != nil {
			return fmt.Errorf("%w: durable PREPARE receipt has an invalid expiry %q", ErrPrepareReceiptMalformed, expiry)
		}
		deadline = at
	}
	if !deadline.IsZero() && now.After(deadline) {
		return fmt.Errorf("%w: durable PREPARE receipt for %s expired at %s (now=%s)",
			ErrPrepareReceiptAged, jobID, deadline.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano))
	}
	return nil
}

// ErrPrepareCheckpointRequired is returned when FINALIZE was attempted before
// the PREPARE receipt could be saved. It is distinct from a transport failure:
// retrying the whole handoff would create a second Master render.
var ErrPrepareCheckpointRequired = errors.New("final_job PREPARE receipt was not persisted")
