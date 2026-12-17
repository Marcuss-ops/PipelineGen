package jobs

import (
	"testing"
	"time"

	"go.uber.org/zap"
)

// TestRunnerBuildWorkersEnablesSingleRetrySweeper pins the 2026-12-16 audit
// fix: the automatic RETRY_WAIT -> QUEUED sweep runs on ONE worker per pool,
// not on every worker in the pool.
func TestRunnerBuildWorkersEnablesSingleRetrySweeper(t *testing.T) {
	runner := NewRunner(nil, nil, zap.NewNop(), RunnerConfig{
		Workers:   3,
		PollEvery: 2 * time.Second,
		LeaseTTL:  5 * time.Minute,
		Backoff: BackoffConfig{
			MaxBackoff:                time.Minute,
			JitterFraction:            0,
			ConsecutiveEmptyThreshold: 0,
		},
	})
	workers := runner.buildWorkers()
	if len(workers) != 3 {
		t.Fatalf("buildWorkers: got %d workers, want 3", len(workers))
	}
	if !workers[0].sweepRetries {
		t.Fatal("worker[0].sweepRetries = false, want true (one sweeper per pool)")
	}
	for i := 1; i < len(workers); i++ {
		if workers[i].sweepRetries {
			t.Fatalf("worker[%d].sweepRetries = true, want false (duplicate sweeper)", i)
		}
	}
}
