package workerruntime

import (
	"testing"
	"time"
)

func TestWorkerDrainGraceDefaultAndOverride(t *testing.T) {
	t.Setenv("VELOX_WORKER_DRAIN_GRACE", "")
	if got := workerDrainGrace(); got != defaultWorkerDrainGrace {
		t.Fatalf("default drain grace = %v, want %v", got, defaultWorkerDrainGrace)
	}
	t.Setenv("VELOX_WORKER_DRAIN_GRACE", "90s")
	if got := workerDrainGrace(); got != 90*time.Second {
		t.Fatalf("override drain grace = %v, want 90s", got)
	}
	t.Setenv("VELOX_WORKER_DRAIN_GRACE", "not-a-duration")
	if got := workerDrainGrace(); got != defaultWorkerDrainGrace {
		t.Fatalf("invalid drain grace = %v, want default %v", got, defaultWorkerDrainGrace)
	}
	t.Setenv("VELOX_WORKER_DRAIN_GRACE", "-1s")
	if got := workerDrainGrace(); got != defaultWorkerDrainGrace {
		t.Fatalf("negative drain grace = %v, want default %v", got, defaultWorkerDrainGrace)
	}
}
