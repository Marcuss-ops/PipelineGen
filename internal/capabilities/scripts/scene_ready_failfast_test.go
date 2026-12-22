package scriptgeneration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type sceneReadyFailingRenderEnqueuer struct {
	err   error
	calls int
}

func (e *sceneReadyFailingRenderEnqueuer) EnqueueLocalizedRender(context.Context, LocalizedRenderInput) error {
	e.calls++
	return e.err
}

// TestVoiceoverPhaseFailsParentOnRenderEnqueueError is the parent-visible
// half of SG-11: the first render enqueue refusal reaches the durable run with
// a stable code, an explanatory message and no automatic retry schedule.
func TestVoiceoverPhaseFailsParentOnRenderEnqueueError(t *testing.T) {
	runner, repo, _, _, voiceoverGen, _ := newTestRunner()
	runner.SetLogger(zap.NewNop())
	voiceoverGen.ref.Duration = 1
	enqueuer := &sceneReadyFailingRenderEnqueuer{err: errors.New(
		`duplicate scene id "finaljob-post-segment-clip-description-001"`)}
	runner.SetLocalizedRenderEnqueuer(enqueuer)

	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeCombinedTimeline
	req.Languages = []Language{"en"}
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	runID := "run-render-enqueue-parent"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusRunning, CurrentStage: StageGeneratingVoiceovers,
	}))
	result := &GenerateResult{
		Scenes: []Scene{{
			ID: "scene-0", Index: 0, DurationMS: 14_000,
			Text:      map[Language]string{"en": "scene narration"},
			Voiceover: map[Language]AudioReference{"en": {ID: "vo-scene-0", Duration: 1}},
			Clip:      &ClipReference{ID: "clip-0", DurationUS: 14_000_000},
			Clips:     []*ClipReference{{ID: "clip-0", DurationUS: 14_000_000}},
		}},
		AudioOutput: AudioOutput{AudioMetrics: &AudioPipelineMetrics{}},
	}
	exec := NewExecutionContext("job-render-enqueue-parent", "corr-render-enqueue-parent")

	phaseOK := runner.runVoiceoverPhase(context.Background(), runID, req,
		scriptpkg.ArtifactRoutingContext{Project: "test-project"}, exec, -1, result)
	require.True(t, phaseOK, "overlap mode defers the render join")
	join := runner.takeLocalizedRenderJoin(runID)
	require.NotNil(t, join, "render work must be outstanding")
	require.False(t, runner.finishLocalizedRenderJoin(context.Background(), join, false))
	require.Positive(t, enqueuer.calls, "the failing enqueue must have been attempted")
	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, "LOCALIZED_RENDER_ENQUEUE_FAILED", failed.ErrorCode)
	require.Contains(t, failed.ErrorMessage, "duplicate scene id")
	require.Nil(t, failed.NextRetryAt, "a deterministic enqueue verdict must not schedule a replay")
}

// TestSceneReadyStopsDispatchOnFirstEnqueueFailure is the SG-11 concurrency
// acceptance case: five render units are queued, the first one is refused with
// a deterministic duplicate-scene verdict, and neither the remaining units nor
// a bare context.Canceled may reach the parent. The FIRST cause is returned.
func TestSceneReadyStopsDispatchOnFirstEnqueueFailure(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	enqueuer := &sceneReadyFailingRenderEnqueuer{err: errors.New(`duplicate scene id "finaljob-post-segment-clip-description-001"`)}
	runner.SetLocalizedRenderEnqueuer(enqueuer)

	req := defaultTestRequest()
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true}
	coordinator := newSceneReadyCoordinator(context.Background(), runner, "run-failfast", req,
		scriptpkg.ArtifactRoutingContext{Project: "test-project"}, ExecutionContext{})
	for i := 0; i < 5; i++ {
		coordinator.pendingRenders = append(coordinator.pendingRenders, pendingSceneLocalizedRender{
			sceneIndex: i,
			language:   "it",
			input: LocalizedRenderInput{
				RunID: "run-failfast", SceneID: "clip-description-001", SceneIndex: i,
				Language: "it", ClipID: "yt_clip", Render: req.Render,
			},
		})
	}

	started := time.Now()
	_, _, _, err := coordinator.wait(context.Background(), nil)
	require.Error(t, err)
	require.Less(t, time.Since(started), 2*time.Second, "the first definitive failure must end the barrier without a timeout")
	require.ErrorIs(t, err, ErrSceneReadyRenderEnqueueFailed)
	require.Contains(t, err.Error(), "duplicate scene id")
	require.Equal(t, 1, enqueuer.calls, "no render may be dispatched after the first definitive refusal")
	require.Equal(t, "LOCALIZED_RENDER_ENQUEUE_FAILED", deriveErrorCode(err, StageRenderingVideo))
}
