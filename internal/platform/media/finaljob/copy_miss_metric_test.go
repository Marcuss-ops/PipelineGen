package finaljob

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// A copy-lane refusal must be countable by reason: the receipt names the fact,
// and the metric makes it alertable across jobs. An empty reason is impossible
// (the gate always returns one); the helper ignores it rather than creating an
// unbounded empty label.
func TestObserveCopyMissCountsTheBoundedReason(t *testing.T) {
	reason := finalJobReasonSourceDecoder
	before := testutil.ToFloat64(observability.FinalJobCopyMissReasonTotal.WithLabelValues(reason))

	observeCopyMiss(reason)
	observeCopyMiss("")

	after := testutil.ToFloat64(observability.FinalJobCopyMissReasonTotal.WithLabelValues(reason))
	if delta := after - before; delta != 1 {
		t.Fatalf("counter delta=%v, want 1 (an empty reason must not increment)", delta)
	}
}
