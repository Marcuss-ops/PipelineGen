package performance

import (
	"strings"
	"testing"

	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// TestSumPhasesNeverReportAWallPercentage pins ticket 08: script_gemma is the
// sum of Ollama calls that ran concurrently, so it can exceed the stage that
// contained it. Dividing it by wall time produced a "98% of the job" reading on
// a job whose real cost was the GPU render wait.
func TestSumPhasesNeverReportAWallPercentage(t *testing.T) {
	// 63 concurrent calls summing to 359s inside a 135.8s stage and a 365.7s job.
	run := kernobs.RunReport{
		JobID:      "job-warm",
		WallTimeMs: 365_700,
		Operations: []kernobs.OperationReport{
			{ObservationID: "op-1", Operation: "generate", Component: string(kernobs.ComponentOllama), DurationMs: 200_000},
			{ObservationID: "op-2", Operation: "generate", Component: string(kernobs.ComponentOllama), DurationMs: 159_000},
		},
	}
	audio := scriptgeneration.AudioPipelineMetrics{MixMS: 10_000}
	steps := []scriptgeneration.ExecutionStep{{Name: "SCRIPT", Status: "COMPLETED", DurationMS: 135_800}}

	agg := Aggregate([]PerformanceReport{Build(run, audio, steps, DefaultPhaseResolver{})})

	var gemma, mix PhaseStats
	for _, p := range agg.Phases {
		switch p.Phase {
		case PhaseScriptGemma:
			gemma = p
		case PhaseRustMix:
			mix = p
		}
	}
	if gemma.Kind != PhaseKindSum {
		t.Fatalf("script_gemma kind = %q, want sum", gemma.Kind)
	}
	if gemma.PctComparable || gemma.PctWall != 0 {
		t.Fatalf("script_gemma pct = %v comparable=%v, want 0/false", gemma.PctWall, gemma.PctComparable)
	}
	if gemma.AvgMS != 359_000 {
		t.Fatalf("script_gemma avg = %v, want 359000 (the sum is still reported)", gemma.AvgMS)
	}
	if mix.Kind != PhaseKindWall || !mix.PctComparable {
		t.Fatalf("rust_mix kind = %q comparable=%v, want wall/true", mix.Kind, mix.PctComparable)
	}
}

func TestScriptStageIsReportedBesideTheSum(t *testing.T) {
	run := kernobs.RunReport{
		JobID:      "job-warm",
		WallTimeMs: 365_700,
		Operations: []kernobs.OperationReport{{ObservationID: "op-1", Operation: "generate", Component: string(kernobs.ComponentOllama), DurationMs: 359_000}},
	}
	steps := []scriptgeneration.ExecutionStep{{Name: "SCRIPT", Status: "COMPLETED", DurationMS: 135_800}}
	out := RenderText(Aggregate([]PerformanceReport{Build(run, scriptgeneration.AudioPipelineMetrics{}, steps, DefaultPhaseResolver{})}))

	if !strings.Contains(out, "script stage: 135.80s wall") {
		t.Fatalf("script stage line missing:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "script_gemma (sum)") {
			if !strings.Contains(line, "-") {
				t.Fatalf("script_gemma %% wall must render as '-': %q", line)
			}
			break
		}
	}
}

func TestKindOfRegistry(t *testing.T) {
	if KindOf(PhaseScriptGemma) != PhaseKindSum || KindOf(PhaseEdgeTTS) != PhaseKindSum {
		t.Fatalf("script_gemma/edge_tts must be sums")
	}
	for _, p := range []PerformancePhase{PhaseRustMix, PhaseRustEncode, PhaseUpload, PhaseRenderEnqueue, PhaseProbe, PhaseHash} {
		if KindOf(p) != PhaseKindWall {
			t.Fatalf("%s must be a wall phase", p)
		}
	}
}
