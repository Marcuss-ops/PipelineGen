package voiceover

import (
	"context"
	"testing"

	obs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/stretchr/testify/require"
)

// boundFinalAudioRun starts a bound observability run so gate-wait assertions
// can read the recorded intervals. It lived in the final-audio publisher gate
// test until that orphan adapter (and its test) were removed; the TTS admission
// tests still depend on it.
func boundFinalAudioRun(t *testing.T, runID string) (context.Context, *obs.Run) {
	t.Helper()
	run := obs.NewRunObserver(nil).StartRun(context.Background(), obs.RunInfo{
		RunID: runID, JobID: runID + "-job", JobType: "script.generate", AttemptID: runID + "-attempt",
	})
	require.NotNil(t, run, "run observer returned a nil run")
	t.Cleanup(func() { _ = run.Finish() })
	return obs.WithRun(context.Background(), run), run
}
