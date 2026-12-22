// Package editorialvariety implements VS-26: detect excessive reuse of the
// same source clip without ever changing the render cache or the editorial
// order. Warnings are advisory; a repeated clip can be intentional.
package editorialvariety

import (
	"fmt"
	"sort"
)

type Appearance struct {
	ClipID  string
	StartUS int64
}

type Limits struct {
	MaxReuseCount       int
	MinDistanceUS       int64
	MaxCrossEpisodeRate float64
}

func DefaultLimits() Limits {
	return Limits{MaxReuseCount: 4, MinDistanceUS: 45_000_000, MaxCrossEpisodeRate: 0.8}
}

type Warning struct {
	Code   string
	ClipID string
	Detail string
}

type Report struct {
	Placements       int
	UniqueClips      int
	MaxReuseCount    int
	MinDistanceUS    int64
	CrossEpisodeRate float64
	Warnings         []Warning
}

// Analyze computes variety metrics from the compiled plan. priorClips are the
// distinct source clips used by earlier episodes of the same series.
func Analyze(appearances []Appearance, priorClips []string, limits Limits) Report {
	r := Report{Placements: len(appearances), MinDistanceUS: -1}
	seen := make(map[string][]int64, len(appearances))
	for _, a := range appearances {
		seen[a.ClipID] = append(seen[a.ClipID], a.StartUS)
	}
	prior := make(map[string]struct{}, len(priorClips))
	for _, id := range priorClips {
		prior[id] = struct{}{}
	}
	shared := 0
	clipIDs := make([]string, 0, len(seen))
	for id := range seen {
		clipIDs = append(clipIDs, id)
	}
	sort.Strings(clipIDs)
	for _, id := range clipIDs {
		times := seen[id]
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		if len(times) > r.MaxReuseCount {
			r.MaxReuseCount = len(times)
		}
		for i := 1; i < len(times); i++ {
			d := times[i] - times[i-1]
			if r.MinDistanceUS < 0 || d < r.MinDistanceUS {
				r.MinDistanceUS = d
			}
			if limits.MinDistanceUS > 0 && d < limits.MinDistanceUS {
				r.Warnings = append(r.Warnings, Warning{Code: "REUSE_TOO_CLOSE", ClipID: id,
					Detail: fmt.Sprintf("%dus apart, minimum %dus", d, limits.MinDistanceUS)})
			}
		}
		if limits.MaxReuseCount > 0 && len(times) > limits.MaxReuseCount {
			r.Warnings = append(r.Warnings, Warning{Code: "REUSE_COUNT_HIGH", ClipID: id,
				Detail: fmt.Sprintf("%d appearances, maximum %d", len(times), limits.MaxReuseCount)})
		}
		if _, ok := prior[id]; ok {
			shared++
		}
	}
	r.UniqueClips = len(seen)
	if len(seen) > 0 {
		r.CrossEpisodeRate = float64(shared) / float64(len(seen))
		if limits.MaxCrossEpisodeRate > 0 && r.CrossEpisodeRate > limits.MaxCrossEpisodeRate {
			r.Warnings = append(r.Warnings, Warning{Code: "CROSS_EPISODE_OVERLAP_HIGH",
				Detail: fmt.Sprintf("%.2f of clips already used in prior episodes", r.CrossEpisodeRate)})
		}
	}
	return r
}
