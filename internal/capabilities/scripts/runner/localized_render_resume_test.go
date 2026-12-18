package runner

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runstate"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestNeedsLocalizedRenderResumeWhenAudioCheckpointPrecedesRenderJoin(t *testing.T) {
	req := contract.GenerateRequest{Render: script.VideoRenderSpec{Enabled: true}}
	result := &contract.GenerateResult{ExpectedRenderCount: 3, LocalizedRenders: []contract.LocalizedRenderResult{{SceneID: "s1"}}}
	if !needsLocalizedRenderResume(req, result, runstate.StagePublishingDocuments) {
		t.Fatal("incomplete localized render set after voiceover must resume its dispatch phase")
	}
	if needsLocalizedRenderResume(req, result, runstate.StageGeneratingVoiceovers) {
		t.Fatal("the owning render phase must not be rewound to itself")
	}
	if needsLocalizedRenderResume(contract.GenerateRequest{}, result, runstate.StagePublishingDocuments) {
		t.Fatal("render-disabled request must not rewind")
	}
}
