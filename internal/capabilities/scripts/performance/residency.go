package performance

// residency.go — the two numbers that explain a long wait the phase table
// cannot: how much of the run was spent loading the model, and which dependency
// chain actually gated it.
//
// Both are projections of already-measured facts:
//   - model_warm_ms sums the `warm` operations the Ollama client records when it
//     loads a model (kernel/observability.OperationWarm). A run that never
//     loaded a model has zero operations, which is different from a measured
//     zero and is reported as such by the operation count.
//   - critical_path_ms is SceneTimeline.CriticalPath().TotalMs: the longest
//     path over the declared per-scene dependency DAG, computed WITHOUT summing
//     concurrent work. Runs that persisted no scene timeline report
//     Measured=false instead of a zero that would read as "no critical path".

import (
	"strings"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// PhaseModelWarm and PhaseCriticalPath label the two derived statistics. They
// are deliberately NOT part of Phases(): the phase table and its unmeasured
// list are built by iterating that registry, and these two have their own
// fields because a run can legitimately have no model load or no persisted
// scene timeline without being an unmeasured pipeline phase.
const (
	PhaseModelWarm    PerformancePhase = "model_warm"
	PhaseCriticalPath PerformancePhase = "critical_path"
)

// modelSummary sums the explicit model-residency warm-up probes of the run.
func modelSummary(run kernobs.RunReport) ModelSummary {
	var out ModelSummary
	for _, op := range run.Operations {
		if kernobs.OperationName(strings.ToLower(strings.TrimSpace(op.Operation))) != kernobs.OperationWarm {
			continue
		}
		out.WarmOps++
		out.WarmMS += op.DurationMs
	}
	return out
}

// criticalPathSummary projects the computed chain from the persisted scene
// timeline. It reports Measured=false when there is no timeline to analyse, so
// the reader never confuses "not observed" with "zero".
func criticalPathSummary(run kernobs.RunReport) CriticalPathSummary {
	if run.SceneTimeline == nil || len(run.SceneTimeline.Entries) == 0 {
		return CriticalPathSummary{}
	}
	path := run.SceneTimeline.CriticalPath()
	if path == nil {
		return CriticalPathSummary{}
	}
	return CriticalPathSummary{TotalMS: path.TotalMs, Measured: true, Stages: len(path.Chain)}
}
