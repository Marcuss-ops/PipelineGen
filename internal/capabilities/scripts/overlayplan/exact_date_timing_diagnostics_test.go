package overlayplan

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	overlayplan "github.com/Marcuss-ops/PipelineGen/internal/kernel/overlayplan"
)

func TestExactDateTimingDiagnosticsReportsWireTimingAtCompilerBoundary(t *testing.T) {
	request := overlayplan.V2Request{
		Canvas: overlayplan.Canvas{AnimationDirectives: []json.RawMessage{
			json.RawMessage(`{"mode":"exact","target":"date","scene_ref":"scene-06","content":"1989"}`),
		}},
		Scenes: []overlayplan.Scene{{
			ID: "scene-06", Text: "Nel 1989 avviene l'incontro.",
			Voiceover: &overlayplan.Voiceover{Timing: &overlayplan.Timing{Words: []overlayplan.WordTiming{
				{Text: "Nel", StartUS: 10, EndUS: 20},
				{Text: "1989,", StartUS: 20, EndUS: 30},
			}}},
		}},
	}

	got := exactDateTimingDiagnostics(request)
	require.JSONEq(t, `[{"scene":"scene-06","content":"1989","text_contains":true,"timing_present":true,"word_count":2,"matching_words":1,"matching_starts_us":[20]}]`, got)
}
