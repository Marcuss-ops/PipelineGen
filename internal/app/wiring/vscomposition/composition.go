// Package vscomposition is the single composition point for the VS-22/12/17/23/26
// building blocks. It owns NO I/O and changes NO render decision: it only
// constructs the components and exposes narrow methods the production call
// sites can adopt one at a time during a planned deploy.
//
// Keeping the construction here (instead of growing internal/capabilities/scripts,
// which is at its architecture LOC ceiling) is also what preserves the
// "one owner per fact" rule: the render identity lives in renderdedupe, the
// preflight verdict in mediapreflight.Gate, the publication owner in
// finalization.LocalFinalizer, and the phase capacity in phasescheduler.
package vscomposition

import (
	"context"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialvariety"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/mediapreflight"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/phasescheduler"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderdedupe"
)

// Composition is the owned set of VS components. Every field is optional to
// construct: a nil publisher simply makes Finalize fail closed instead of
// publishing without an owner.
type Composition struct {
	Scheduler     *phasescheduler.Scheduler
	Inflight      *renderdedupe.Registry
	Finalizer     *finalization.LocalFinalizer
	VarietyLimits editorialvariety.Limits
}

func New(publisher finalization.PublishPort) *Composition {
	return &Composition{
		Scheduler:     phasescheduler.New(phasescheduler.DefaultLimits()),
		Inflight:      renderdedupe.NewRegistry(),
		Finalizer:     finalization.NewLocalFinalizer(publisher),
		VarietyLimits: editorialvariety.DefaultLimits(),
	}
}

// CompilePlan returns the VS-06 operator event without starting GPU work.
// The caller supplies cache/in-flight hits; the composition never guesses a
// reuse that it did not observe.
func (c *Composition) CompilePlan(runID string, requests []renderdedupe.Request, cacheHits, inFlightHits int) (renderdedupe.RenderPlanCompiledEvent, renderdedupe.Compiled) {
	compiled := renderdedupe.Compile(requests)
	return renderdedupe.NewRenderPlanCompiledEvent(runID, compiled.Stats, cacheHits, inFlightHits), compiled
}

// PreflightGate freezes a validated plan SHA to its verdict. A mutated plan
// cannot ride on an earlier PASS because ValidFor compares the hash.
func (c *Composition) PreflightGate(planSHA string, result mediapreflight.PreflightResult) mediapreflight.Gate {
	return mediapreflight.NewGate(planSHA, result)
}

// Advance delegates a phase transition to the capacity/order owner.
func (c *Composition) Advance(runID string, target phasescheduler.Phase) error {
	return c.Scheduler.Advance(runID, target)
}

// Finalize delegates to the single publication owner.
func (c *Composition) Finalize(ctx context.Context, event finalization.FinalPlanEvent, receipt finalization.DeliveryReceipt) (finalization.DeliveryReceipt, error) {
	return c.Finalizer.Finalize(ctx, event, receipt)
}

// Variety is advisory: it never changes the plan, the cache or the order.
func (c *Composition) Variety(appearances []editorialvariety.Appearance, priorClips []string) editorialvariety.Report {
	return editorialvariety.Analyze(appearances, priorClips, c.VarietyLimits)
}
