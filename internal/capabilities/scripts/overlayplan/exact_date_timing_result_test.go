package overlayplan

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestExactDateResultTimingDiagnosticsFindsPunctuatedYear(t *testing.T) {
	result := &contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "scene-06", Text: map[contract.Language]string{"it": "Nel 1989 avviene l'incontro."},
		Voiceover: map[contract.Language]contract.AudioReference{"it": {Timing: &capabilityaudio.SpeechTimingArtifact{
			Words: []capabilityaudio.SpeechWordTiming{{Text: "1989,", StartUS: 42_000_000}},
		}}},
	}}}
	directive := []scriptpkg.AnimationDirective{{
		Mode: scriptpkg.AnimationDirectiveExact, Target: scriptpkg.AnimationTargetDate,
		SceneRef: "scene-06", Content: "1989",
	}}

	got := exactDateResultTimingDiagnostics(result, "it", directive)
	if !strings.Contains(got, `text_contains=true timing_words=1 matching_words=1 starts_us=[42000000]`) {
		t.Fatalf("diagnostics = %s", got)
	}
}
