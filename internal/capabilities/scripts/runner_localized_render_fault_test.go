package scriptgeneration

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"

	retry "github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

func TestLocalizedRenderJoinCountsOneFailureForManyChildErrors(t *testing.T) {
	runner, repo, _, _, _, _ := newTestRunner()
	runID := "run-render-fanout-one-attempt"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Status: RunStatusRunning, CurrentStage: StageRenderingVideo,
	}))

	childErrors := make(chan error, 91)
	for i := 0; i < 91; i++ {
		childErrors <- &retry.TransientInfrastructureError{Err: fmt.Errorf("render child %02d unavailable", i)}
	}
	close(childErrors)
	done := make(chan struct{})
	close(done)

	require.False(t, runner.finishLocalizedRenderJoin(context.Background(), &localizedRenderJoin{
		done: done, errors: childErrors, cancel: func() {}, runID: runID,
		exec:          NewExecutionContext("job-render-fanout-one-attempt", "corr-render-fanout-one-attempt"),
		voiceoverStep: ExecutionStep{StepID: "voiceover-step"},
	}, false), "the fan-out must fail as one execution")

	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, RunStatusFailed, failed.Status)
	require.Equal(t, 1, failed.AttemptCount, "91 child failures are one failed run attempt")
	require.NotNil(t, failed.NextRetryAt, "the primary transient cause should schedule one retry")
	require.Equal(t, "LOCALIZED_RENDER_FAILED", failed.ErrorCode)
	require.Contains(t, failed.ErrorMessage, "render child 90 unavailable", "all child failures remain diagnosable")
}

func TestLocalizedRenderJoinPrefersDeterministicCauseOverTransientSiblings(t *testing.T) {
	runner, repo, _, _, _, _ := newTestRunner()
	runID := "run-render-fanout-deterministic-primary"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Status: RunStatusRunning, CurrentStage: StageRenderingVideo,
	}))

	childErrors := make(chan error, 2)
	childErrors <- &retry.TransientInfrastructureError{Err: fmt.Errorf("temporary renderer outage")}
	childErrors <- fmt.Errorf("invalid fixed-media window")
	close(childErrors)
	done := make(chan struct{})
	close(done)
	runner.finishLocalizedRenderJoin(context.Background(), &localizedRenderJoin{
		done: done, errors: childErrors, cancel: func() {}, runID: runID,
		exec:          NewExecutionContext("job-render-fanout-deterministic-primary", "corr-render-fanout-deterministic-primary"),
		voiceoverStep: ExecutionStep{StepID: "voiceover-step"},
	}, false)

	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, 1, failed.AttemptCount)
	require.Nil(t, failed.NextRetryAt, "a deterministic child cause must stop retries")
	require.True(t, strings.Contains(failed.ErrorMessage, "invalid fixed-media window"))
}

// TestLocalizedRenderIPCFailureIsAttributedAndRetried is the controlled
// fault-injection AUGRENDER-03 was missing. It injects the same shape the
// voiceover render fan-out produces (ErrLocalizedRenderFailure joined with a
// transient IPC timeout) and asserts the durable run records the render stage
// and its own error code, then schedules the next attempt instead of
// attributing the failure to TTS.
func TestLocalizedRenderIPCFailureIsAttributedAndRetried(t *testing.T) {
	runner, repo, _, _, _, _ := newTestRunner()
	ctx := context.Background()
	runID := "run-augrender-03-render-ipc"
	require.NoError(t, repo.Create(ctx, &GenerationRun{
		ID:           runID,
		Status:       RunStatusRunning,
		CurrentStage: StageGeneratingVoiceovers,
	}))

	ipcCause := &retry.TransientInfrastructureError{Err: fmt.Errorf("localized render IPC timeout: %w", context.DeadlineExceeded)}
	runner.SetLocalizedRenderEnqueuer(&recordingLocalizedRenderEnqueuer{err: ipcCause})
	runner.SetAudioRenderOverlap(false)
	req := defaultTestRequest()
	req.Languages = []Language{"en"}
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	newResult := func() *GenerateResult {
		return &GenerateResult{
			Scenes: []Scene{{
				ID: "scene-render", Index: 0, DurationMS: 1000,
				Text:      map[Language]string{"en": "scene narration"},
				Voiceover: map[Language]AudioReference{"en": {ID: "vo-scene-render", Duration: 1}},
				Clip:      &ClipReference{ID: "clip-scene-render", Duration: 1},
			}},
			AudioOutput: AudioOutput{AudioMetrics: &AudioPipelineMetrics{}},
		}
	}
	exec := NewExecutionContext("job-augrender-03-render-ipc", "corr-augrender-03-render-ipc")
	failThroughRenderFanout := func() {
		var renderWg sync.WaitGroup
		renderErrors := make(chan error, 1)
		continued := runner.projectVoiceoverMetrics(
			ctx, ctx, func() {}, runID, req, scriptpkg.ArtifactRoutingContext{}, exec,
			capabilityaudio.AudioModeChunkedVoiceover, newResult(), nil, 0,
			&renderWg, renderErrors, ExecutionStep{StepID: "voiceover-step"}, nil, new(bool),
		)
		require.False(t, continued, "the real render fan-out error consumer must fail the run")
	}
	failThroughRenderFanout()

	failed, err := repo.Get(ctx, runID)
	require.NoError(t, err)
	require.Equal(t, RunStatusFailed, failed.Status)
	require.Equal(t, StageRenderingVideo, failed.FailedStage,
		"a localized render failure must not be attributed to GENERATING_VOICEOVERS")
	require.Equal(t, "LOCALIZED_RENDER_FAILED", failed.ErrorCode)
	require.Equal(t, 1, failed.AttemptCount)
	require.NotNil(t, failed.NextRetryAt, "a transient render IPC failure must schedule the next attempt")
	firstRetry := *failed.NextRetryAt

	// A second attempt fails the same way: the ledger increments the attempt
	// and moves the retry window forward; it never rewrites the stage to TTS.
	// Re-enter the phase as the durable worker does after the retry delay,
	// keeping the attempt counter from the first failure.
	require.NoError(t, repo.UpdateStage(ctx, runID, RunStatusRunning, StageGeneratingVoiceovers))
	failThroughRenderFanout()
	retried, err := repo.Get(ctx, runID)
	require.NoError(t, err)
	require.Equal(t, StageRenderingVideo, retried.FailedStage)
	require.Equal(t, "LOCALIZED_RENDER_FAILED", retried.ErrorCode)
	require.Equal(t, 2, retried.AttemptCount)
	require.NotNil(t, retried.NextRetryAt)
	require.True(t, retried.NextRetryAt.After(firstRetry),
		"retry window must move forward: first=%s second=%s", firstRetry, retried.NextRetryAt)
	require.WithinDuration(t, time.Now().Add(RetryDelay(1)), *retried.NextRetryAt, 2*time.Second)
}
