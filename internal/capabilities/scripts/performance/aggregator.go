package performance

import (
	"context"
	"fmt"
	"math"
	"sort"

	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	kernelperf "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/performance"
)

// ReportSource loads the canonical inputs for one job. The port is owned by
// the kernel so the SQLite adapter no longer imports this package.
type ReportSource = kernelperf.ReportSource

// Aggregator is the read-only performance aggregator. It projects canonical
// inputs into PerformanceReport and AggregatePerformanceReport views and never
// writes or estimates timings.
type Aggregator struct {
	source   ReportSource
	resolver PhaseResolver
}

// NewAggregator builds an aggregator over a report source. A nil resolver
// falls back to the canonical DefaultPhaseResolver.
func NewAggregator(source ReportSource, resolver PhaseResolver) *Aggregator {
	if resolver == nil {
		resolver = DefaultPhaseResolver{}
	}
	return &Aggregator{source: source, resolver: resolver}
}

// BuildJobReport loads one job and projects it into a PerformanceReport.
func (a *Aggregator) BuildJobReport(ctx context.Context, jobID string) (PerformanceReport, error) {
	if a == nil || a.source == nil {
		return PerformanceReport{}, fmt.Errorf("performance: aggregator has no report source")
	}
	run, audio, steps, err := a.source.Load(ctx, jobID)
	if err != nil {
		return PerformanceReport{}, fmt.Errorf("performance: load job %s: %w", jobID, err)
	}
	return Build(run, audio, steps, a.resolver), nil
}

// Compare loads and projects each job, then aggregates them in JobIDs order.
// A job whose canonical source cannot be loaded is reported as skipped with
// its reason instead of aborting the whole listing: a missing measurement is a
// gap to surface, not a reason to hide every other job's timings. When no job
// can be loaded the error still fails closed.
func (a *Aggregator) Compare(ctx context.Context, jobIDs []string) (AggregatePerformanceReport, error) {
	reports := make([]PerformanceReport, 0, len(jobIDs))
	skipped := make([]SkippedJob, 0)
	for _, id := range jobIDs {
		report, err := a.BuildJobReport(ctx, id)
		if err != nil {
			skipped = append(skipped, SkippedJob{JobID: id, Reason: err.Error()})
			continue
		}
		reports = append(reports, report)
	}
	if len(reports) == 0 && len(skipped) > 0 {
		return AggregatePerformanceReport{Skipped: skipped}, fmt.Errorf("performance: no job could be loaded (%d skipped): %s", len(skipped), skipped[0].Reason)
	}
	out := Aggregate(reports)
	out.Skipped = skipped
	return out, nil
}

// Build projects one job's canonical inputs into a PerformanceReport using the
// given resolver.
func Build(run kernobs.RunReport, audio scriptgeneration.AudioPipelineMetrics, steps []scriptgeneration.ExecutionStep, resolver PhaseResolver) PerformanceReport {
	phases := resolver.Resolve(run, audio, steps)
	return PerformanceReport{
		JobID:        run.JobID,
		WallTimeMS:   run.WallTimeMs,
		Script:       scriptSummary(run, steps),
		Phases:       phases,
		Unmeasured:   unmeasuredPhases(phases),
		Waits:        waitSummary(run),
		Audio:        audioSummary(audio),
		Waste:        wasteSummary(run),
		Model:        modelSummary(run),
		CriticalPath: criticalPathSummary(run),
	}
}

// unmeasuredPhases lists, in canonical order, the phases whose canonical source
// was absent for this job. It is the explicit "missing" signal of the report:
// nothing is estimated and each gap is named together with the source that
// should have populated it.
func unmeasuredPhases(phases []PhaseMeasurement) []UnmeasuredPhase {
	var out []UnmeasuredPhase
	for _, m := range phases {
		if !m.Measured {
			out = append(out, UnmeasuredPhase{Phase: m.Phase, Source: m.Source})
		}
	}
	return out
}

// Aggregate computes the cross-job phase statistics. Only measured phase
// durations contribute to the stats; unmeasured phases shrink MeasuredJobs but
// never fabricate a value.
func Aggregate(reports []PerformanceReport) AggregatePerformanceReport {
	out := AggregatePerformanceReport{JobIDs: make([]string, 0, len(reports))}
	wallValues := make([]int64, 0, len(reports))
	byPhase := make(map[PerformancePhase][]int64, len(Phases()))
	warmValues := make([]int64, 0, len(reports))
	criticalPathValues := make([]int64, 0, len(reports))
	scriptStageValues := make([]int64, 0, len(reports))
	for _, r := range reports {
		out.JobIDs = append(out.JobIDs, r.JobID)
		wallValues = append(wallValues, r.WallTimeMS)
		out.Waste.Add(r.Waste)
		// Only a job that actually recorded the fact contributes: a missing
		// warm operation or scene timeline must not enter the stats as a zero.
		if r.Model.WarmOps > 0 {
			warmValues = append(warmValues, r.Model.WarmMS)
		}
		if r.CriticalPath.Measured {
			criticalPathValues = append(criticalPathValues, r.CriticalPath.TotalMS)
		}
		// The SCRIPT step wall is the denominator the script_gemma sum must be
		// read against; a job without the step contributes nothing.
		if r.Script.TotalMS > 0 {
			scriptStageValues = append(scriptStageValues, r.Script.TotalMS)
		}
		for _, m := range r.Phases {
			if m.Measured {
				byPhase[m.Phase] = append(byPhase[m.Phase], m.DurationMS)
			}
		}
	}

	wallAvg := avgOf(wallValues)
	out.Wall = phaseStats("", wallValues, 0)
	out.ModelWarm = phaseStats(PhaseModelWarm, warmValues, wallAvg)
	out.CriticalPath = phaseStats(PhaseCriticalPath, criticalPathValues, wallAvg)
	out.ScriptStage = phaseStats(PhaseScriptStage, scriptStageValues, wallAvg)
	for _, p := range Phases() {
		st := phaseStats(p, byPhase[p], wallAvg)
		out.Phases = append(out.Phases, st)
		if st.MeasuredJobs == 0 {
			out.Unmeasured = append(out.Unmeasured, p)
		}
	}
	return out
}

func phaseStats(phase PerformancePhase, values []int64, wallAvg float64) PhaseStats {
	if len(values) == 0 {
		return PhaseStats{Phase: phase}
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	kind := KindOf(phase)
	st := PhaseStats{
		Phase:        phase,
		MeasuredJobs: len(values),
		MinMS:        sorted[0],
		MedianMS:     percentile(sorted, 50),
		AvgMS:        avgOf(values),
		P95MS:        percentile(sorted, 95),
		MaxMS:        sorted[len(sorted)-1],
		Kind:         kind,
	}
	// A sum phase ran concurrently, so dividing it by wall time produces a
	// number that can exceed 100% and misdirects optimisation. Only a wall
	// phase gets a comparable percentage; the empty phase label is the wall row.
	if wallAvg > 0 && kind == PhaseKindWall {
		st.PctWall = st.AvgMS / wallAvg * 100
		st.PctComparable = true
	}
	return st
}

// percentile returns the nearest-rank percentile of a sorted slice.
func percentile(sorted []int64, p float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil(p/100.0*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

func avgOf(values []int64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum int64
	for _, v := range values {
		sum += v
	}
	return float64(sum) / float64(len(values))
}
