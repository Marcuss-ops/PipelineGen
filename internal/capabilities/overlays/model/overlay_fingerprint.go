package model

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func (p OverlayPlan) FingerprintValue() string {
	copyPlan := p
	copyPlan.Items = append([]OverlayItem(nil), p.Items...)
	copyPlan.Fingerprint = ""
	// Destination routing must not invalidate a content/render fingerprint.
	copyPlan.DriveFolderID = ""
	for i := range copyPlan.Items {
		copyPlan.Items[i].RenderKey = ""
		// Params may carry typed values (chain_segments as []ChainSegment)
		// that the durable JSON checkpoint decodes into generic maps. Hash
		// the canonical wire form so the fingerprint survives that round
		// trip unchanged, exactly like the chain decoder expects.
		copyPlan.Items[i].Params = canonicalParamsMap(copyPlan.Items[i].Params)
	}
	b, _ := json.Marshal(copyPlan)
	if copyPlan.EditorialCompositionsEnabled && len(copyPlan.EditorialCompositions) > 0 {
		var wire map[string]json.RawMessage
		if json.Unmarshal(b, &wire) == nil {
			if compositions, err := json.Marshal(copyPlan.EditorialCompositions); err == nil {
				wire["editorial_compositions"] = compositions
				wire["editorial_compositions_enabled"] = json.RawMessage("true")
				b, _ = json.Marshal(wire)
			}
		}
	}
	h := digest.SHA256Bytes(b)
	return h
}

// CanonicalJSONBytes renders a free-form value in the transport-independent
// form a durable checkpoint round trip produces (generic values, sorted keys).
// Typed values (a []ChainSegment in params, say) marshal in Go field order in
// memory and in sorted-key order after decoding, which would make the plan
// identity depend on transport.
//
// This function is the ONE owner of that canonicalisation: overlays/model uses
// it for render keys and fingerprints, and scripts/finaljob reuses it for the
// digest document instead of keeping a second copy.
//
// A value that is already generic (the decoded checkpoint shape) encodes
// canonically in one pass — encoding/json sorts map keys — so the decode step
// is skipped. That is the production handoff path; typed producer output still
// pays the round trip and therefore keeps its existing bytes.
func CanonicalJSONBytes(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if jsonValueIsGeneric(value) {
		return raw, nil
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return raw, nil
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		return raw, nil
	}
	return canonical, nil
}

