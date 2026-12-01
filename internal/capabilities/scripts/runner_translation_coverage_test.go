package scriptgeneration

import (
	"context"
	"testing"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/stretchr/testify/require"
)

func translationCoverageRequest() GenerateRequest {
	return GenerateRequest{SourceLanguage: "en", Languages: []Language{"en", "it"}}
}

func TestValidateTranslationCoverageAcceptsTranslatedScenes(t *testing.T) {
	result := &GenerateResult{Scenes: []Scene{{
		ID:   "scene-1",
		Text: map[Language]string{"en": "A source sentence long enough to compare.", "it": "Una frase sorgente abbastanza lunga da confrontare."},
	}}}
	require.NoError(t, validateTranslationCoverage(result, translationCoverageRequest()))
}

func TestValidateTranslationCoverageRejectsMissingTarget(t *testing.T) {
	result := &GenerateResult{Scenes: []Scene{{
		ID:   "scene-1",
		Text: map[Language]string{"en": "A source sentence long enough to compare."},
	}}}
	err := validateTranslationCoverage(result, translationCoverageRequest())
	require.ErrorIs(t, err, ErrTranslationIncomplete)
	require.Contains(t, err.Error(), "missing it translation")
}

func TestValidateTranslationCoverageRejectsSourceEcho(t *testing.T) {
	const source = "A source sentence long enough to compare."
	result := &GenerateResult{Scenes: []Scene{{
		ID:   "scene-1",
		Text: map[Language]string{"en": source, "it": source},
	}}}
	err := validateTranslationCoverage(result, translationCoverageRequest())
	require.ErrorIs(t, err, ErrTranslationIncomplete)
	require.Contains(t, err.Error(), "identical to the en source")
}

func TestValidateTranslationCoverageAllowsSameBaseRegionalVariant(t *testing.T) {
	const source = "Este texto em português brasileiro já está na variante pedida."
	result := &GenerateResult{Scenes: []Scene{{
		ID:   "scene-1",
		Text: map[Language]string{"pt": source, "pt-BR": source},
	}}}
	req := GenerateRequest{SourceLanguage: "pt", Languages: []Language{"pt-BR"}}
	require.NoError(t, validateTranslationCoverage(result, req))
}

// TestTranslationPhaseFailsWhenTargetIsSourceEcho proves the postcondition is
// wired into the durable phase, not only unit-tested in isolation.
func TestTranslationPhaseFailsWhenTargetIsSourceEcho(t *testing.T) {
	runner, repo, textGen, translator, _, _ := newTestRunner()
	textGen.scenes = []Scene{{
		ID:   "scene-0",
		Text: map[Language]string{"en": "A source sentence long enough to compare."},
	}}
	translator.translate = func(_ context.Context, in TranslationInput) (string, error) {
		return in.SourceText, nil
	}
	req := defaultTestRequest()
	req.Audio = capabilityaudio.AudioModeNone
	req.Project = ""
	runID := "run-translation-echo"
	require.NoError(t, repo.Create(context.Background(), &GenerationRun{ID: runID, Request: req, Status: RunStatusPending, CurrentStage: StageNormalizing}))

	runner.Execute(context.Background(), runID, req)
	run := awaitCompletion(t, repo, runID, time.Second)
	require.Equal(t, RunStatusFailed, run.Status)
}

func TestTranslationPhaseCopiesSameBaseRegionalVariantWithoutProviderCall(t *testing.T) {
	ctx := context.Background()
	runner, repo, _, translator, _, _ := newTestRunner()
	const runID = "run-translation-regional-variant"
	req := GenerateRequest{SourceLanguage: "pt", Languages: []Language{"pt-BR"}}
	require.NoError(t, repo.Create(ctx, &GenerationRun{ID: runID, Request: req, Status: RunStatusPending, CurrentStage: StageNormalizing}))
	const source = "Este texto em português brasileiro já está na variante pedida."
	result := &GenerateResult{Scenes: []Scene{{ID: "scene-1", Index: 0, Text: map[Language]string{"pt": source}}}}

	require.True(t, runner.runTranslationPhase(ctx, runID, req, NewExecutionContext(runID, "regional"), -1, result))
	require.Equal(t, source, result.Scenes[0].Text["pt-BR"])
	require.Zero(t, translator.callCounts["scene-1"], "same-base regional variants must not call the translator")
}
