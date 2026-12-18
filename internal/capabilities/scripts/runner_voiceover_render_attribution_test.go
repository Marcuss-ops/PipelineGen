package scriptgeneration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// blockingLocalizedRenderEnqueuer blocks the render call for delay so the test
// can prove the render wall is recorded as localized_render and NOT charged to
// the voiceover stage (ticket #145).
type blockingLocalizedRenderEnqueuer struct {
	delay time.Duration
}

func (e *blockingLocalizedRenderEnqueuer) EnqueueLocalizedRender(_ context.Context, in LocalizedRenderInput) error {
	time.Sleep(e.delay)
	if in.OnRendered != nil {
		return in.OnRendered(LocalizedRenderResult{
			SceneID: in.SceneID, SceneIndex: in.SceneIndex, Language: in.Language,
			ClipID: in.ClipID, Status: "RENDERED", SHA256: "sha-render",
		})
	}
	return nil
}

// TestRunVoiceoverPhaseAttributesRenderWallToLocalizedRender pins that the
// voiceover stage stops before the localized render join: TTS wall stays in
// voiceover and the render fan-out is its own independent localized_render
// stage.
func TestRunVoiceoverPhaseAttributesRenderWallToLocalizedRender(t *testing.T) {
	runner, repo, _, _, voiceoverGen, _ := newTestRunner()
	runner.SetLogger(zap.NewNop())
	runner.SetLocalizedRenderEnqueuer(&blockingLocalizedRenderEnqueuer{delay: 120 * time.Millisecond})
	voiceoverGen.delay = 5 * time.Millisecond
	voiceoverGen.ref.Duration = 1

	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeCombinedTimeline
	req.Languages = []Language{"en"}
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true}
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}

	runID := "run-voiceover-render-attribution"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusRunning, CurrentStage: StageGeneratingVoiceovers,
	}))

	result := &GenerateResult{
		Scenes: []Scene{{
			ID: "scene-0", Index: 0, DurationMS: 1000,
			Text:      map[Language]string{"en": "scene narration"},
			Voiceover: map[Language]AudioReference{"en": {ID: "vo-scene-0", Duration: 1}},
			Clip:      &ClipReference{ID: "clip-scene-0", Duration: 1},
		}},
		AudioOutput: AudioOutput{AudioMetrics: &AudioPipelineMetrics{}},
	}

	run := kernobs.NewRunObserver(nil).StartRun(context.Background(), kernobs.RunInfo{
		JobID: runID, AttemptID: "attempt-1",
	})
	ctx := kernobs.WithRun(context.Background(), run)
	exec := NewExecutionContext("job-voiceover-render", "corr-voiceover-render")

	ok := runner.runVoiceoverPhase(ctx, runID, req, scriptpkg.ArtifactRoutingContext{Project: "test-project"}, exec, -1, result)
	run.Finish()
	if !ok {
		if failed, err := repo.Get(context.Background(), runID); err == nil {
			t.Logf("run failed: status=%s stage=%s code=%s err=%s", failed.Status, failed.FailedStage, failed.ErrorCode, failed.ErrorMessage)
		}
	}
	require.True(t, ok, "voiceover phase must succeed")

	report := run.Report()
	var voiceoverMs, renderMs int64 = -1, -1
	renderIndependent := false
	for _, st := range report.Stages {
		switch st.Name {
		case string(kernobs.StageRunVoiceover):
			voiceoverMs = st.DurationMs
		case string(kernobs.StageLocalizedRender):
			renderMs = st.DurationMs
			renderIndependent = st.Independent
		}
	}
	require.GreaterOrEqual(t, voiceoverMs, int64(0), "voiceover stage must be recorded")
	require.GreaterOrEqual(t, renderMs, int64(100), "localized_render stage must cover the render delay")
	require.True(t, renderIndependent, "localized_render must be marked independent")
	require.Less(t, voiceoverMs, int64(80),
		"voiceover stage (%d ms) must not include the 120 ms render join", voiceoverMs)
}
