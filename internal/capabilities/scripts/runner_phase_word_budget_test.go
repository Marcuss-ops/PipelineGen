package scriptgeneration

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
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

// TestWordBudgetShortfallCountsFinalJobPostSegmentCodas pins the v22
// regression: a final job whose narration alone is shorter than
// min_duration_ms must count the post-segment codas that the builder
// materializes as fixed-media audio scenes (v21 grew to 2 571 s this way).
func TestWordBudgetShortfallCountsFinalJobPostSegmentCodas(t *testing.T) {
	req := contract.GenerateRequest{
		FinalJob:       true,
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 1_800_000,
			Segments: []scriptpkg.ScriptSegment{
				{ID: "s1", Kind: "narration", TargetWords: 2300},
			},
		},
	}
	req.MediaPlan.PostSegments = []mediadomain.PostSegmentVisualPlan{
		{SegmentID: "s1", VisualSlotPlan: mediadomain.VisualSlotPlan{Mode: "manual", TargetDurationMs: 1_100_000}},
	}
	if err := wordBudgetShortfall(req); err != nil {
		t.Fatalf("final job with codas reaching the minimum must pass before TTS: %v", err)
	}
	// Without the final-job flag the codas do not exist and the gate refuses.
	req.FinalJob = false
	if err := wordBudgetShortfall(req); err == nil {
		t.Fatal("non-final job must not credit post-segment codas")
	}
}
