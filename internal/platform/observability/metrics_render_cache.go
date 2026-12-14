// Package observability — metrics_render_cache.go.
//
// The overlay render cache is the largest single lever on GPU cost: a hit
// reuses a certified render and costs no GPU time. Nothing exposed that ratio
// before this counter, so "is the cache working?" could only be answered by
// reading logs. Outcome vocabulary is the one the submit path already stamps on
// RenderCompletionMetrics.CacheOutcome, so the metric and the per-attempt record
// cannot disagree:
//
//	hit                     reused a certified render (no GPU)
//	miss_*                  rendered and stored (miss_stored) or the store failed
//	invalid/probe_error/... rendered again because the cached artifact failed validation
//	disabled/not_applicable the cache was not consulted
//
// Cardinality is bounded by that fixed set plus the store outcome suffix.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// OverlayRenderCacheRequestsTotal counts overlay render submissions by cache
// outcome. A hit means the GPU was not used for that request.
var OverlayRenderCacheRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "overlay_render_cache_requests_total",
	Help: "Overlay render submissions by cache outcome (hit = reused a certified render, no GPU).",
}, []string{"outcome"})
