package renderqueue

import (
	"encoding/json"
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// A summary composition is authored in absolute plan microseconds. The child
// plan is one clip rebased to time zero, so the sidecar must be rebased with
// it exactly like a chain segment. RenderingGen validates every point inside
// the child window; without this step the first point at, say, 12s would sit
// outside a 4s child and the whole render would fail closed.
//
// Only the composition naming the host item is kept. A child is one render
// unit and must never inherit an unrelated summary.
func appendEditorialSummaryComposition(child *capmodel.OverlayPlan, compositions []json.RawMessage, source capmodel.OverlayItem, windowUS int64) error {
	if child == nil || !child.EditorialCompositionsEnabled {
		return nil
	}
	if windowUS <= 0 {
		return fmt.Errorf("summary host %q has no positive child window", source.ID)
	}
	for _, raw := range compositions {
		rebased, matched, err := rebaseSummaryComposition(raw, source.ID, source.StartUS, windowUS)
		if err != nil {
			return fmt.Errorf("summary host %q: %w", source.ID, err)
		}
		if !matched {
			continue
		}
		child.EditorialCompositions = []json.RawMessage{rebased}
		return nil
	}
	return fmt.Errorf("summary host %q has no matching editorial composition", source.ID)
}

// rebaseSummaryComposition shifts the matching summary member and its points
// into child-local time. Everything else in the document is preserved
// verbatim, including fields this package does not understand.
func rebaseSummaryComposition(raw json.RawMessage, memberID string, startUS, windowUS int64) (json.RawMessage, bool, error) {
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, false, fmt.Errorf("decode editorial composition: %w", err)
	}
	members, ok := document["members"].([]any)
	if !ok || len(members) == 0 {
		return nil, false, nil
	}
	for _, entry := range members {
		member, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(stringValue(member["member_id"])) != strings.TrimSpace(memberID) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(stringValue(member["kind"])), capmodel.KindSummary) {
			return nil, false, fmt.Errorf("member %q is not a summary", memberID)
		}
		points, ok := member["points"].([]any)
		if !ok || len(points) == 0 {
			return nil, false, fmt.Errorf("summary member %q has no points", memberID)
		}
		for index, entry := range points {
			point, ok := entry.(map[string]any)
			if !ok {
				return nil, false, fmt.Errorf("summary point %d is not an object", index)
			}
			pointStart, ok := int64Value(point["start_us"])
			if !ok {
				return nil, false, fmt.Errorf("summary point %d has no start_us", index)
			}
			pointDuration, ok := int64Value(point["duration_us"])
			if !ok || pointDuration <= 0 {
				return nil, false, fmt.Errorf("summary point %d has no positive duration_us", index)
			}
			rebasedStart := pointStart - startUS
			if rebasedStart < 0 || rebasedStart+pointDuration > windowUS {
				return nil, false, fmt.Errorf("summary point %d window [%d,%d) escapes the %dus child", index, rebasedStart, rebasedStart+pointDuration, windowUS)
			}
			point["start_us"] = rebasedStart
		}
		member["start_us"] = int64(0)
		member["duration_us"] = windowUS
		window, ok := document["window"].(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("editorial composition has no window")
		}
		window["start_us"] = int64(0)
		window["duration_us"] = windowUS
		encoded, err := json.Marshal(document)
		if err != nil {
			return nil, false, fmt.Errorf("encode rebased editorial composition: %w", err)
		}
		return encoded, true, nil
	}
	return nil, false, nil
}

func stringValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func int64Value(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), true
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case json.Number:
		parsed, err := typed.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}
