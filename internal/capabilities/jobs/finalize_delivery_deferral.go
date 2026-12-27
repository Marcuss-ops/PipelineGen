package jobs

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// ErrFinalizeDeliveryPending aliases the kernel-owned contract so callers in
// this capability keep their import surface while the platform adapter only
// depends on internal/kernel/job.
var ErrFinalizeDeliveryPending = job.ErrFinalizeDeliveryPending

func FinalizeDeliveryDeferralFrom(err error) (*job.Deferral, bool) {
	return job.FinalizeDeliveryDeferralFrom(err)
}

func IsTransientFinalizeStagingError(err error) bool {
	return job.IsTransientFinalizeStagingError(err)
}

func FinalizeStagingWait(jobID string, va finalization.VerifiedArtifact, cause error) error {
	return job.FinalizeStagingWait(jobID, va.ArtifactID, va.SHA256, va.SizeBytes, va.LocalPath, cause)
}
