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
	join := runner.takeLocalizedRenderJoin(runID)
	if !ok {
		if failed, err := repo.Get(context.Background(), runID); err == nil {
			t.Logf("run failed: status=%s stage=%s code=%s err=%s", failed.Status, failed.FailedStage, failed.ErrorCode, failed.ErrorMessage)
		}
	}
	require.True(t, ok, "voiceover phase must succeed")
	require.NotNil(t, join, "overlap mode must return a deferred localized-render join")
	require.True(t, runner.finishLocalizedRenderJoin(ctx, join, false), "render join must complete")
	run.Finish()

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

// A late scene that fails the measured post-TTS source-coverage gate must
// prevent every render submission in the batch, including earlier valid
// scenes whose TTS already completed.
func TestRunVoiceoverPhaseLateInvalidSceneSubmitsZeroLocalizedRenders(t *testing.T) {
	runner, repo, _, _, voiceoverGen, _ := newTestRunner()
	enq := &recordingLocalizedRenderEnqueuer{}
	runner.SetLocalizedRenderEnqueuer(enq)
	voiceoverGen.ref.Duration = 1
	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeCombinedTimeline
	req.Languages = []Language{"en"}
	req.Render.Enabled = true
	req.Render.Subtitles = &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}
	runID := "run-late-invalid-no-render-submit"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusRunning, CurrentStage: StageGeneratingVoiceovers,
	}))
	result := &GenerateResult{Scenes: []Scene{
		{ID: "scene-valid", Index: 0, Text: map[Language]string{"en": "valid"}, Clip: &ClipReference{ID: "clip-valid", DurationUS: 2_000_000, SourceWindowEstimated: true}},
		{ID: "scene-invalid-final", Index: 1, Text: map[Language]string{"en": "too long for source"}, Clip: &ClipReference{ID: "clip-short", DurationUS: 500_000, SourceWindowEstimated: true}},
	}}

	ok := runner.runVoiceoverPhase(context.Background(), runID, req,
		scriptpkg.ArtifactRoutingContext{Project: "test-project"},
		NewExecutionContext("job-late-invalid", "corr-late-invalid"), -1, result)
	require.False(t, ok, "the final scene's measured coverage failure must fail the voiceover phase")
	require.Empty(t, enq.snapshot(), "no localized render may be submitted before all batch TTS gates pass")
}

func TestStageOverlapMillisecondsUsesSiblingWallIntersection(t *testing.T) {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	report := &kernobs.RunReport{Stages: []kernobs.StageReport{
		{Name: string(kernobs.StageLocalizedRender), Independent: true, StartedAt: base, FinishedAt: base.Add(90 * time.Second)},
		{Name: string(kernobs.StageRunAudioCompile), Independent: true, StartedAt: base.Add(30 * time.Second), FinishedAt: base.Add(150 * time.Second)},
	}}
	if got := stageOverlapMilliseconds(report, string(kernobs.StageLocalizedRender), string(kernobs.StageRunAudioCompile)); got != 60_000 {
		t.Fatalf("overlap = %dms, want 60000ms", got)
	}
	if got := stageOverlapMilliseconds(report, "missing", string(kernobs.StageRunAudioCompile)); got != 0 {
		t.Fatalf("missing-stage overlap = %dms, want 0", got)
	}
}
