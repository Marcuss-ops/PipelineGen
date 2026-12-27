package script

import (
	"context"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// preflightCollector is one branch of the preflight DAG (SG-05).
type preflightCollector struct {
	name string
	deps []string
	run  func(context.Context, *preflightReport)
}

const preflightBranchTimeout = 15 * time.Second

// runPreflightCollectors runs the I/O-heavy independent collectors in parallel
// and merges their reports in a fixed deterministic order.
func (h *HandlerGenerate) runPreflightCollectors(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport, reqs []scriptpkg.ClipRequirement) {
	if h == nil || env == nil || report == nil {
		return
	}
	base := func() preflightReport {
		return preflightReport{
			Items:        report.Items,
			Clips:        report.Clips,
			DeliveryMode: report.DeliveryMode,
			Limits:       report.Limits,
		}
	}
	subs := make([]preflightReport, 10)
	collectors := []preflightCollector{
		{name: "clip_semantic", run: func(c context.Context, r *preflightReport) { h.collectPreflightClipSemantics(c, env, r) }},
		{name: "background", run: func(c context.Context, r *preflightReport) { h.collectPreflightBackground(c, env, r) }},
		{name: "semantic_engine", run: func(c context.Context, r *preflightReport) { h.collectPreflightSemanticEngine(c, env, r) }},
		{name: "assets", run: func(c context.Context, r *preflightReport) { h.collectPreflightAssets(c, reqs, r) }},
		{name: "framegate", run: func(c context.Context, r *preflightReport) { h.collectPreflightFrameGate(c, env, reqs, r) }},
		{name: "stock", run: func(c context.Context, r *preflightReport) { h.collectPreflightStock(c, env, r) }},
		{name: "publishing", run: func(c context.Context, r *preflightReport) { h.collectPreflightPublishing(c, env, r) }},
		{name: "drive_folders", run: func(c context.Context, r *preflightReport) { h.collectPreflightDriveFolders(c, env, r) }},
		{name: "script_overlap", run: func(c context.Context, r *preflightReport) { h.collectScriptOverlap(c, env, r) }},
		{name: "duplicate_retry", run: func(c context.Context, r *preflightReport) { h.collectDuplicateRetryGuard(c, env, r) }},
	}
	fns := make([]func(context.Context) error, len(collectors))
	for i, collector := range collectors {
		index := i
		subs[index] = base()
		fns[index] = func(c context.Context) error {
			collector.run(c, &subs[index])
			return nil
		}
	}
	_ = runParallel(ctx, preflightBranchTimeout, 4, fns)

	for i := range subs {
		sub := &subs[i]
		report.Errors = append(report.Errors, sub.Errors...)
		report.Warnings = append(report.Warnings, sub.Warnings...)
		if sub.Unverified {
			report.Unverified = true
		}
		switch i {
		case 0:
			// clip semantic only carries errors/warnings
		case 1:
			if report.BackgroundResolved == "" {
				report.BackgroundResolved = sub.BackgroundResolved
			}
			if report.BackgroundFallbackFrom == "" {
				report.BackgroundFallbackFrom = sub.BackgroundFallbackFrom
			}
		case 2:
			report.SemanticEngine = sub.SemanticEngine
			report.SemanticEngines = sub.SemanticEngines
		case 3:
			report.Assets = sub.Assets
		case 4:
			report.FrameGate = sub.FrameGate
		case 5:
			report.StockRefs = sub.StockRefs
			report.Stock = sub.Stock
		case 7:
			// drive folders only carries errors/warnings
		case 8:
			report.ScriptOverlap = sub.ScriptOverlap
			report.OverlapAuthorization = sub.OverlapAuthorization
		case 9:
			report.DuplicateRetry = sub.DuplicateRetry
		}
	}
}
