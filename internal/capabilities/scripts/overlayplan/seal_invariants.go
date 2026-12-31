package overlayplan

// seal_invariants.go is the LAST read-only gate before a compiled overlay plan
// is fingerprinted. Rust owns scheduling; this boundary only verifies that no
// later Go transform reintroduced a conflict, moved a leaf out of its scene or
// shortened a readable hold. It does not reschedule anything: a violation is a
// typed error with both visual ids, never a silent drop.

import (
	"fmt"
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

type sealedSceneBounds struct {
	startMS int64
	endMS   int64
}

type sealedLeaf struct {
	id      string
	sceneID string
	groupID string
	class   string
	startMS int64
	endMS   int64
}

func overlaySceneBounds(resolved []contract.ResolvedScene) map[string]sealedSceneBounds {
	bounds := make(map[string]sealedSceneBounds, len(resolved))
	for _, scene := range resolved {
		if scene.DurationUS <= 0 {
			continue
		}
		id := strings.TrimSpace(scene.ID)
		bounds[id] = sealedSceneBounds{
			startMS: scene.TimelineStartUS / 1000,
			endMS:   (scene.TimelineStartUS + scene.DurationUS + 999) / 1000,
		}
	}
	return bounds
}

// isExclusiveSealedLeaf reports whether an item owns visual space. Chain
// containers, backgrounds and derived light leaks are composite/decorative
// layers: their children or host carry the invariant instead.
func isExclusiveSealedLeaf(item *capmodel.OverlayItem) bool {
	if item == nil {
		return false
	}
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	template := strings.ToLower(strings.TrimSpace(item.TemplateID))
	switch kind {
	case capmodel.KindPhraseChain, capmodel.KindImageChain, capmodel.KindMixedChain, capmodel.KindMapChain:
		return false
	}
	switch {
	case strings.Contains(kind, "background"), strings.Contains(kind, "light_leak"),
		strings.Contains(template, "background"), strings.Contains(template, "light_leak"):
		return false
	}
	switch kind {
	case "image", "entity_image", "entity_card", "text_phrase", "important_phrase",
		"phrase", "quote", "keyword", "number", "metric", "map", "chart", "data":
		return true
	}
	return strings.Contains(template, "date") || strings.Contains(template, "metric")
}

func isSealedChainContainer(item *capmodel.OverlayItem) bool {
	if item == nil {
		return false
	}
	for _, value := range []string{item.Kind, item.TemplateID} {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case strings.ToLower(capmodel.KindPhraseChain), strings.ToLower(capmodel.KindImageChain),
			strings.ToLower(capmodel.KindMixedChain), strings.ToLower(capmodel.KindMapChain),
			strings.ToLower(capmodel.TemplatePhraseChain), strings.ToLower(capmodel.TemplateMixedChain):
			return true
		}
	}
	return false
}

func sealedCollisionClass(item *capmodel.OverlayItem) string {
	if item == nil {
		return ""
	}
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	template := strings.ToLower(strings.TrimSpace(item.TemplateID))
	for _, value := range []string{kind, template} {
		switch {
		case strings.Contains(value, "image"), strings.Contains(value, "logo"), strings.Contains(value, "product"):
			return "image"
		case strings.Contains(value, "phrase"), strings.Contains(value, "quote"), strings.Contains(value, "keyword"):
			return "phrase"
		case strings.Contains(value, "date"), strings.Contains(value, "metric"), strings.Contains(value, "number"), strings.Contains(value, "chart"), value == "data":
			return "data"
		case strings.Contains(value, "map"):
			return "map"
		}
	}
	if kind == "" {
		return template
	}
	return kind
}

