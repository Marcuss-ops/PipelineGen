package audio

import (
	"testing"

	"github.com/stretchr/testify/require"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func shortAudioCertificate(t *testing.T) capabilityaudio.SourceAudioCertificate {
	t.Helper()
	cert := capabilityaudio.SourceAudioCertificate{
		Version:            capabilityaudio.SourceAudioCertificateV1,
		AssetID:            "clip-short",
		SHA256:             "sha-audio-short",
		HasAudio:           true,
		StreamIndex:        0,
		SampleRate:         48000,
		Channels:           2,
		TimebaseNum:        1,
		TimebaseDen:        48000,
		DecodedSampleCount: 15 * 48000, // 15 s of decoded audio
		ProbePolicy:        "decode:v1",
	}
	require.NoError(t, cert.Validate())
	return cert
}

func fixedResult(windowInMS, windowOutMS int64, cert capabilityaudio.SourceAudioCertificate) contract.GenerateResult {
	return contract.GenerateResult{
		AudioCertificates: map[string]capabilityaudio.SourceAudioCertificate{cert.AssetID: cert},
		Scenes: []contract.Scene{{
			ID: "scene-last",
			Audio: capabilityaudio.AudioIntent{
				Mode:             capabilityaudio.AudioClip,
				ClipAssetID:      cert.AssetID,
				SourceDurationUS: (windowOutMS - windowInMS) * 1000,
			},
			FixedPlayback: &scriptpkg.FixedPlaybackPolicy{
				AudioMode:   scriptpkg.FixedPlaybackOriginalClip,
				SourceInMS:  windowInMS,
				SourceOutMS: windowOutMS,
			},
		}},
	}
}

// Acceptance: an invalid LAST scene must be refused before localized render
// and audio compile. The gate lives in the canonical compile entry point, so
// every caller (runner, worker, CLI) gets the same refusal.
func TestFixedAudioGateBlocksCompileBeforeAnyWork(t *testing.T) {
	result := fixedResult(15_000, 16_000, shortAudioCertificate(t)) // 1 s past the 15 s source
	_, _, _, err := CompileCanonicalAudioPlan(result, "it", capabilityaudio.DefaultAudioProfile())
	require.Error(t, err)
	require.Contains(t, err.Error(), "fixed audio gate refused")
	require.Contains(t, err.Error(), "clip-short")
}

func TestFixedAudioGateAcceptsWindowInsideCertifiedSamples(t *testing.T) {
	result := fixedResult(9_000, 14_000, shortAudioCertificate(t))
	receipt, err := ValidateFixedAudioCertificates(result, true)
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Len(t, receipt.Windows, 1)
	require.Equal(t, int64(9_000*48), receipt.Windows[0].StartSample)
	require.Equal(t, int64(14_000*48), receipt.Windows[0].EndSample)
	require.Equal(t, "sha-audio-short", receipt.Windows[0].SourceSHA256)
}

func TestFixedAudioGateShadowModeWithoutCertificates(t *testing.T) {
	result := fixedResult(15_000, 16_000, shortAudioCertificate(t))
	result.AudioCertificates = nil
	receipt, err := ValidateFixedAudioCertificates(result, true)
	require.NoError(t, err)
	require.Nil(t, receipt)
}

func TestFixedAudioGateRejectsNoAudioStream(t *testing.T) {
	cert := shortAudioCertificate(t)
	cert.HasAudio = false
	cert.StreamIndex = -1
	cert.SampleRate = 0
	cert.DecodedSampleCount = 0
	result := fixedResult(0, 5_000, cert)
	_, err := ValidateFixedAudioCertificates(result, true)
	require.Error(t, err)
	require.Contains(t, err.Error(), "no_audio_stream")
}
