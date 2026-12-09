package performance

// waste.go — the "what did we pay twice" projection of a run.
//
// The phase table answers "where did the time go". It cannot answer the other
// half of the 2026-12-09 audit: how much of that work was avoidable. A render
// requested twice for the same bytes, a canonical re-encode after a native
// render, a transfer that moved the same artifact again, a delivery retried
// after a 429 — none of these are phases, and summing operation durations
// would double-count concurrent work.
//
// This file therefore counts FACTS, not durations: how many render requests,
// how many distinct render identities, how many were cache hits, how much wall
// the canonical encode phase consumed, how many bytes moved and how many
// delivery attempts were retries. Every number comes from the canonical
// operation rows; nothing is estimated.

import (
	"strconv"
	"strings"

	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// WasteSummary is the per-run avoidable-work projection.
type WasteSummary struct {
	// RenderRequests counts every render operation the run recorded.
	RenderRequests int `json:"render_requests"`
	// RenderUnique counts distinct render identities: same source bytes, same
	// output duration and same strategy. A request count above this number is
	// work that produced the same picture more than once.
	RenderUnique int `json:"render_unique"`
	// RenderCacheHits counts render operations served from a certified cache.
	RenderCacheHits int `json:"render_cache_hits"`
	// CanonicalReencodeMS is the wall of the canonical encode phase, i.e. the
	// CPU re-encode that a native render would have avoided.
	CanonicalReencodeMS int64 `json:"canonical_reencode_ms"`
	// BytesTransferred sums the bytes of upload/download/publication
	// operations: the traffic a single-hop delivery would not repeat.
	BytesTransferred int64 `json:"bytes_transferred"`
	// DeliveryRetries counts delivery attempts beyond the first.
	DeliveryRetries int `json:"delivery_retries"`
}

// Add accumulates another run's waste into the receiver.
func (w *WasteSummary) Add(other WasteSummary) {
	if w == nil {
		return
	}
	w.RenderRequests += other.RenderRequests
	w.RenderUnique += other.RenderUnique
	w.RenderCacheHits += other.RenderCacheHits
	w.CanonicalReencodeMS += other.CanonicalReencodeMS
	w.BytesTransferred += other.BytesTransferred
	w.DeliveryRetries += other.DeliveryRetries
}

// DuplicateRenders is the number of render requests that did not add a new
// identity. It is the one number the coalescing work is judged by.
func (w WasteSummary) DuplicateRenders() int {
	if w.RenderRequests <= w.RenderUnique {
		return 0
	}
	return w.RenderRequests - w.RenderUnique
}

func wasteSummary(run kernobs.RunReport) WasteSummary {
	var out WasteSummary
	unique := make(map[string]struct{}, len(run.Operations))
	for _, op := range run.Operations {
		operation := kernobs.OperationName(strings.ToLower(strings.TrimSpace(op.Operation)))
		switch operation {
		case kernobs.OperationRender:
			out.RenderRequests++
			if op.CacheHit {
				out.RenderCacheHits++
			}
			unique[renderIdentity(op)] = struct{}{}
		case kernobs.OperationEncode:
			out.CanonicalReencodeMS += op.DurationMs
		case kernobs.OperationUpload, kernobs.OperationDownload,
			kernobs.OperationObjectStoreUpload, kernobs.OperationDrivePublish:
			out.BytesTransferred += op.Bytes
		}
		if isDeliveryOperation(operation) && op.Attempts > 1 {
			out.DeliveryRetries += op.Attempts - 1
		}
	}
	out.RenderUnique = len(unique)
	return out
}

// renderIdentity is what makes two render requests the same work: the source
// bytes, the output duration and the strategy. Scene identity is deliberately
// absent — two scenes that render the same bytes are exactly the duplication
// this projection must expose. A row without a source hash falls back to its
// observation id so unknown renders are never collapsed into one.
func renderIdentity(op kernobs.OperationReport) string {
	source := strings.TrimSpace(op.SourceSHA256)
	if source == "" {
		return "observation:" + op.ObservationID
	}
	return source + "|" + strconv.FormatInt(op.OutputDurationMS, 10) + "|" + strings.TrimSpace(op.Strategy)
}

func isDeliveryOperation(operation kernobs.OperationName) bool {
	switch operation {
	case kernobs.OperationPublish, kernobs.OperationDrivePublish:
		return true
	}
	return false
}
