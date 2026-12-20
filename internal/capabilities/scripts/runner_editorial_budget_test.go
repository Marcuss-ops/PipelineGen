package scriptgeneration

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestValidateGeneratedEpilogueWordBudgetUsesFinalClosingText(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "it", ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 35 * 60_000, MaxDurationMS: 50 * 60_000}}
	closing := contract.Scene{ID: "outro-final", Role: scriptpkg.SceneRoleClosing, Text: map[contract.Language]string{"it": strings.TrimSpace(strings.Repeat("parola ", scriptpkg.LongformEpilogueMaxWords+1))}}
	err := validateGeneratedEpilogueWordBudget(req, []contract.Scene{closing})
	if err == nil || !strings.Contains(err.Error(), "EPILOGUE_WORD_BUDGET_EXCEEDED") {
		t.Fatalf("over-budget generated closing text error = %v", err)
	}
}

func TestValidateGeneratedEpilogueWordBudgetIgnoresBodyAndShortform(t *testing.T) {
	req := GenerateRequest{SourceLanguage: "it", ScriptParams: scriptpkg.ScriptSpec{MinDurationMS: 10 * 60_000, MaxDurationMS: 20 * 60_000}}
	tooLong := strings.TrimSpace(strings.Repeat("parola ", scriptpkg.LongformEpilogueMaxWords+1))
	scenes := []contract.Scene{{ID: "body", Role: scriptpkg.SceneRoleBody, Text: map[contract.Language]string{"it": tooLong}}}
	if err := validateGeneratedEpilogueWordBudget(req, scenes); err != nil {
		t.Fatalf("shortform/body text must not use longform closing cap: %v", err)
	}
}
