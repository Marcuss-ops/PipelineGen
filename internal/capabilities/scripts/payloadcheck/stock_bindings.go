package payloadcheck

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// StockBindingErrors proves that an explicit stock binding can be resolved
// against the payload's own segments.
//
// GenerationEnvelopeV2.Validate can only check the shape of stock_bindings.
// The runtime resolves a binding by its IDENTITY (segment_id, then scene_id)
// and, when the payload also declared an index, requires that index to agree
// with the segment position. A payload that names the right segment and keeps
// the index of a different one used to bind the middle of the script and leave
// the epilogue without stock; the run then died at the final job with
// "clip-only scene has no certified rendered clip" (2026-12-06, ticket 02).
//
// Only segment_id can be proven here: scene_id names a scene the generator
// creates at runtime. An identity the payload declares but the segments do
// not contain is a definite defect and is refused.
func StockBindingErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil {
		return nil
	}
	var out []string
	for i := range env.Items {
		item := &env.Items[i]
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		out = append(out, stockBindingErrors(item, ref)...)
	}
	return out
}

func stockBindingErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	bindings := item.Output.StockBindings
	if len(bindings) == 0 {
		return nil
	}
	position := make(map[string]int, len(item.ScriptParams.Segments))
	for i, segment := range item.ScriptParams.Segments {
		id := strings.TrimSpace(segment.ID)
		if id == "" {
			continue
		}
		if _, exists := position[id]; !exists {
			position[id] = i
		}
	}
	seen := make(map[int]int, len(bindings))
	sceneSeen := make(map[string]int, len(bindings))
	var out []string
	for i, binding := range bindings {
		// A cliprender_* asset is a fragment the renderer already prepared, not
		// a stock source. Binding it as stock produced a late failure (or the
		// wrong visual) after the run had already paid for TTS and overlays.
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(binding.AssetID)), "cliprender_") {
			out = append(out, fmt.Sprintf("%s: STOCK_BINDING_IS_PREPARED_FRAGMENT: stock_bindings[%d] names %q, a prepared fragment; use a catalog clip asset or a stock-pool folder_id", ref, i, binding.AssetID))
			continue
		}
		segmentID := strings.TrimSpace(binding.SegmentID)
		target := -1
		switch {
		case segmentID != "":
			pos, declared := position[segmentID]
			if !declared {
				out = append(out, fmt.Sprintf("%s: STOCK_BINDING_UNBOUND: stock_bindings[%d] segment_id %q is not a script_params.segments id", ref, i, segmentID))
				continue
			}
			if binding.IndexSet && binding.Index != pos {
				out = append(out, fmt.Sprintf("%s: STOCK_BINDING_INDEX_MISMATCH: stock_bindings[%d] segment_id %q sits at segment position %d but declares index %d; the runtime would bind a different scene", ref, i, segmentID, pos, binding.Index))
			}
			target = pos
		case strings.TrimSpace(binding.SceneID) != "":
			// The payload does not own runtime scene ids; the binding stays
			// accepted and is de-duplicated by its declared id.
			sceneID := strings.TrimSpace(binding.SceneID)
			if prior, duplicate := sceneSeen[sceneID]; duplicate {
				out = append(out, fmt.Sprintf("%s: STOCK_BINDING_DUPLICATE: stock_bindings[%d] and stock_bindings[%d] both target scene_id %q", ref, prior, i, sceneID))
			}
			sceneSeen[sceneID] = i
			continue
		default:
			pos, ok := stockBindingPosition(item, binding)
			if !ok {
				out = append(out, fmt.Sprintf("%s: STOCK_BINDING_INDEX_OUT_OF_RANGE: stock_bindings[%d] index %d is outside the %d script segments", ref, i, binding.Index, len(item.ScriptParams.Segments)))
				continue
			}
			target = pos
		}
		if prior, duplicate := seen[target]; duplicate {
			out = append(out, fmt.Sprintf("%s: STOCK_BINDING_DUPLICATE: stock_bindings[%d] and stock_bindings[%d] both target segment position %d", ref, prior, i, target))
			continue
		}
		seen[target] = i
	}
	return out
}

// stockBindingPosition is the ONE resolution of a stock binding to a script
// segment: segment_id first, then the declared index. scene_id is a runtime
// identity the payload cannot prove here, so it resolves to nothing. Both the
// binding validator and the visual-coverage gate use this function; a second
// copy of the rule is how one gate accepts a placement the other cannot see.
func stockBindingPosition(item *scriptpkg.GenerationItemV2, binding scriptpkg.StockBindingInput) (int, bool) {
	if item == nil {
		return 0, false
	}
	if segmentID := strings.TrimSpace(binding.SegmentID); segmentID != "" {
		for i := range item.ScriptParams.Segments {
			if strings.TrimSpace(item.ScriptParams.Segments[i].ID) == segmentID {
				return i, true
			}
		}
		return 0, false
	}
	if strings.TrimSpace(binding.SceneID) != "" {
		return 0, false
	}
	if binding.Index >= 0 && binding.Index < len(item.ScriptParams.Segments) {
		return binding.Index, true
	}
	return 0, false
}
