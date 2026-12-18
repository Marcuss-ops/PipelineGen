package scriptgeneration

import (
	"context"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
)

func TestStreamingSceneReadyLateInvalidTTSSubmitsZeroRenders(t *testing.T) {
	runner, _, _, _, voiceoverGen, _ := newTestRunner()
	enq := &recordingLocalizedRenderEnqueuer{}
	runner.SetLocalizedRenderEnqueuer(enq)
	voiceoverGen.ref.Duration = 1

	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeCombinedTimeline
	req.Languages = []Language{"en"}
	req.Render.Enabled = true
	c := newSceneReadyCoordinator(context.Background(), runner, "run-stream-global-render-gate", req,
		scriptpkg.ArtifactRoutingContext{Project: "test-project"}, ExecutionContext{})
	scenes := []Scene{
		{ID: "scene-valid-first", Index: 0, Text: map[Language]string{"en": "valid"}, Clip: &ClipReference{ID: "clip-valid", DurationUS: 2_000_000, SourceWindowEstimated: true}},
		{ID: "scene-invalid-last", Index: 1, Text: map[Language]string{"en": "invalid"}, Clip: &ClipReference{ID: "clip-short", DurationUS: 500_000, SourceWindowEstimated: true}},
	}
	for _, scene := range scenes {
		c.submit(scene)
	}

	_, _, _, err := c.wait(context.Background(), scenes)
	require.Error(t, err, "the last scene's post-TTS coverage gate must fail")
	require.Empty(t, enq.snapshot(), "streaming must submit no render until every scene passes its gate")
}
