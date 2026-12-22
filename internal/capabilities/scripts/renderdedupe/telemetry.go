package renderdedupe

import "fmt"

// RenderPlanCompiledEvent is the VS-06 payload emitted once the plan is
// compiled, before any GPU work. It is the authoritative answer to "how many
// placements vs how many renders vs how many variants".
type RenderPlanCompiledEvent struct {
	Event          string `json:"event"` // always RENDER_PLAN_COMPILED
	RunID          string `json:"run_id"`
	Placements     int    `json:"placements"`
	RenderRequests int    `json:"render_requests"`
	UniqueVariants int    `json:"unique_variants"`
	CacheHits      int    `json:"cache_hits"`
	InFlightHits   int    `json:"in_flight_hits"`
	GPURequired    int    `json:"gpu_renders_required"`
}

// NewRenderPlanCompiledEvent derives the event from the compiled plan and
// already-known reuse hits, enforcing the invariant used by the operator UI.
func NewRenderPlanCompiledEvent(runID string, stats Stats, cacheHits, inFlightHits int) RenderPlanCompiledEvent {
	required := stats.UniqueVariants - cacheHits - inFlightHits
	if required < 0 {
		required = 0
	}
	return RenderPlanCompiledEvent{
		Event: "RENDER_PLAN_COMPILED", RunID: runID,
		Placements: stats.Placements, RenderRequests: stats.RenderRequests,
		UniqueVariants: stats.UniqueVariants, CacheHits: cacheHits,
		InFlightHits: inFlightHits, GPURequired: required,
	}
}

// OperatorDetail is the exact label format requested by the audit. It keeps
// "placements" and "GPU renders needed" separate so progress never confuses
// editorial reuse with GPU work.
func (e RenderPlanCompiledEvent) OperatorDetail() string {
	return fmt.Sprintf("placements=%d render_requests=%d unique_variants=%d cache=%d in_flight=%d gpu_required=%d",
		e.Placements, e.RenderRequests, e.UniqueVariants, e.CacheHits, e.InFlightHits, e.GPURequired)
}