// jsonValueIsGeneric reports whether v is already in the generic form a JSON
// decode produces, where a single encode is canonical. float32 is deliberately
// excluded: widening it to float64 changes the printed value.
func jsonValueIsGeneric(v any) bool {
	switch value := v.(type) {
	case nil, string, bool, float64, int, int64, json.Number:
		return true
	case []any:
		for _, item := range value {
			if !jsonValueIsGeneric(item) {
				return false
			}
		}
		return true
	case map[string]any:
		for _, item := range value {
			if !jsonValueIsGeneric(item) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// canonicalParamsMap returns an item's free-form Params in canonical form. It
// is kept as a map because the plan fingerprint marshals it as a field.
func canonicalParamsMap(params map[string]any) map[string]any {
	if len(params) == 0 {
		return params
	}
	raw, err := CanonicalJSONBytes(params)
	if err != nil {
		return params
	}
	var canonical map[string]any
	if err := json.Unmarshal(raw, &canonical); err != nil {
		return params
	}
	return canonical
}

func ComputeRenderKey(p OverlayPlan, item OverlayItem) string {
	assetHashes := make([]string, 0, len(item.AssetRefs))
	for _, ref := range item.AssetRefs {
		assetHashes = append(assetHashes, strings.ToLower(strings.TrimSpace(ref.SHA256)))
	}
	sort.Strings(assetHashes)
	params, _ := CanonicalJSONBytes(item.Params)
	renderer := p.RendererVersion
	if renderer == "" {
		renderer = "chronon"
	}
	mapJSON := ""
	if item.Map != nil {
		raw, err := json.Marshal(item.Map)
		if err != nil {
			mapJSON = ""
		} else {
			mapJSON = string(raw)
		}
	}
	soundEffectJSON := ""
	if item.SoundEffect != nil {
		if raw, err := json.Marshal(item.SoundEffect); err == nil {
			soundEffectJSON = string(raw)
		}
	}
	frameJSON := ""
	if item.Frame != nil {
		if raw, err := json.Marshal(item.Frame); err == nil {
			frameJSON = string(raw)
		}
	}
	captionMotionParamsJSON := motionParamsJSON(item.CaptionMotionParams)
	captionStyleJSON := captionStyleJSON(item)
	styleJSON := ""
	if len(item.Style) > 0 {
		if raw, err := json.Marshal(item.Style); err == nil {
			styleJSON = string(raw)
		}
	}
	input := struct {
		Template, Text, Params, Renderer string
		Assets                           []string
		Width, Height, FPSNum, FPSDen    int
		StartMs, EndMs                   int64
		StartUS, DurationUS              int64
		PresetID                         string `json:"preset_id,omitempty"`
		ImagePresetID                    string `json:"image_preset_id,omitempty"`
		MotionID                         string `json:"motion_id,omitempty"`
		GroupMotionID                    string `json:"group_motion_id,omitempty"`
		MotionParams                     string `json:"motion_params,omitempty"`
		ImageLayers                      string `json:"image_layers,omitempty"`
		EntityCaption                    string `json:"entity_caption,omitempty"`
		EntityStyleID                    string `json:"entity_style_id,omitempty"`
		CaptionMotionID                  string `json:"caption_motion_id,omitempty"`
		CaptionMotionParams              string `json:"caption_motion_params,omitempty"`
		CaptionStyle                     string `json:"caption_style,omitempty"`
		Style                            string `json:"style,omitempty"`
		SoundEffect                      string `json:"sound_effect,omitempty"`
		Frame                            string `json:"frame,omitempty"`
		Map                              string `json:"map,omitempty"`
	}{
		item.TemplateID, item.Text, string(params), renderer, assetHashes, p.Width, p.Height, p.FPSNum, p.FPSDen, item.StartMs, item.EndMs, item.StartUS, item.DurationUS,
		item.PresetID, item.ImagePresetID, item.MotionID, item.GroupMotionID, motionParamsJSON(item.MotionParams), imageLayersJSON(item.ImageLayers), item.EntityCaption, item.EntityStyleID, item.CaptionMotionID, captionMotionParamsJSON, captionStyleJSON, styleJSON, soundEffectJSON, frameJSON, mapJSON,
	}
	b, _ := json.Marshal(input)
	h := digest.SHA256Bytes(b)
	return h
}

func captionStyleJSON(item OverlayItem) string {
	if item.CaptionFontFamily == "" && item.CaptionLayout == "" && item.CaptionColor == "" {
		return ""
	}
	raw, err := json.Marshal(struct {
		FontFamily string `json:"font_family,omitempty"`
		Layout     string `json:"layout,omitempty"`
		Color      string `json:"color,omitempty"`
	}{item.CaptionFontFamily, item.CaptionLayout, item.CaptionColor})
	if err != nil {
		return ""
	}
	return string(raw)
}

func motionParamsJSON(params map[string]any) string {
	if len(params) == 0 {
		return ""
	}
	b, _ := json.Marshal(params)
	return string(b)
}

func imageLayersJSON(layers []OverlayImageLayer) string {
	if len(layers) == 0 {
		return ""
	}
	// EntityID is producer-only correlation data, deliberately excluded from
	// the worker's image_layers schema. Hash only the renderer-owned fields.
	wireLayers := make([]OverlayImageLayer, len(layers))
	copy(wireLayers, layers)
	for index := range wireLayers {
		wireLayers[index].EntityID = ""
		// The run-level typography declaration is merged into caption params
		// only when the child did not declare an override. Hash that effective
		// value in the same payload slot RenderingGen consumes.
		if strings.TrimSpace(wireLayers[index].Caption) != "" {
			params := make(map[string]any, len(wireLayers[index].Params)+3)
			for key, value := range wireLayers[index].Params {
				params[key] = value
			}
			if wireLayers[index].CaptionFontFamily != "" {
				if _, explicit := params["font_family"]; !explicit {
					params["font_family"] = wireLayers[index].CaptionFontFamily
				}
			}
			if wireLayers[index].CaptionColor != "" {
				style, _ := params["style"].(map[string]any)
				if _, explicit := style["fill"]; !explicit {
					params["style"] = mergeFingerprintStyle(style, map[string]any{"fill": wireLayers[index].CaptionColor})
				}
			}
			wireLayers[index].Params = params
		}
	}
	b, _ := json.Marshal(wireLayers)
	return string(b)
}

func mergeFingerprintStyle(existing any, additions map[string]any) map[string]any {
	out := map[string]any{}
	if current, ok := existing.(map[string]any); ok {
		for key, value := range current {
			out[key] = value
		}
	}
	for key, value := range additions {
		out[key] = value
	}
	return out
}
