package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func phraseEnv(maxOverlays int, bindings ...scriptpkg.StockBindingInput) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{
		FinalJob: true,
		Items: []scriptpkg.GenerationItemV2{{
			ID:                  "item-1",
			MaxOverlaysPerScene: maxOverlays,
			Output:              scriptpkg.OutputSpec{StockBindings: bindings},
		}},
	}
}

func TestPhraseOnlySceneWithMultipleOverlaysIsRefused(t *testing.T) {
	findings := SubmissionErrors(phraseEnv(3))
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "PHRASE_VISUAL_AMBIGUOUS") {
		t.Fatalf("findings = %v, want PHRASE_VISUAL_AMBIGUOUS", findings)
	}
}

func TestPhraseSceneWithBaseVisualOrCeilingOneIsAccepted(t *testing.T) {
	withBase := SubmissionErrors(phraseEnv(3, scriptpkg.StockBindingInput{FolderID: "drive-folder-1"}))
	if strings.Contains(strings.Join(withBase, "\n"), "PHRASE_VISUAL_AMBIGUOUS") {
		t.Fatalf("base visual refused: %v", withBase)
	}
	ceilingOne := SubmissionErrors(phraseEnv(1))
	if strings.Contains(strings.Join(ceilingOne, "\n"), "PHRASE_VISUAL_AMBIGUOUS") {
		t.Fatalf("ceiling=1 refused: %v", ceilingOne)
	}
}

func TestPhraseAmbiguityDoesNotApplyToNonFinalPayloads(t *testing.T) {
	env := phraseEnv(3)
	env.FinalJob = false
	if strings.Contains(strings.Join(SubmissionErrors(env), "\n"), "PHRASE_VISUAL_AMBIGUOUS") {
		t.Fatalf("non-final payload refused")
	}
}
