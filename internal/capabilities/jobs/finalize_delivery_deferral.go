package jobs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// ErrFinalizeDeliveryPending marks a failure of the POST-render delivery
// staging step. The bytes are already assembled and certified; retrying the
// handler (or the whole render) would be wrong. The worker converts it into a
// deferral so only the publication is retried.
var ErrFinalizeDeliveryPending = errors.New("finalize delivery staging is pending")

// FinalizeDeliveryDeferralFrom recognizes the typed staging wait through the
// wrapping added by the broker and the worker. It never fabricates a wait from
// an unknown error: a corrupt artifact or bad permissions must stay terminal.
func FinalizeDeliveryDeferralFrom(err error) (*job.Deferral, bool) {
	if err == nil || !errors.Is(err, ErrFinalizeDeliveryPending) {
		return nil, false
	}
	return &job.Deferral{
		Reason: fmt.Sprintf("final_job deliverable is staged and certified; retrying only its Drive publication: %v", err),
		Delay:  0, // scheduler-owned cadence; the handler states the FACT
	}, true
}

// IsTransientFinalizeStagingError decides whether a staging failure can be
// retried without rebuilding the render. Missing bytes, timeout and ENOSPC are
// volume conditions a later attempt can outlive. Permission errors and
// checksum mismatches are data/configuration faults and stay permanent.
func IsTransientFinalizeStagingError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, syscall.ENOSPC) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		os.IsTimeout(err)
}

// FinalizeStagingWait wraps a transient staging error with the durable
// identity of the certified artifact. The digest and size are kept in the
// reason so a restart can verify that the retried delivery is the SAME bytes.
func FinalizeStagingWait(jobID string, va finalization.VerifiedArtifact, cause error) error {
	if !IsTransientFinalizeStagingError(cause) {
		return fmt.Errorf("finalize delivery staging failed permanently for %s/%s: %w",
			strings.TrimSpace(jobID), strings.TrimSpace(va.ArtifactID), cause)
	}
	return fmt.Errorf("%w: job %s artifact %s sha256=%s size=%d local_path=%s: %v",
		ErrFinalizeDeliveryPending,
		strings.TrimSpace(jobID), strings.TrimSpace(va.ArtifactID),
		strings.ToLower(strings.TrimSpace(va.SHA256)), va.SizeBytes,
		strings.TrimSpace(va.LocalPath), cause)
}
