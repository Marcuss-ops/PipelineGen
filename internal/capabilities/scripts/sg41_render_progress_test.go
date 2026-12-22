package scriptgeneration

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// sg41FixedScene has two bound clips and captions, so one fixed-media launch
// must dispatch len(clips) * len(languages) units and bind exactly that many
// terminal sinks.
func sg41FixedScene() Scene {
	return Scene{
		ID:            "intro-sg41",
		Index:         0,
		DurationUS:    3_000_000,
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Role:          scriptpkg.SceneRoleOpening,
		Text:          map[Language]string{"it": "Benvenuti"},
		Clips: []*contract.ClipReference{
			{ID: "yt_sg41_a"}, {ID: "yt_sg41_b"},
		},
	}
}

func sg41RenderRequest() GenerateRequest {
	req := GenerateRequest{SourceLanguage: "it", Languages: []Language{"en"}}
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	return req
}

// TestSG41FixedMediaDispatchIsSingleSourceOfTruth pins acceptance criterion
// 1+2: the duplicate `units * langs` estimate is gone and the counter grows
// exactly once per bound terminal sink. Before the fix this test saw 12
// dispatches for 6 terminal callbacks.
func TestSG41FixedMediaDispatchIsSingleSourceOfTruth(t *testing.T) {
	req := sg41RenderRequest()
	scene := sg41FixedScene()
	c := &sceneReadyCoordinator{
		runner: &Runner{log: zap.NewNop()},
		req:    req,
	}

	c.launchFixedMediaRenderNow(scene)
	c.renderWg.Wait()

	want := len(RenderUnitsForScene(scene)) * len(fixedRenderLanguages(req, scene))
	require.Greater(t, want, 0)
	assert.Equal(t, want, c.rendersDispatched, "one dispatch counter increment per render unit")
	assert.Len(t, c.failures, want, "one terminal callback per render unit")
	assert.Empty(t, c.rendered)

	snap := c.renderProgressSnapshot()
	assert.Equal(t, want, snap.Failed)
	assert.Equal(t, want, snap.Terminal())
	assert.GreaterOrEqual(t, snap.Total, want)
}

// TestSG41PlannedTotalCoversWholeFanOut pins acceptance criterion 3: the
// denominator is the whole intro+body matrix as soon as the barrier opens,
// not the five intro units visible at the first heartbeat.
func TestSG41PlannedTotalCoversWholeFanOut(t *testing.T) {
	req := sg41RenderRequest()
	intro := sg41FixedScene()
	body := Scene{
		ID: "body-sg41", Index: 1,
		Clip: &contract.ClipReference{ID: "yt_sg41_body"},
		Text: map[Language]string{"it": "Corpo"},
	}
	scenes := []Scene{intro, body}
	c := newWaitObserverTestCoordinator(nil)
	c.req = req

	_, _, _, _ = c.wait(context.Background(), scenes)

	want := expectedRenderUnits(req, scenes)
	assert.Equal(t, want, c.plannedRenders)
	snap := c.renderProgressSnapshot()
	assert.Equal(t, want, snap.Total, "the initial denominator must cover intro and body")
}

// TestSG41StructuredRenderProjection pins the four structured fields and the
// readable detail required by SG-41.
func TestSG41StructuredRenderProjection(t *testing.T) {
	progress := &recordingProgressSink{}
	stage := &recordingJobStageSink{}
	r := &Runner{jobProgressSink: progress, log: zap.NewNop()}
	r.SetJobStageSink(stage)
	r.bindJobStage("run-sg41", "job-sg41")

	r.writeRenderProgress(context.Background(), "run-sg41", renderProgressSnapshot{
		Completed: 38, Reused: 12, Failed: 0, Total: 124,
	})

	rec := stage.last()
	assert.Equal(t, "50/124 (cache 12, fail 0)", rec.Detail)
	require.NotNil(t, progress.last)
	assert.Equal(t, 38, progress.last["completed"])
	assert.Equal(t, 12, progress.last["reused"])
	assert.Equal(t, 0, progress.last["failed"])
	assert.Equal(t, 124, progress.last["total"])
	assert.Equal(t, 50, progress.last["terminal"])
}

// TestSG41ProjectionNeverClaimsCompletedAboveTotal pins acceptance criterion
// 4 at the durable projection: even a corrupt snapshot coming from a caller
// is clamped before it reaches jobs.current_detail or a progress event.
func TestSG41ProjectionNeverClaimsCompletedAboveTotal(t *testing.T) {
	progress := &recordingProgressSink{}
	stage := &recordingJobStageSink{}
	r := &Runner{jobProgressSink: progress, log: zap.NewNop()}
	r.SetJobStageSink(stage)
	r.bindJobStage("run-sg41-clamp", "job-sg41-clamp")

	r.writeRenderProgress(context.Background(), "run-sg41-clamp", renderProgressSnapshot{
		Completed: 169, Total: 5,
	})

	assert.Equal(t, "169/169 (cache 0, fail 0)", stage.last().Detail)
	require.NotNil(t, progress.last)
	assert.Equal(t, 169, progress.last["total"])
	assert.LessOrEqual(t, progress.last["completed"].(int), progress.last["total"].(int))
}

// TestSG41ResultSnapshotSeparatesCacheHits pins the other projection used by
// the runner: cache hits must not be counted as freshly rendered units.
func TestSG41ResultSnapshotSeparatesCacheHits(t *testing.T) {
	result := &GenerateResult{ExpectedRenderCount: 3}
	result.LocalizedRenders = []LocalizedRenderResult{
		{SceneID: "a", Reused: true},
		{SceneID: "b"},
	}
	result.LocalizedRenderFailures = []LocalizedRenderFailure{{SceneID: "c", ErrorCode: "X"}}

	snap := localizedRenderProgressSnapshotLocked(result)
	assert.Equal(t, 1, snap.Completed)
	assert.Equal(t, 1, snap.Reused)
	assert.Equal(t, 1, snap.Failed)
	assert.Equal(t, 3, snap.Total)
	assert.Equal(t, 3, snap.Terminal())
}
