package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func epilogueTestRequest() contract.GenerateRequest {
	return contract.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 30 * 60_000,
			MaxDurationMS: 45 * 60_000,
			Segments: []scriptpkg.ScriptSegment{
				{ID: "epilogo-finale", Kind: "epilogue", TargetWords: 800},
			},
		},
	}
}

// Ticket JOBWASTE-14: a generated epilogue is an ordinary body scene whose
// Role never becomes closing (that role belongs to fixed-media outros only).
// It must still be measured by the epilogue word budget gate.
func TestGeneratedEpilogueIsCountedByKind(t *testing.T) {
	req := epilogueTestRequest()
	scenes := []contract.Scene{{
		ID:   "epilogo-finale",
		Role: scriptpkg.SceneRoleBody,
		Text: map[contract.Language]string{"it": "parola "},
	}}
	// 1000 words exceeds the 30-45 minute ceiling (1350 is max; use a smaller
	// contract to force the breach deterministically).
	req.ScriptParams.MinDurationMS = 30 * 60_000
	req.ScriptParams.MaxDurationMS = 30 * 60_000
	words := ""
	for i := 0; i < 2000; i++ {
		words += "parola "
	}
	scenes[0].Text["it"] = words
	if err := validateGeneratedEpilogueWordBudget(req, scenes); err == nil {
		t.Fatal("a 2000-word generated epilogue must exceed the budget")
	}
}

func TestNoEpilogueSceneDoesNotFail(t *testing.T) {
	req := epilogueTestRequest()
	scenes := []contract.Scene{{
		ID: "body-01", Role: scriptpkg.SceneRoleBody,
		Text: map[contract.Language]string{"it": "testo normale"},
	}}
	if err := validateGeneratedEpilogueWordBudget(req, scenes); err != nil {
		t.Fatalf("a payload without an epilogue scene must not fail this gate: %v", err)
	}
}
