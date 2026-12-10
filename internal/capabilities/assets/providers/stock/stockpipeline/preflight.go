package stockpipeline

import (
	"context"
	"errors"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
)

// SourcePreflightResult is the per-URL outcome of a stock source preflight.
// It is reported BEFORE a job is queued so an operator can exclude a
// region-restricted interview instead of discovering it after acceptance.
type SourcePreflightResult struct {
	URL                 string `json:"url"`
	Available           bool   `json:"available"`
	UnavailableInRegion bool   `json:"unavailable_in_region,omitempty"`
	// Inconclusive marks a probe that could not decide within its deadline.
	// The source is NOT reported unavailable: a slow provider must not look
	// like a country restriction.
	Inconclusive bool   `json:"inconclusive,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// probeTimedOut reports whether the provider probe was killed by its deadline
// (yt-dlp exits as "signal: killed" / "context deadline exceeded"). Such an
// outcome says nothing about the source's availability.
func probeTimedOut(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "signal: killed")
}

// PreflightSources probes the direct source URLs with the provider metadata
// API and classifies the outcome. It never downloads media and never mutates
// state. A URL that cannot be probed is reported as unavailable with its
// reason; a non-YouTube URL (which this metadata path cannot probe) is
// reported as available with an explicit "not probed" reason rather than a
// false failure.
//
// Bounded by maxDurationProbeWorkers and the canonical per-probe deadline, so
// an 18-URL preflight costs at most two waves of provider round-trips.
func (s *Service) PreflightSources(ctx context.Context, urls []string) []SourcePreflightResult {
	candidates := make([]string, 0, len(urls))
	for _, raw := range urls {
		url := strings.TrimSpace(raw)
		if url != "" {
			candidates = append(candidates, url)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	return concurrent.ParallelMap(candidates, maxDurationProbeWorkers, func(_ int, url string) SourcePreflightResult {
		if InferSourceProvider(url) != SourceProviderYouTube {
			return SourcePreflightResult{URL: url, Available: true, Reason: "not probed: non-YouTube source"}
		}
		probe := s.probeDirectURLDurationOnce(ctx, url)
		if probe.err != nil {
			if probeTimedOut(probe.err) {
				return SourcePreflightResult{
					URL:          url,
					Available:    true,
					Inconclusive: true,
					Reason:       "probe inconclusive (timeout): the download will decide",
				}
			}
			return SourcePreflightResult{
				URL:                 url,
				Available:           false,
				UnavailableInRegion: core.IsRegionUnavailableError(probe.err),
				Reason:              probe.err.Error(),
			}
		}
		return SourcePreflightResult{URL: url, Available: true}
	})
}
