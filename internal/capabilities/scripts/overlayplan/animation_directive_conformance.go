package overlayplan

import (
	"fmt"
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ValidateExactAnimationDirectives checks the visible plan leaves after all
// planner and Go-side presentation transforms. Prefer/auto remain advisory;
// exact is a required contract and must fail before render submission when its
// scene, target, optional content, and motion do not identify exactly one leaf.
func ValidateExactAnimationDirectives(plan *capmodel.OverlayPlan, directives []scriptpkg.AnimationDirective) error {
	for index, directive := range directives {
		if directive.Mode != scriptpkg.AnimationDirectiveExact {
			continue
		}
		if strings.TrimSpace(directive.SceneRef) == "" || strings.TrimSpace(directive.MotionID) == "" {
			return fmt.Errorf("exact animation directive %d requires scene_ref and motion_id", index)
		}
		matches := 0
		visibleCandidates := make([]string, 0, 4)
		sceneCandidates := make([]string, 0, 8)
		if plan != nil {
			for itemIndex, item := range plan.Items {
				if strings.TrimSpace(item.SceneID) != strings.TrimSpace(directive.SceneRef) {
					continue
				}
				sceneCandidates = append(sceneCandidates, fmt.Sprintf("item[%d] id=%q kind=%q text=%q motion=%q", itemIndex, item.ID, item.Kind, strings.TrimSpace(item.Text), strings.TrimSpace(item.MotionID)))
				if itemMatchesExactAnimationDirective(item, directive) {
					matches++
				}
				if targetKindMatches(item.Kind, item.Text, directive.Target, directive.Content) {
					visibleCandidates = append(visibleCandidates, fmt.Sprintf("item[%d] id=%q kind=%q text=%q motion=%q", itemIndex, item.ID, item.Kind, strings.TrimSpace(item.Text), strings.TrimSpace(item.MotionID)))
				}
				if segments, ok := item.Segments(); ok {
					for segmentIndex, segment := range segments {
						sceneCandidates = append(sceneCandidates, fmt.Sprintf("item[%d].segment[%d] kind=%q text=%q motion=%q", itemIndex, segmentIndex, segment.Kind, strings.TrimSpace(segment.Text), strings.TrimSpace(segment.MotionID)))
						if segmentMatchesExactAnimationDirective(segment, directive) {
							matches++
						}
						if targetKindMatches(segment.Kind, segment.Text, directive.Target, directive.Content) {
							visibleCandidates = append(visibleCandidates, fmt.Sprintf("item[%d].segment[%d] kind=%q text=%q motion=%q", itemIndex, segmentIndex, segment.Kind, strings.TrimSpace(segment.Text), strings.TrimSpace(segment.MotionID)))
						}
					}
				}
			}
		}
		if matches != 1 {
			if len(visibleCandidates) > 8 {
				visibleCandidates = append(visibleCandidates[:8], fmt.Sprintf("... %d more", len(visibleCandidates)-8))
			}
			if len(sceneCandidates) > 12 {
				sceneCandidates = append(sceneCandidates[:12], fmt.Sprintf("... %d more", len(sceneCandidates)-12))
			}
			return fmt.Errorf("exact animation directive %d (scene=%q target=%q content=%q motion=%q) matched %d visible plan leaves; want exactly one; visible_candidates=%v scene_plan_items=%v", index, directive.SceneRef, directive.Target, strings.TrimSpace(directive.Content), directive.MotionID, matches, visibleCandidates, sceneCandidates)
		}
	}
	return validateExactChainSequences(plan, directives)
}

type exactChainMember struct {
	index   int
	content string
	scene   string
}

// validateExactChainSequences checks declared ordered date/number members
// against one visible chain. Proximity coalescing may add other chains, but it
// cannot substitute a nearby event for a requested sequence member.
func validateExactChainSequences(plan *capmodel.OverlayPlan, directives []scriptpkg.AnimationDirective) error {
	groups := make(map[string][]exactChainMember)
	for _, directive := range directives {
		id := strings.TrimSpace(directive.ChainSequenceID)
		if id == "" {
			continue
		}
		if directive.Mode != scriptpkg.AnimationDirectiveExact || strings.TrimSpace(directive.SceneRef) == "" || strings.TrimSpace(directive.Content) == "" {
			return fmt.Errorf("exact chain sequence %q requires exact members with scene_ref and content", id)
		}
		groups[id] = append(groups[id], exactChainMember{index: directive.SequenceIndex, content: strings.TrimSpace(directive.Content), scene: strings.TrimSpace(directive.SceneRef)})
	}
	for id, members := range groups {
		sort.Slice(members, func(i, j int) bool { return members[i].index < members[j].index })
		for index, member := range members {
			if member.index != index {
				return fmt.Errorf("exact chain sequence %q has duplicate or non-contiguous sequence_index values", id)
			}
			if member.scene != members[0].scene {
				return fmt.Errorf("exact chain sequence %q crosses scenes (%q and %q)", id, members[0].scene, member.scene)
			}
		}
		if len(members) < 2 {
			return fmt.Errorf("exact chain sequence %q requires at least two members", id)
		}
		found := false
		if plan != nil {
			for _, item := range plan.Items {
				if strings.TrimSpace(item.SceneID) != members[0].scene {
					continue
				}
				segments, ok := item.Segments()
				if !ok || len(segments) < len(members) {
					continue
				}
				cursor := 0
				for _, segment := range segments {
					if cursor < len(members) && strings.EqualFold(strings.TrimSpace(segment.Text), members[cursor].content) {
						cursor++
					}
				}
				if cursor == len(members) {
					found = true
					break
				}
			}
		}
		if !found {
			contents := make([]string, len(members))
			for index, member := range members {
				contents[index] = member.content
			}
			return fmt.Errorf("exact chain sequence %q is not present in order in one visible chain: %s", id, strings.Join(contents, " -> "))
		}
	}
	return nil
}

func itemMatchesExactAnimationDirective(item capmodel.OverlayItem, directive scriptpkg.AnimationDirective) bool {
	return targetKindMatches(item.Kind, item.Text, directive.Target, directive.Content) &&
		strings.TrimSpace(item.MotionID) == strings.TrimSpace(directive.MotionID)
}

func segmentMatchesExactAnimationDirective(segment capmodel.ChainSegment, directive scriptpkg.AnimationDirective) bool {
	return targetKindMatches(segment.Kind, segment.Text, directive.Target, directive.Content) &&
		strings.TrimSpace(segment.MotionID) == strings.TrimSpace(directive.MotionID)
}

func targetKindMatches(kind, text string, target scriptpkg.AnimationDirectiveTarget, content string) bool {
	kind = strings.ToLower(strings.TrimSpace(kind))
	targetMatch := false
	switch target {
	case scriptpkg.AnimationTargetDate:
		targetMatch = kind == "date" || kind == "timeline_date" || (kind == "number" && looksLikeYear(text))
	case scriptpkg.AnimationTargetMetric:
		targetMatch = kind == "metric" || kind == "number" || kind == "money"
	case scriptpkg.AnimationTargetImportantPhrase:
		targetMatch = strings.Contains(kind, "phrase")
	case scriptpkg.AnimationTargetEntityImage:
		targetMatch = strings.Contains(kind, "entity") && (strings.Contains(kind, "image") || kind == "entity_card")
	case scriptpkg.AnimationTargetCaption:
		targetMatch = kind == "caption" || strings.TrimSpace(text) != ""
	case scriptpkg.AnimationTargetImage:
		targetMatch = kind == "image" || strings.Contains(kind, "image")
	case scriptpkg.AnimationTargetMapCamera, scriptpkg.AnimationTargetMapComposition, scriptpkg.AnimationTargetMapLabel:
		targetMatch = kind == "map"
	default:
		return false
	}
	if !targetMatch {
		return false
	}
	content = strings.TrimSpace(content)
	return content == "" || strings.EqualFold(strings.TrimSpace(text), content)
}

func looksLikeYear(text string) bool {
	text = strings.TrimSpace(text)
	if len(text) != 4 {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
