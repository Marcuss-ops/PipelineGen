package worker

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// LEAN-05: the lease acceptance ratio must be computable from metrics without
// reading logs, and the cardinality must stay per worker/result, not per job.
func TestLeaseRenewMetricSeparatesAcceptedAndLost(t *testing.T) {
	const workerID = "lease-metric-worker"
	beforeAccepted := testutil.ToFloat64(observability.LeaseRenewTotal.WithLabelValues(workerID, "accepted"))
	beforeLost := testutil.ToFloat64(observability.LeaseRenewTotal.WithLabelValues(workerID, "lost"))

	for i := 0; i < 20; i++ {
		recordLeaseRenew(workerID, "accepted")
	}
	recordLeaseRenew(workerID, "lost")

	gotAccepted := testutil.ToFloat64(observability.LeaseRenewTotal.WithLabelValues(workerID, "accepted")) - beforeAccepted
	gotLost := testutil.ToFloat64(observability.LeaseRenewTotal.WithLabelValues(workerID, "lost")) - beforeLost
	if gotAccepted != 20 || gotLost != 1 {
		t.Fatalf("accepted delta=%v lost delta=%v, want 20 and 1", gotAccepted, gotLost)
	}
	ratio := gotAccepted / (gotAccepted + gotLost)
	if ratio <= 0.95 {
		t.Fatalf("observed acceptance ratio %v is below the LEAN-05 target", ratio)
	}
}
