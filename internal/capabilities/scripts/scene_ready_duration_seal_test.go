package scriptgeneration

import (
	"testing"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
)

// TestApplySceneVoiceoversSealsDurationBeforeDispatch pins the 2026-12-09
// longform regression: the render of a narration bridge was dispatched while
// the scene still carried DurationMS=0, so it rendered the WHOLE source clip
// instead of the sealed voiceover window — byte-identical to the cutaway of the
// same clip, which then rendered the same plan a second time.
func TestApplySceneVoiceoversSealsDurationBeforeDispatch(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	enq := &recordingLocalizedRenderEnqueuer{}
	runner.SetLocalizedRenderEnqueuer(enq)

	req := defaultTestRequest()
	req.Render = scriptpkg.VideoRenderSpec{
		Enabled:   true,
		Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"},
	}
	c := &sceneReadyCoordinator{runner: runner, runID: "run-bridge-window", req: req}
	scene := contract.Scene{
		ID:    "voce-ponte-01",
		Index: 1,
		Clip:  &contract.ClipReference{ID: "yt_x_1_61_v1"},
		Text:  map[contract.Language]string{"en": "narration"},
	}
	pipeline := sceneLanguagePipeline{
		explicitDurationMS: 0,
		mode:               capabilityaudio.AudioModeCombinedTimeline,
		needsTTS:           true,
	}
	outcomes := []sceneLanguageOutcome{{
		lang:     "en",
		audioRef: contract.AudioReference{ID: "vo-1", Duration: 12.0},
	}}

	require.NoError(t, c.applySceneVoiceovers(&scene, outcomes, pipeline, time.Now()))
	c.dispatchPendingRenders()
	c.renderWg.Wait()

	require.Equal(t, int64(12000), scene.DurationMS, "scene must be sealed before the render fan-out")
	inputs := enq.snapshot()
	require.Len(t, inputs, 1)
	require.Equal(t, int64(12000), inputs[0].MaxDurationMS,
		"the bridge must render its sealed voiceover window, not the whole source clip")
}

func TestApplySceneVoiceoversUsesSourceLanguageDurationForEstimatedWindow(t *testing.T) {
	runner, _, _, _, _, _ := newTestRunner()
	runner.SetLocalizedRenderEnqueuer(&recordingLocalizedRenderEnqueuer{})
	req := defaultTestRequest()
	req.SourceLanguage = "en"
	req.Languages = []contract.Language{"es", "en"}
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true, Subtitles: &scriptpkg.VideoSubtitlesSpec{Enabled: true, Mode: "burn"}}
	c := &sceneReadyCoordinator{runner: runner, runID: "run-source-language-window", req: req}
	scene := contract.Scene{
		ID: "estimated-source-window", Index: 1,
		Clip: &contract.ClipReference{ID: "clip-estimated", DurationUS: 8_000_000, SourceWindowEstimated: true},
		Text: map[contract.Language]string{"en": "source", "es": "traducido"},
	}
	pipeline := sceneLanguagePipeline{mode: capabilityaudio.AudioModeCombinedTimeline, needsTTS: true}
	outcomes := []sceneLanguageOutcome{
		{lang: "es", audioRef: contract.AudioReference{ID: "vo-es", Duration: 1}},
		{lang: "en", audioRef: contract.AudioReference{ID: "vo-en", Duration: 2}},
	}

	require.NoError(t, c.applySceneVoiceovers(&scene, outcomes, pipeline, time.Now()))
	c.dispatchPendingRenders()
	c.renderWg.Wait()
	require.Equal(t, int64(2000), scene.DurationMS, "estimated source window must seal to source-language measured TTS")
}
