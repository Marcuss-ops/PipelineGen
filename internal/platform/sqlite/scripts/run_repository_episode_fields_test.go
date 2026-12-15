package scripts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 14: the episode identity fields stamped on a run survive the
// checkpoint roundtrip (Create -> Get) unchanged.
func TestRunRepositoryEpisodeFieldsRoundtrip(t *testing.T) {
	ctx := context.Background()
	repo, _ := newRunRepositoryTestRepo(t)

	require.NoError(t, repo.Create(ctx, &scriptgen.GenerationRun{
		ID:                   "run_episode_fields",
		JobID:                "job-episode-fields",
		Request:              scriptgen.GenerateRequest{IdempotencyKey: "ep_key"},
		Status:               scriptgen.RunStatusPending,
		CurrentStage:         scriptgen.StageNormalizing,
		EpisodeID:            "garlasco:ep01",
		EpisodeRevision:      "2",
		AttemptKind:          scriptpkg.AttemptKindEditorialRevision,
		AttemptNumber:        3,
		IdempotencyKeySource: "episode",
	}))

	got, err := repo.Get(ctx, "run_episode_fields")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "garlasco:ep01", got.EpisodeID)
	require.Equal(t, "2", got.EpisodeRevision)
	require.Equal(t, scriptpkg.AttemptKindEditorialRevision, got.AttemptKind)
	require.Equal(t, 3, got.AttemptNumber)
	require.Equal(t, "episode", got.IdempotencyKeySource)
}
