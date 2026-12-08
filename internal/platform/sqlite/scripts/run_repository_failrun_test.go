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
