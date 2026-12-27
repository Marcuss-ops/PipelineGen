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
func ValidateDurablePrepareReceipt(receipt *contract.RemoteFinalJobResult, now time.Time) error {
	if receipt == nil {
		return nil
	}
	jobID := strings.TrimSpace(receipt.JobID)
	if jobID == "" {
		return fmt.Errorf("durable PREPARE receipt has no job id: %w", ErrFinalJobStaleReceipt)
	}
	if prepared := strings.TrimSpace(receipt.PreparedJobID); prepared != "" && prepared != jobID {
		return fmt.Errorf("durable PREPARE receipt identity %q does not match job %q: %w", prepared, jobID, ErrFinalJobStaleReceipt)
	}
	if stamp := strings.TrimSpace(receipt.PreparedAt); stamp != "" {
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return fmt.Errorf("durable PREPARE receipt has an invalid timestamp %q: %w", stamp, ErrFinalJobStaleReceipt)
		}
		if now.Sub(at) > 10*time.Minute {
			return fmt.Errorf("durable PREPARE receipt for %s is older than 10m: %w", jobID, ErrFinalJobStaleReceipt)
		}
	}
	return nil
}

// ErrPrepareCheckpointRequired is returned when FINALIZE was attempted before
// the PREPARE receipt could be saved. It is distinct from a transport failure:
// retrying the whole handoff would create a second Master render.
var ErrPrepareCheckpointRequired = errors.New("final_job PREPARE receipt was not persisted")