func validateSealedOverlayInvariants(plan *capmodel.OverlayPlan, resolved []contract.ResolvedScene) error {
	if plan == nil {
		return nil
	}
	bounds := overlaySceneBounds(resolved)
	byScene := make(map[string][]sealedLeaf)
	for i := range plan.Items {
		item := &plan.Items[i]
		sceneID := strings.TrimSpace(item.SceneID)
		if sceneID == "" {
			return fmt.Errorf("overlay plan seal: item %q has no owning scene", item.ID)
		}
		b, hasScene := bounds[sceneID]
		if !hasScene {
			return fmt.Errorf("overlay plan seal: item %q references unknown or untimed scene %q", item.ID, sceneID)
		}
		if item.EndMs <= item.StartMs {
			return fmt.Errorf("overlay plan seal: item %q has a non-positive window [%d,%d)", item.ID, item.StartMs, item.EndMs)
		}
		if item.StartMs < b.startMS || item.EndMs > b.endMS {
			return fmt.Errorf("overlay plan seal: item %q [%d,%d) escapes scene %s [%d,%d)", item.ID, item.StartMs, item.EndMs, sceneID, b.startMS, b.endMS)
		}
		if isPhraseItem(*item) && item.DurationUS > 0 && item.DurationUS < minimumPhraseHoldUS {
			return fmt.Errorf("overlay plan seal: phrase %q violates the readable hold (%dus < %dus)", item.ID, item.DurationUS, minimumPhraseHoldUS)
		}
		if isSealedChainContainer(item) {
			segments, ok := item.Segments()
			if !ok {
				return fmt.Errorf("overlay plan seal: chain %q has unreadable segments", item.ID)
			}
			for index, segment := range segments {
				startUS := segment.StartUS
				endUS := startUS + segment.DurationUS
				if segment.DurationUS <= 0 {
					return fmt.Errorf("overlay plan seal: chain %q segment %d has a non-positive window", item.ID, index)
				}
				startMS := startUS / 1000
				endMS := (endUS + 999) / 1000
				if startMS < b.startMS || endMS > b.endMS {
					return fmt.Errorf("overlay plan seal: chain %q segment %d [%d,%d) escapes scene %s [%d,%d)", item.ID, index, startMS, endMS, sceneID, b.startMS, b.endMS)
				}
				child := capmodel.OverlayItem{Kind: segment.Kind, TemplateID: segment.TemplateID}
				if isPhraseItem(child) && segment.DurationUS < minimumPhraseHoldUS {
					return fmt.Errorf("overlay plan seal: chain %q phrase segment %d violates the readable hold (%dus < %dus)", item.ID, index, segment.DurationUS, minimumPhraseHoldUS)
				}
				if !isExclusiveSealedLeaf(&child) {
					continue
				}
				groupID := strings.TrimSpace(segment.GroupID)
				if groupID == "" {
					groupID = strings.TrimSpace(item.GroupID)
				}
				// A chain is itself the owner of its ordered/cumulative leaves.
				// When neither the segment nor the container declares a wider
				// editorial group, use the container identity so intentional
				// overlap between its own children is not mistaken for two
				// independent overlays. Collisions with leaves outside this chain
				// still fail the seal.
				if groupID == "" {
					groupID = strings.TrimSpace(item.ID)
				}
				byScene[sceneID] = append(byScene[sceneID], sealedLeaf{
					id: fmt.Sprintf("%s/segment-%d", item.ID, index), sceneID: sceneID,
					groupID: groupID, class: sealedCollisionClass(&child), startMS: startMS, endMS: endMS,
				})
			}
			continue
		}
		if isExclusiveSealedLeaf(item) {
			byScene[sceneID] = append(byScene[sceneID], sealedLeaf{
				id: item.ID, sceneID: sceneID, groupID: strings.TrimSpace(item.GroupID), class: sealedCollisionClass(item),
				startMS: item.StartMs, endMS: item.EndMs,
			})
		}
	}
	// Compare both edges with the same ceil mapping on the canonical frame grid.
	// Using floor for starts and ceil for ends expands two adjacent millisecond
	// windows across a shared frame boundary and reports a false collision even
	// after the final scheduler has made them adjacent (for example 1000–3001
	// followed by 3001–5001 at 24 fps).
	frameOf := func(ms int64, ceil bool) int64 {
		if plan.FPSNum <= 0 || plan.FPSDen <= 0 {
			return ms
		}
		numerator := ms * int64(plan.FPSNum)
		denominator := 1000 * int64(plan.FPSDen)
		if ceil {
			return (numerator + denominator - 1) / denominator
		}
		return numerator / denominator
	}
	for scene, items := range byScene {
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].startMS != items[j].startMS {
				return items[i].startMS < items[j].startMS
			}
			if items[i].endMS != items[j].endMS {
				return items[i].endMS < items[j].endMS
			}
			return items[i].id < items[j].id
		})
		active := make([]sealedLeaf, 0, len(items))
		for _, current := range items {
			currentStart, currentEnd := frameOf(current.startMS, true), frameOf(current.endMS, true)
			kept := active[:0]
			for _, previous := range active {
				previousStart, previousEnd := frameOf(previous.startMS, true), frameOf(previous.endMS, true)
				if previousEnd <= currentStart {
					continue
				}
				kept = append(kept, previous)
				// Different authored lanes can intentionally compose in one
				// frame (for example a date card over an image). The seal checks
				// collisions within a lane; the planner owns cross-lane layout.
				if previous.class != current.class {
					continue
				}
				if currentEnd <= previousStart {
					continue
				}
				// A parent owns an intentional composition: its children are
				// co-located by construction and are not independent leaves.
				if group := strings.TrimSpace(previous.groupID); group != "" && group == strings.TrimSpace(current.groupID) {
					continue
				}
				return fmt.Errorf("overlay plan seal: scene %s: %q [%d,%d) overlaps %q [%d,%d)",
					scene, previous.id, previous.startMS, previous.endMS,
					current.id, current.startMS, current.endMS)
			}
			active = append(kept, current)
		}
	}
	return nil
}
