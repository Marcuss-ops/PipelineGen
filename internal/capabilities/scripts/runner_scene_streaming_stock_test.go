package scriptgeneration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// reversedStreamingTextGenerator completes the scenes in reverse order: scene-2
// first, scene-1, then scene-0. It is the production failure shape (concurrent
// workers finish out of order), reduced to a deterministic fixture.
type reversedStreamingTextGenerator struct {
	scenes []Scene
}

func (g *reversedStreamingTextGenerator) GenerateSceneText(_ context.Context, _ GenerateRequest) ([]Scene, error) {
	return g.scenes, nil
}

func (g *reversedStreamingTextGenerator) GenerateSceneTextStream(ctx context.Context, _ GenerateRequest, emit func(Scene) error) error {
	for i := len(g.scenes) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(g.scenes[i]); err != nil {
			return err
		}
	}
	return nil
}

// TestSceneTextStreaming_OutOfOrderScenesKeepTheirStockBindings pins the
// end-to-end contract behind the bodyOrdinal fix: the runner receives scene-2,
// scene-1, scene-0, yet each scene must carry the stock binding declared for
// its position. The previous arrival counter gave scene-2 position 0, so this
// test fails with a wrong asset or with the declared-index mismatch.
func TestSceneTextStreaming_OutOfOrderScenesKeepTheirStockBindings(t *testing.T) {
	runner, repo, _, _, _, _ := newTestRunner()
	runner.textGen = &reversedStreamingTextGenerator{scenes: defaultTestScenes()}

	req := defaultTestRequest()
	req.ScriptParams.Segments = []scriptpkg.ScriptSegment{
		{ID: "scene-0"},
		{ID: "scene-1"},
		{ID: "scene-2"},
	}
	req.StockBindings = []scriptpkg.StockBindingInput{
		{SegmentID: "scene-0", Index: 0, IndexSet: true, AssetID: "asset-0"},
		{SegmentID: "scene-1", Index: 1, IndexSet: true, AssetID: "asset-1"},
		{SegmentID: "scene-2", Index: 2, IndexSet: true, AssetID: "asset-2"},
	}

	runID := "run-stream-out-of-order-stock"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusPending, CurrentStage: StageNormalizing,
	}))

	runner.Execute(context.Background(), runID, req)

	final := awaitCompletion(t, repo, runID, 5*time.Second)
	require.Equal(t, RunStatusCompleted, final.Status)
	require.NotNil(t, final.Result)
	require.Len(t, final.Result.Scenes, 3)

	want := []string{"asset-0", "asset-1", "asset-2"}
	for i, scene := range final.Result.Scenes {
		require.Equal(t, i, scene.Index, "joined scenes stay in canonical order")
		require.NotNil(t, scene.Stock, "scene %d lost its stock binding", i)
		require.Equal(t, want[i], scene.Stock.AssetID, "scene %d received another scene's stock", i)
	}
}
