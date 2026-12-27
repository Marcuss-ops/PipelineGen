package finaljob

import (
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestFinalJobInputKeepsCertificationArtifacts(t *testing.T) {
	plan := &capabilityaudio.CompiledAudioPlan{Version: capabilityaudio.AudioPlanVersion}
	result := &contract.GenerateResult{}
	result.AudioOutput.AudioPlan = plan
	result.LocalFinalVideo = &contract.LocalFinalVideoArtifact{}

	input := finalJobInputFor(result)
	if input.AudioOutput.AudioPlan != plan {
		t.Fatal("compiled audio plan was dropped from the final-job input; SFX receipt cannot see its events")
	}
	if input.LocalFinalVideo != result.LocalFinalVideo {
		t.Fatal("local final video was dropped from the final-job input; visual evidence cannot run")
	}
}
