// execution.go — the run-level wiring of the semantic production plan.
//
// These were the last pieces of the plan lifecycle living on the scripts root
// Runner. They are policy over contract values plus an injected planner and
// logger: the guards (is there a plan? is anything searchable? does the request
// ask for images?), the run-level timeout, publishing the measured report back
// onto the generate result, and projecting the plan view from one analysed
// batch. None of it reads runner state, so it belongs with the plan it drives.
package semanticplan

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	semanticscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

// BatchTimeout bounds the whole planned retrieval phase. The planner already
// bounds each query; this is the run-level ceiling that keeps a slow provider
// from consuming the render budget.
const BatchTimeout = 5 * time.Minute

// ExecuteBatch runs every pending composition of the plan, records the measured
// outcomes and publishes the report on the result. It is fail-soft: a provider
// outage degrades to `skip_visual` feedback (and a warning), never to a failed
// generation.
//
// A nil planner, a nil result or a plan with nothing searchable is a no-op, so
// text-only and unplanned runs are never gated by retrieval.
func ExecuteBatch(ctx context.Context, planner *SemanticSearchBatchPlanner, result *contract.GenerateResult, language string, forceRefresh bool, log *zap.Logger) {
	if planner == nil || result == nil || result.SemanticProductionPlan == nil {
		return
	}
	if result.SemanticProductionPlan.SearchableUnits() == 0 {
		return
	}
	batchCtx, cancel := context.WithTimeout(ctx, BatchTimeout)
	defer cancel()
	report, err := planner.Run(batchCtx, result.SemanticProductionPlan, language, forceRefresh)
	if report != nil {
		result.SemanticSearchReport = report
		result.SemanticSearchFeedback = report.Feedback
	}
	if err != nil {
		if log != nil {
			log.Warn("semantic search batch incomplete; planning feedback records the misses",
				zap.Error(err))
		}
		return
	}
	if log != nil {
		log.Info("semantic search batch complete",
			zap.Int("queries", report.Metrics.Queries),
			zap.Int("hits", report.Metrics.Hits),
			zap.Int("misses", report.Metrics.Misses),
			zap.Float64("hit_rate", report.Metrics.HitRate),
			zap.Int64("p50_ms", report.Metrics.P50MS),
			zap.Int64("p95_ms", report.Metrics.P95MS),
			zap.Int64("recall_ms", report.Metrics.RecallMS),
			zap.Int64("verify_ms", report.Metrics.VerifyMS),
			zap.Int64("recall_p50_ms", report.Metrics.RecallP50MS),
			zap.Int64("verify_p50_ms", report.Metrics.VerifyP50MS),
			zap.Int64("total_ms", report.Metrics.TotalMS))
	}
}

// PreflightProviders asks the wired retrieval planner whether any image lane
// can serve the run. It is a no-op when the request does not ask for images or
// no planner is wired, so text-only and entity-free runs are never gated by
// provider state.
func PreflightProviders(ctx context.Context, planner *SemanticSearchBatchPlanner, req contract.GenerateRequest) error {
	if planner == nil {
		return nil
	}
	internetImages := req.MediaPlan.ProviderPolicy.InternetImages.AsBool()
	entityImages := req.MediaPlan.Extraction.EntityImages.Enabled
	if !internetImages && !entityImages {
		return nil
	}
	return planner.PreflightProviders(ctx)
}

// PlannerView is the optional semantic planner output carried by one analysed
// batch: the consolidated view, its executable plan and the planner-owned
// feedback. A planning error withholds the plan but still returns the
// consolidation, so editorial products computed from the same batch stay valid.
type PlannerView struct {
	Consolidation *contract.SemanticVisualConsolidation
	Plan          *contract.SemanticProductionPlan
	Feedback      *contract.SemanticSearchFeedback
}

// BuildPlannerView derives the consolidated view and its executable plan from
// one analysed batch, applying the request's media budget and any
// caller-authored image searches. Planning errors are logged, not returned:
// they withhold the plan instead of failing the run.
func BuildPlannerView(result *semanticscript.ScriptSemanticResult, req contract.GenerateRequest, log *zap.Logger) PlannerView {
	if result == nil || len(result.Scenes) == 0 {
		return PlannerView{}
	}
	config := DefaultConfig()
	if req.MaxImageOverlays > 0 {
		config.MaxMediaUnits = req.MaxImageOverlays
	}
	if req.MediaPlan.Planner.MaxImagesPerScene > 0 {
		config.MaxMediaUnitsPerScene = req.MediaPlan.Planner.MaxImagesPerScene
	}
	consolidation, plan, feedback, err := PlanScriptProduction(result, config)
	view := PlannerView{Consolidation: consolidation}
	if err != nil {
		if log != nil {
			log.Warn("semantic production plan withheld", zap.Error(err))
		}
		return view
	}
	view.Plan = plan
	callerSearchesAdded := ApplyCallerImageSearches(plan, req.MediaPlan.Searches, req.MediaPlan.Assignments)
	if len(req.MediaPlan.Searches) > 0 && callerSearchesAdded == 0 && log != nil {
		log.Warn("caller image searches did not match a planned media scene",
			zap.Int("searches", len(req.MediaPlan.Searches)))
	} else if callerSearchesAdded > 0 && log != nil {
		log.Info("caller image searches added to semantic production plan",
			zap.Int("searches", len(req.MediaPlan.Searches)),
			zap.Int("added", callerSearchesAdded),
			zap.Int("planned_queries", plan.Metrics.PlannedQueries))
	}
	if len(req.MediaPlan.Searches) > 0 {
		view.Feedback = plan.SearchFeedback()
	} else {
		view.Feedback = feedback
	}
	return view
}
