package wiring

import (
	"time"

	scriptjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/diskbudget"
)

// diskAdmissionAdapter bridges the shared diskbudget.Gate to the narrow
// capability-side port. The adapter preserves the typed CapacityError
// (including RetryAfter) so the job handler can schedule a bounded deferral.
type diskAdmissionAdapter struct {
	gate *diskbudget.Gate
}

var _ scriptjobs.DiskAdmissionGate = (*diskAdmissionAdapter)(nil)

func newDiskAdmissionAdapter(gate *diskbudget.Gate) *diskAdmissionAdapter {
	return &diskAdmissionAdapter{gate: gate}
}

func (a *diskAdmissionAdapter) Acquire(owner string, estimateBytes int64) (scriptjobs.DiskReservation, error) {
	lease, err := a.gate.Acquire(owner, estimateBytes, 0)
	if err != nil {
		return nil, &diskAdmissionError{err: err}
	}
	return lease, nil
}

type diskAdmissionError struct {
	err error
}

func (e *diskAdmissionError) Error() string { return e.err.Error() }
func (e *diskAdmissionError) Unwrap() error { return e.err }

// RetryDelay exposes the typed retry-after to the job handler without
// leaking the platform package into the capability.
func (e *diskAdmissionError) RetryDelay() time.Duration {
	var capErr *diskbudget.CapacityError
	if asCapacityError(e.err, &capErr) {
		return capErr.RetryAfter
	}
	return 0
}

func asCapacityError(err error, target **diskbudget.CapacityError) bool {
	for err != nil {
		if ce, ok := err.(*diskbudget.CapacityError); ok {
			*target = ce
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
