package script

import (
	"context"
	"errors"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestCheckpointPrepareIsNilSafeAndPropagatesFailure(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	receipt := scriptgen.RemoteFinalJobResult{JobID: "job-1", Status: "PREPARED"}
	if err := adapter.checkpointPrepare(context.Background(), "run-1", nil, receipt); err != nil {
		t.Fatalf("nil checkpoint must be a no-op in unit tests: %v", err)
	}
	want := errors.New("disk full")
	called := 0
	adapter.SetPrepareCheckpoint(func(_ context.Context, runID string, _ *scriptgen.GenerateResult, got scriptgen.RemoteFinalJobResult) error {
		called++
		if runID != "run-1" || got.JobID != receipt.JobID {
			t.Fatalf("unexpected checkpoint payload: %q %+v", runID, got)
		}
		return want
	})
	if err := adapter.checkpointPrepare(context.Background(), "run-1", nil, receipt); !errors.Is(err, want) || called != 1 {
		t.Fatalf("checkpoint error not propagated: err=%v calls=%d", err, called)
	}
}
