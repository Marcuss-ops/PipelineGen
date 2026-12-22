package finalization

import "sort"

// AssetFetch is one distinct certified byte set to materialize locally.
type AssetFetch struct {
	SHA256       string
	AssetID      string
	ExpectedSize int64
	// Locator is the canonical ObjectStore key; the legacy `/objects/<id>`
	// fallback is only attempted when this fails.
	Locator string
}

// FetchPlan deduplicates a compiled plan's asset list by SHA and sorts nothing:
// the caller's order is preserved for reproducible logs. 185 placements on
// 33 source clips must issue at most 33 downloads (VS-21).
func FetchPlan(fetches []AssetFetch) []AssetFetch {
	seen := make(map[string]struct{}, len(fetches))
	out := make([]AssetFetch, 0, len(fetches))
	for _, f := range fetches {
		if f.SHA256 == "" {
			continue
		}
		if _, dup := seen[f.SHA256]; dup {
			continue
		}
		seen[f.SHA256] = struct{}{}
		out = append(out, f)
	}
	return out
}

// FetchPlanFromEvent derives the distinct fetch set from a final plan event.
func FetchPlanFromEvent(e FinalPlanEvent) []AssetFetch {
	// AssetSHAs owns the first-seen order and the deduplication of segment
	// files; this function only attaches the physical locator and the audio.
	order := e.AssetSHAs()
	bySHA := make(map[string]AssetFetch, len(order)+1)
	for _, s := range e.Segments {
		if _, ok := bySHA[s.SHA256]; ok {
			continue
		}
		bySHA[s.SHA256] = AssetFetch{SHA256: s.SHA256, AssetID: s.AssetID, Locator: "objects/" + s.SHA256}
	}
	if e.AudioSHA256 != "" {
		if _, ok := bySHA[e.AudioSHA256]; !ok {
			bySHA[e.AudioSHA256] = AssetFetch{SHA256: e.AudioSHA256, AssetID: e.AudioAssetID, Locator: "objects/" + e.AudioSHA256}
			order = append(order, e.AudioSHA256)
		}
	}
	out := make([]AssetFetch, 0, len(order))
	for _, sha := range order {
		out = append(out, bySHA[sha])
	}
	return out
}

// ConcurrencyFor caps the download pool. It never exceeds the number of
// distinct SHA files and stays below 6 to avoid starving ObjectStore.
func ConcurrencyFor(plan []AssetFetch, cap int) int {
	if len(plan) == 0 {
		return 0
	}
	if cap < 1 {
		cap = 1
	}
	if cap > 6 {
		cap = 6
	}
	if len(plan) < cap {
		return len(plan)
	}
	return cap
}

// SortedSHAs is only for deterministic reports; it never affects assembly order.
func SortedSHAs(plan []AssetFetch) []string {
	out := make([]string, 0, len(plan))
	for _, f := range plan {
		out = append(out, f.SHA256)
	}
	sort.Strings(out)
	return out
}
