package scriptgeneration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// TestRecordFinalJobTimingOperations pins ticket 06's attribution: the receipt
// already measures queue/execution/handoff/wait/download, but `remote_final_job`
// used to record ZERO operations, so the stage was opaque. The projection must
// emit one typed operation per measured phase and skip the unmeasured ones.
func TestRecordFinalJobTimingOperations(t *testing.T) {
	run := kernobs.NewRunObserver(nil).StartRun(context.Background(), kernobs.RunInfo{
		RunID: "run-final-job-ops", AttemptID: "attempt-final-job-ops", JobType: "script.generate",
	})
	ctx := kernobs.WithRun(context.Background(), run)

	receipt := &contract.RemoteFinalJobResult{
		JobID:  "job-1",
		Status: "SUCCEEDED",
		Timing: &contract.RemoteFinalJobTiming{
			QueueMS:               1000,
			ExecutionMS:           9000,
			HandoffMS:             4000,
			WaitMS:                12000,
			ArtifactDownloadMS:    2500,
			ArtifactDownloadBytes: 891000000,
			// Payload/Prepare intentionally unmeasured: they must not appear.
		},
	}

	recordFinalJobTimingOperations(ctx, receipt)

	ops := run.Report().Operations
	byName := make(map[string]kernobs.OperationReport, len(ops))
	for _, op := range ops {
		require.Equal(t, string(kernobs.StageRunFinalJob), op.Stage)
		byName[op.Operation] = op
	}
	require.Len(t, byName, 5, "one operation per measured phase, none for the unmeasured ones")
	for name, want := range map[string]int64{
		"final_job.queue": 1000, "final_job.execution": 9000,
		"final_job.handoff": 4000, "final_job.wait": 12000,
		"final_job.artifact_download": 2500,
	} {
		op, ok := byName[name]
		require.True(t, ok, "missing %s", name)
		require.Equal(t, want, op.DurationMs, name)
	}
	require.Equal(t, int64(891000000), byName["final_job.artifact_download"].Bytes)
	require.NotContains(t, byName, "final_job.payload")
	require.NotContains(t, byName, "final_job.prepare")
}

// TestRecordFinalJobTimingOperationsNilTiming proves the projection is a no-op
// when the Master reported no timing: it never invents zero-work operations.
func TestRecordFinalJobTimingOperationsNilTiming(t *testing.T) {
	run := kernobs.NewRunObserver(nil).StartRun(context.Background(), kernobs.RunInfo{
		RunID: "run-final-job-no-timing", AttemptID: "attempt-final-job-no-timing",
	})
	ctx := kernobs.WithRun(context.Background(), run)

	recordFinalJobTimingOperations(ctx, &contract.RemoteFinalJobResult{JobID: "job-2", Status: "SUCCEEDED"})

	require.Empty(t, run.Report().Operations)
}
