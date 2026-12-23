package scripts

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

// TestFailRunClosesTerminalFailure pins ticket audit-lean-180/03: a terminal
// failure must stamp finished_at, otherwise the ledger cannot distinguish a
// failed run from one still in flight (174 such rows existed on 2026-12-07).
func TestFailRunClosesTerminalFailure(t *testing.T) {
	ctx := context.Background()
	repo, db := newRunRepositoryTestRepo(t)
	runID := "run-failrun-terminal"
	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID: runID, Status: scriptgen.RunStatusRunning, CurrentStage: scriptgen.StageGeneratingVoiceovers,
	}))

	require.NoError(t, repo.FailRun(ctx, scriptgen.FailRunInput{
		RunID: runID, FailedStage: scriptgen.StageGeneratingVoiceovers,
		ErrorCode: "PROVIDER_TIMEOUT", ErrorMessage: "provider hung", AttemptCount: 1,
	}))

	var finished sql.NullString
	require.NoError(t, db.QueryRow(`SELECT finished_at FROM run_observability WHERE run_id=?`, runID).Scan(&finished))
	require.True(t, finished.Valid && finished.String != "",
		"a terminal failure must close the run window")

	// The durable submission attempt (attempt_id = run_id + ":script") must
	// close with the same terminal verdict; otherwise it stays RUNNING forever
	// and the recovery/lease logic sees an active attempt for a failed run.
	var attemptStatus, attemptCode string
	var attemptFinished sql.NullString
	require.NoError(t, db.QueryRow(`SELECT status, error_code, finished_at FROM job_attempts WHERE attempt_id=?`, runID+":script").Scan(&attemptStatus, &attemptCode, &attemptFinished))
	require.Equal(t, "FAILED", attemptStatus)
	require.Equal(t, "PROVIDER_TIMEOUT", attemptCode)
	require.True(t, attemptFinished.Valid && attemptFinished.String != "",
		"a terminal failure must close the durable attempt")
}

// TestFailRunLeavesRetryOpen pins the other half: a failure with a retry
// scheduled is not terminal, so it must NOT stamp finished_at.
func TestFailRunLeavesRetryOpen(t *testing.T) {
	ctx := context.Background()
	repo, db := newRunRepositoryTestRepo(t)
	runID := "run-failrun-retry"
	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID: runID, Status: scriptgen.RunStatusRunning, CurrentStage: scriptgen.StageGeneratingVoiceovers,
	}))
	next := time.Now().UTC().Add(time.Minute)

	require.NoError(t, repo.FailRun(ctx, scriptgen.FailRunInput{
		RunID: runID, FailedStage: scriptgen.StageGeneratingVoiceovers,
		ErrorCode: "TRANSIENT", ErrorMessage: "retry later", AttemptCount: 1,
		NextRetryAt: &next,
	}))

	var finished sql.NullString
	require.NoError(t, db.QueryRow(`SELECT finished_at FROM run_observability WHERE run_id=?`, runID).Scan(&finished))
	require.False(t, finished.Valid, "a run with a scheduled retry must stay open")
}

// TestFailRunIsIdempotentAcrossStageUpdates pins JOBWASTE-05: a stage update
// that moved updated_at used to make the terminal FailRun a lost transition,
// leaving the run FAILED with no error (NO_ERROR_CODE). The failure verdict
// must land even after a concurrent UpdateStage, and a second FailRun must be
// an accepted no-op instead of an error.
func TestFailRunIsIdempotentAcrossStageUpdates(t *testing.T) {
	ctx := context.Background()
	repo, db := newRunRepositoryTestRepo(t)
	runID := "run-failrun-idempotent"
	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID: runID, Status: scriptgen.RunStatusRunning, CurrentStage: scriptgen.StageGeneratingVoiceovers,
	}))
	// A concurrent heartbeat/stage update changes updated_at.
	require.NoError(t, repo.UpdateStage(ctx, runID, scriptgen.RunStatusRunning, scriptgen.StageCompilingAudio))

	require.NoError(t, repo.FailRun(ctx, scriptgen.FailRunInput{
		RunID: runID, FailedStage: scriptgen.StageCompilingAudio,
		ErrorCode: "DURATION_SHORTFALL_AT_RUNTIME", ErrorMessage: "too short", AttemptCount: 1,
	}))
	var code, msg string
	require.NoError(t, db.QueryRow(`SELECT error_code, error FROM run_observability WHERE run_id=?`, runID).Scan(&code, &msg))
	require.Equal(t, "DURATION_SHORTFALL_AT_RUNTIME", code)
	require.Equal(t, "too short", msg)

	// A second terminal failure with the same verdict must be a no-op.
	require.NoError(t, repo.FailRun(ctx, scriptgen.FailRunInput{
		RunID: runID, FailedStage: scriptgen.StageCompilingAudio,
		ErrorCode: "DURATION_SHORTFALL_AT_RUNTIME", ErrorMessage: "too short", AttemptCount: 1,
	}))
	require.NoError(t, db.QueryRow(`SELECT error_code FROM run_observability WHERE run_id=?`, runID).Scan(&code))
	require.Equal(t, "DURATION_SHORTFALL_AT_RUNTIME", code)
}

// TestUpdateStageRefusesFailedWithoutFacts pins the silent-FAILED path: the
// stage-only writer has no error facts, so it must refuse RunStatusFailed.
func TestUpdateStageRefusesFailedWithoutFacts(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRunRepositoryTestRepo(t)
	runID := "run-updatestage-failed"
	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID: runID, Status: scriptgen.RunStatusRunning, CurrentStage: scriptgen.StageGeneratingVoiceovers,
	}))
	err := repo.UpdateStage(ctx, runID, scriptgen.RunStatusFailed, scriptgen.StageFailed)
	require.Error(t, err, "UpdateStage must refuse a FAILED transition without failure facts")
}
