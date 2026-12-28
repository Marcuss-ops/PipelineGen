package overlayplan

import (
	"fmt"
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
		if plan != nil {
			for _, item := range plan.Items {
				if strings.TrimSpace(item.SceneID) != strings.TrimSpace(directive.SceneRef) {
					continue
				}
				if itemMatchesExactAnimationDirective(item, directive) {
					matches++
				}
				if segments, ok := item.Segments(); ok {
					for _, segment := range segments {
						if segmentMatchesExactAnimationDirective(segment, directive) {
							matches++
						}
					}
				}
			}
		}
		if matches != 1 {
			return fmt.Errorf("exact animation directive %d (scene=%q target=%q content=%q motion=%q) matched %d visible plan leaves; want exactly one", index, directive.SceneRef, directive.Target, strings.TrimSpace(directive.Content), directive.MotionID, matches)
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
