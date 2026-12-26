package scriptgeneration

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
)

type visualDurationSource map[string]capabilityaudio.ResolvedAudioAsset

type countingRenderEnqueuer struct{ calls int }

func (e *countingRenderEnqueuer) EnqueueLocalizedRender(context.Context, LocalizedRenderInput) error {
	e.calls++
	return nil
}

func (s visualDurationSource) ResolveAudioAsset(context.Context, string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{}, errors.New("no BGM/SFX asset in this test")
}

func (s visualDurationSource) ResolveClipAudioAsset(_ context.Context, id string) (capabilityaudio.ResolvedAudioAsset, error) {
	asset, ok := s[id]
	if !ok {
		return capabilityaudio.ResolvedAudioAsset{}, errors.New("clip is not in the certified registry")
	}
	return asset, nil
}

// The six 2026-12-21 Villa Milano rows all predate commit 858a02bee (15:40Z).
// This replay uses their exact scene IDs, clip IDs and measured asset extents:
// the pre-TTS guard must certify each one from the registry, never from the
// narration estimate or from the clip ID's embedded timestamps.
func TestVisualSourcePreflightReplaysSixJF01Rows(t *testing.T) {
	cases := []struct {
		scene       string
		clip        string
		physicalMS  int64
		requestedMS int64
	}{
		{"epilogo-finale", "yt_NvN20PiwvMo_44_58_v1", 14_000, 14_000},
		{"clip-description-003", "yt_teE0CHVbf18_2_10_v1", 8_000, 8_000},
		{"clip-description-005", "yt_-ED-FCFYXpA_313_324_v1", 11_000, 11_000},
		{"clip-description-006", "yt_LJetayjy8y4_11_25_v1", 14_000, 14_000},
		{"clip-description-007", "yt_LJetayjy8y4_320_334_v1", 14_000, 14_000},
		{"clip-description-008", "yt_B1j6h4yxVLk_3_17_v1", 14_000, 14_000},
	}
	for _, tc := range cases {
		t.Run(tc.scene, func(t *testing.T) {
			result := &GenerateResult{Scenes: []Scene{{
				ID: tc.scene, DurationMS: tc.requestedMS,
				Clips: []*ClipReference{{
					ID: tc.clip, SourceInMS: 0, SourceOutMS: tc.requestedMS,
					SourceWindowEstimated: true,
				}},
			}}}
			// The historical state is reproduced: no physical duration and an
			// estimated narration window.
			require.ErrorIs(t, validateNarrationVisualCoverage(result.Scenes[0], tc.requestedMS),
				ErrVisualSourceDurationUnverified)

			source := visualDurationSource{tc.clip: {AssetID: tc.clip, VideoDurationUS: tc.physicalMS * 1000}}
			runner, _, _, _, _, _ := newTestRunner()
			runner.SetAudioAssetSource(source)
			require.NoError(t, runner.certifyVisualSourceDurationsBeforeTTS(context.Background(), result))

			clip := result.Scenes[0].Clips[0]
			require.Equal(t, tc.physicalMS*1000, clip.DurationUS)
			require.InDelta(t, float64(tc.physicalMS)/1000, clip.Duration, 0.0001)
			require.NoError(t, validateNarrationVisualCoverage(result.Scenes[0], tc.requestedMS))
		})
	}
}

func TestVisualSourcePreflightNeverDerivesDurationFromTheEstimate(t *testing.T) {
	result := &GenerateResult{Scenes: []Scene{{
		ID: "clip-description-007", DurationMS: 14_000,
		Clips: []*ClipReference{{ID: "yt_LJetayjy8y4_320_334_v1", SourceOutMS: 14_000, SourceWindowEstimated: true}},
	}}}
	runner, _, _, _, _, _ := newTestRunner()
	// No resolver at all: the estimated window must NOT become the asset total.
	err := runner.certifyVisualSourceDurationsBeforeTTS(context.Background(), result)
	require.ErrorIs(t, err, ErrVisualSourceDurationUnverified)
	require.Zero(t, result.Scenes[0].Clips[0].DurationUS)
	require.Zero(t, result.Scenes[0].Clips[0].Duration)
	require.False(t, retry.IsTransient(err))
}

// TestVisualSourcePreflightStopsBeforeTTS is the acceptance proof for zero new
// TTS calls: the phase fails before the voiceover generator can be reached.
func TestVisualSourcePreflightStopsBeforeTTS(t *testing.T) {
	runner, repo, _, _, voiceoverGen, _ := newTestRunner()
	runner.SetLogger(zap.NewNop())
	renderEnq := &countingRenderEnqueuer{}
	runner.SetLocalizedRenderEnqueuer(renderEnq)
	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeCombinedTimeline
	req.Languages = []Language{"en"}
	req.Render = scriptpkg.VideoRenderSpec{Enabled: true}

	runID := "run-visual-source-preflight"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{
		ID: runID, Request: req, Status: RunStatusRunning, CurrentStage: StageGeneratingVoiceovers,
	}))
	result := &GenerateResult{
		Scenes: []Scene{{
			ID: "clip-description-007", Index: 0, DurationMS: 14_000,
			Text:  map[Language]string{"en": "scene narration"},
			Clips: []*ClipReference{{ID: "yt_LJetayjy8y4_320_334_v1", SourceOutMS: 14_000, SourceWindowEstimated: true}},
		}},
		AudioOutput: AudioOutput{AudioMetrics: &AudioPipelineMetrics{}},
	}
	exec := NewExecutionContext("job-visual-source-preflight", "corr-visual-source-preflight")
	ok := runner.runVoiceoverPhase(context.Background(), runID, req, scriptpkg.ArtifactRoutingContext{Project: "test-project"}, exec, -1, result)
	require.False(t, ok)
	require.Equal(t, 0, voiceoverGen.calls(), "no TTS call may follow an uncertified visual source")
	require.Equal(t, 0, renderEnq.calls, "no render may be dispatched for an uncertified scene")
	failed, err := repo.Get(context.Background(), runID)
	require.NoError(t, err)
	require.Equal(t, "VISUAL_SOURCE_DURATION_UNVERIFIED", failed.ErrorCode)
}

// SL-10: the stable code stays intact, but the concrete reason must survive
// the error path so four "epilogue-01" failures are no longer indistinguishable.
func TestVisualSourcePreflightReportsLookupReason(t *testing.T) {
	result := &GenerateResult{Scenes: []Scene{{
		ID: "epilogo-01", DurationMS: 14_000,
		Clips: []*ClipReference{{ID: "yt_missing_asset", SourceOutMS: 14_000, SourceWindowEstimated: true}},
	}}}
	runner := &Runner{}
	err := runner.certifyVisualSourceDurationsBeforeTTS(context.Background(), result)
	require.ErrorIs(t, err, ErrVisualSourceDurationUnverified)
	require.Contains(t, err.Error(), "reason=no audio-asset resolver adapter")
}
