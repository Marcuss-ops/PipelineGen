package scriptgeneration

import (
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFinalJobAudioInputRecompilesFixedClipAudioPath(t *testing.T) {
	const clipID = "intro-source-clip"
	const clipPath = "/tmp/materialized-intro-source.mp4"
	intent := capabilityaudio.AudioIntent{
		Mode:                   capabilityaudio.AudioClip,
		ClipAssetID:            clipID,
		SourceDurationUS:       5_000_000,
		TimelineDurationUS:     5_000_000,
		UseOriginalAudio:       true,
		ProtectedOriginalAudio: true,
	}
	clip := &contract.ClipReference{ID: clipID, AudioPath: clipPath, DurationUS: 5_000_000}
	result := contract.GenerateResult{
		Scenes: []contract.Scene{{
			ID:            "intro-clip-01",
			Index:         0,
			DurationUS:    5_000_000,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			FixedPlayback: &scriptpkg.FixedPlaybackPolicy{AudioMode: scriptpkg.FixedPlaybackOriginalClip, UseFullClip: true},
			Clip:          clip,
			Clips:         []*contract.ClipReference{clip},
			Audio:         intent,
			AudioIntents:  []capabilityaudio.AudioIntent{intent},
		}},
		ResolvedScenes: []contract.ResolvedScene{{
			ID: "intro-clip-01", Index: 0, DurationUS: 5_000_000,
			ClipAudioPaths: map[string]string{clipID: ""},
		}},
	}

	input := finalJobAudioInput(result, "it")
	_, _, assets, _, err := scriptaudio.CompileCanonicalAudioPlanAudioOnly(input, "it", capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile audio after final-job projection: %v", err)
	}
	if len(assets) != 1 || assets[0].AssetID != clipID || assets[0].Path != clipPath {
		t.Fatalf("resolved audio assets = %+v, want %s at %s", assets, clipID, clipPath)
	}
}
