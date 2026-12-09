package performance

import (
	"strings"
	"testing"
	"time"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

func TestModelSummaryCountsWarmOperations(t *testing.T) {
	run := kernobs.RunReport{Operations: []kernobs.OperationReport{
		{Operation: "warm", DurationMs: 118800},
		{Operation: "warm", DurationMs: 200},
		{Operation: "generate", DurationMs: 9000},
		{Operation: "tts", DurationMs: 300},
	}}
	got := modelSummary(run)
	if got.WarmOps != 2 {
		t.Fatalf("warm operations = %d, want 2", got.WarmOps)
	}
	if got.WarmMS != 119000 {
		t.Fatalf("warm ms = %d, want 119000", got.WarmMS)
	}
}

func TestModelSummaryKeepsNoLoadDistinctFromZeroLoad(t *testing.T) {
	// A run that never loaded a model has zero operations. The projection must
	// not turn that into a measured 0ms: the count is what tells them apart.
	if got := modelSummary(kernobs.RunReport{}); got.WarmOps != 0 || got.WarmMS != 0 {
		t.Fatalf("empty run = %+v, want zero", got)
	}
}

func TestCriticalPathSummaryReportsUnmeasuredWithoutATimeline(t *testing.T) {
	// Older runs persisted no scene timeline. A zero here would read as "the
	// critical path took no time" instead of "the chain was not observed".
	got := criticalPathSummary(kernobs.RunReport{})
	if got.Measured || got.TotalMS != 0 {
		t.Fatalf("empty run = %+v, want measured=false", got)
	}
	got = criticalPathSummary(kernobs.RunReport{SceneTimeline: &kernobs.SceneTimeline{}})
	if got.Measured {
		t.Fatalf("empty timeline = %+v, want measured=false", got)
	}
}

func TestCriticalPathSummaryProjectsTheSceneChain(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	run := kernobs.RunReport{SceneTimeline: &kernobs.SceneTimeline{Entries: []kernobs.SceneStageEntry{
		{SceneID: "scene-1", Stage: kernobs.SceneStageText, StartedAt: base, CompletedAt: base.Add(time.Second), WorkMs: 1000},
		{SceneID: "scene-1", Stage: kernobs.SceneStageTranslation, StartedAt: base.Add(time.Second), CompletedAt: base.Add(time.Second + 100*time.Millisecond), WorkMs: 100},
		{SceneID: "scene-1", Stage: kernobs.SceneStageTTS, StartedAt: base.Add(time.Second + 100*time.Millisecond), CompletedAt: base.Add(3 * time.Second), WorkMs: 1900},
	}}}
	got := criticalPathSummary(run)
	if !got.Measured {
		t.Fatal("a persisted timeline must be measured")
	}
	if got.TotalMS != 3000 {
		t.Fatalf("critical path = %dms, want 3000 (the chain, not the sum of every stage)", got.TotalMS)
	}
	if got.Stages != 3 {
		t.Fatalf("chain stages = %d, want 3", got.Stages)
	}
}

func TestAggregateKeepsUnmeasuredJobsOutOfTheDerivedStats(t *testing.T) {
	reports := []PerformanceReport{
		{JobID: "a", WallTimeMS: 10000,
			Model:        ModelSummary{WarmMS: 1000, WarmOps: 1},
			CriticalPath: CriticalPathSummary{TotalMS: 8000, Measured: true, Stages: 4}},
		{JobID: "b", WallTimeMS: 20000,
			Model: ModelSummary{WarmMS: 3000, WarmOps: 2}},
	}
	agg := Aggregate(reports)
	if agg.ModelWarm.MeasuredJobs != 2 {
		t.Fatalf("model warm measured jobs = %d, want 2", agg.ModelWarm.MeasuredJobs)
	}
	if agg.CriticalPath.MeasuredJobs != 1 || agg.CriticalPath.MedianMS != 8000 {
		t.Fatalf("critical path = %+v, want one measured job at 8000ms", agg.CriticalPath)
	}
	if agg.CriticalPath.P95MS != 8000 {
		t.Fatalf("critical path p95 = %d, want 8000", agg.CriticalPath.P95MS)
	}
	text := RenderText(agg)
	for _, want := range []string{
		"critical path: 8.00s median (p95 8.00s, 1 jobs)",
		"model warm: 1.00s median (p95 3.00s, 2 loads)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("text output missing %q:\n%s", want, text)
		}
	}
}

func TestRenderTextDoesNotFabricateDerivedStats(t *testing.T) {
	// Neither number was observed: the line must render "-" (or not at all),
	// never "0ms".
	agg := Aggregate([]PerformanceReport{{JobID: "a", WallTimeMS: 1000}})
	text := RenderText(agg)
	if strings.Contains(text, "critical path: 0ms") || strings.Contains(text, "model warm: 0ms") {
		t.Fatalf("unmeasured derived stats rendered as zero:\n%s", text)
	}
}
