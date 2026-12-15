package finaljob

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFinalJobAudioInputDropsStaleResolvedSceneProjection(t *testing.T) {
	result := contract.GenerateResult{
		Scenes: []contract.Scene{{
			ID:            "intro-clip-01",
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		}},
		ResolvedScenes: []contract.ResolvedScene{{
			ID:             "intro-clip-01",
			ClipAudioPaths: map[string]string{"clip-1": "/stale/clip-1.mp4"},
		}},
	}

	got := FinalJobAudioInput(result, "it")
	if got.ResolvedScenes != nil {
		t.Fatalf("FinalJobAudioInput retained stale resolved scenes: %+v", got.ResolvedScenes)
	}
	if len(got.Scenes) != 1 || got.Scenes[0].ID != "intro-clip-01" {
		t.Fatalf("projected scenes = %+v, want the intro scene preserved", got.Scenes)
	}
}
