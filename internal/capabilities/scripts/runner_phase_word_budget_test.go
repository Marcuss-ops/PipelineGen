package scriptgeneration

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestWordBudgetShortfallRefusesBeforeTTS(t *testing.T) {
	req := contract.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 1_500_000, // 25 minutes
			Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Kind: "narration", TargetWords: 400},
			},
		},
	}
	err := wordBudgetShortfall(req)
	if err == nil {
		t.Fatal("a 400-word narration cannot fill 25 minutes; the gate must refuse before TTS")
	}
	if !strings.Contains(err.Error(), DurationShortfallAtRuntimeCode) {
		t.Fatalf("err = %v, want stable code %s", err, DurationShortfallAtRuntimeCode)
	}
}

func TestWordBudgetShortfallAcceptsSufficientNarration(t *testing.T) {
	req := contract.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 60_000,
			Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Kind: "narration", TargetWords: 240},
			},
		},
	}
	if err := wordBudgetShortfall(req); err != nil {
		t.Fatalf("240 words at 60s is sufficient: %v", err)
	}
}

func TestWordBudgetShortfallIgnoresAbsentContract(t *testing.T) {
	req := contract.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			Segments: []scriptpkg.ScriptSegment{{ID: "s1", Kind: "narration", TargetWords: 10}},
		},
	}
	if err := wordBudgetShortfall(req); err != nil {
		t.Fatalf("no min_duration_ms means no contract to enforce: %v", err)
	}
}
