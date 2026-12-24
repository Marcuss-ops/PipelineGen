package overlayproject

import (
	"fmt"
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func overlaySFXCueWindows(item capmodel.OverlayItem) []overlaySFXCueWindow {
	itemDurationMS := item.EndMs - item.StartMs
	if itemDurationMS <= 0 {
		return nil
	}
	if len(item.ImageLayers) == 0 {
		return []overlaySFXCueWindow{{startOffsetMS: 0, durationMS: itemDurationMS}}
	}
	starts := make([]int64, 0, len(item.ImageLayers))
	endByStart := make(map[int64]int64, len(item.ImageLayers))
	for _, layer := range item.ImageLayers {
		start := layer.StartMS
		end := layer.EndMS
		if start < 0 {
			start = 0
		}
		if end > itemDurationMS {
			end = itemDurationMS
		}
		if end <= start {
			continue
		}
		current, seen := endByStart[start]
		if !seen {
			starts = append(starts, start)
			endByStart[start] = end
			continue
		}
		if end > current {
			endByStart[start] = end
		}
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
	windows := make([]overlaySFXCueWindow, 0, len(starts))
	for _, start := range starts {
		windows = append(windows, overlaySFXCueWindow{startOffsetMS: start, durationMS: endByStart[start] - start})
	}
	return windows
}

// selectOverlayWhoosh picks a cue from stable plan/item/window/content
// identity, so retries are idempotent and different photos normally receive
// different cues. The pool is either the indexed SFX library projection or the
// built-in whoosh aliases when no library is indexed.
func selectOverlayWhoosh(aliases []string, plan *capmodel.OverlayPlan, item capmodel.OverlayItem, startOffsetMS int64) string {
	if len(aliases) == 0 {
		return ""
	}
	hashes := make([]string, 0, len(item.AssetRefs))
	for _, ref := range item.AssetRefs {
		hashes = append(hashes, strings.ToLower(strings.TrimSpace(ref.SHA256)))
	}
	sort.Strings(hashes)
	identity := fmt.Sprintf("%d:%s|%d:%s|%d|%s",
		len(plan.PlanID), plan.PlanID, len(item.ID), item.ID, startOffsetMS, strings.Join(hashes, ","))
	seed := digest.SHA256Sum([]byte(identity))
	return aliases[int(seed[0])%len(aliases)]
}
