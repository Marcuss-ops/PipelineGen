package renderqueue

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const overlayPlanWireSchema = "renderinggen.overlay-plan.v1"

// ValidateOverlayPlanWire rejects a plan that the worker's strict semantic
// decoder cannot accept BEFORE any assets are staged or renders are fanned out
// (RJ-02). It names the node path and the offending key instead of letting the
// failure surface as a bare `json: unknown field` after GPU work.
func ValidateOverlayPlanWire(spec []byte) error {
	if len(spec) == 0 {
		return fmt.Errorf("overlay plan wire is empty")
	}
	var doc any
	if err := json.Unmarshal(spec, &doc); err != nil {
		return fmt.Errorf("overlay plan wire decode: %w", err)
	}
	root, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("overlay plan wire must be a JSON object")
	}
	version, _ := root["schema_version"].(string)
	if strings.TrimSpace(version) != overlayPlanWireSchema {
		return fmt.Errorf("overlay plan schema_version %q is not supported (want %q)", version, overlayPlanWireSchema)
	}
	return validateOverlayCompatibilityNode(doc, "$")
}

func validateOverlayCompatibilityNode(node any, path string) error {
	switch typed := node.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for k := range typed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			child := typed[key]
			childPath := path + "." + key
			if key == "transition_in" {
				fields := make([]string, 0)
				if block, ok := child.(map[string]any); ok {
					for field := range block {
						fields = append(fields, field)
					}
					sort.Strings(fields)
				}
				return fmt.Errorf("overlay plan node %s key %q (fields=%v) is not supported by the worker semantic lowering; render transitions via PipelineGen keyframes", childPath, key, fields)
			}
			if err := validateOverlayCompatibilityNode(child, childPath); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range typed {
			if err := validateOverlayCompatibilityNode(item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}
