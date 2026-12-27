package scripts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestEnsureSubmissionRunCreatesMissingRunIdempotently(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRunRepositoryTestRepo(t)

	require.NoError(t, repo.EnsureSubmissionRun(ctx, "run-outbox-1", "job-outbox-1", "idem-outbox-1"))
	run, err := repo.Get(ctx, "run-outbox-1")
	require.NoError(t, err)
	require.NotNil(t, run)
	require.Equal(t, "job-outbox-1", run.JobID)
	require.Equal(t, "idem-outbox-1", run.Request.IdempotencyKey)
	require.Equal(t, scriptgen.RunStatusPending, run.Status)

	// Second delivery is a no-op and must not duplicate or corrupt the row.
	require.NoError(t, repo.EnsureSubmissionRun(ctx, "run-outbox-1", "job-outbox-1", "idem-outbox-1"))
	run, err = repo.Get(ctx, "run-outbox-1")
	require.NoError(t, err)
	require.NotNil(t, run)
}

func TestEnsureSubmissionRunRepairsJobCorrelationOnExistingRun(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRunRepositoryTestRepo(t)
	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID:           "run-existing-1",
		JobID:        "job-old",
		Status:       scriptgen.RunStatusPending,
		CurrentStage: scriptgen.StageNormalizing,
	}))

	require.NoError(t, repo.EnsureSubmissionRun(ctx, "run-existing-1", "job-new", "idem-1"))
	run, err := repo.Get(ctx, "run-existing-1")
	require.NoError(t, err)
	require.NotNil(t, run)
	require.Equal(t, "job-new", run.JobID)
}
