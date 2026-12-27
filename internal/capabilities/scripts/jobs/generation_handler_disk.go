package jobs

type DiskReservation interface {
	Release()
}

// DiskAdmissionGate is the narrow port implemented by the shared
// internal/platform/diskbudget gate. Keeping it in the jobs package avoids a
// capability→platform import while still making the gate mandatory whenever
// it is wired.
type DiskAdmissionGate interface {
	Acquire(owner string, estimateBytes int64) (DiskReservation, error)
}

// SetDiskAdmissionGate installs the shared disk/inode admission gate for
// heavy longform jobs. estimateBytes is the conservative peak estimate for
// one 90-scene job; <=0 disables the gate check.
func (h *GenerateJobHandler) SetDiskAdmissionGate(gate DiskAdmissionGate, estimateBytes int64) {
	if h == nil {
		return
	}
	h.diskGate = gate
	h.diskEstimateBytes = estimateBytes
}

// SetLongformLane wires the process-wide heavy-job semaphore. maxConcurrent
// <= 0 disables it; minScenes/retrySeconds use the canonical defaults when
// zero.
