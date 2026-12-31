// Package overlays owns overlay-specific policy used by the scripts capability.
package overlays

import (
	"encoding/json"
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// BackgroundFromPayload projects a kernel background into the render plan
// domain while retaining verified asset references and style fields.
func BackgroundFromPayload(src *scriptpkg.OverlayBackgroundSpec) *capmodel.OverlayBackground {
	if src == nil {
		return nil
	}
	background := &capmodel.OverlayBackground{
		Kind: src.Kind, Color: append([]float64(nil), src.Color...), Fit: src.Fit,
		Opacity: src.Opacity, Loop: src.Loop,
	}
	if params := StyleParams(src.Style); params != nil {
		if style, ok := params["style"].(map[string]any); ok {
			background.Style = style
		}
	}
	if src.AssetID != "" || src.URL != "" || src.SHA256 != "" {
		background.AssetRefs = []capmodel.OverlayAssetRef{{
			AssetID: src.AssetID, URL: src.URL, LocalPath: src.LocalPath,
			SHA256: src.SHA256, MediaType: src.MediaType,
		}}
	}
	return background
}

// StyleParams projects the script kernel's runtime style specification to
// renderer parameters. Returned nested maps and slices are owned by the result.
func StyleParams(style *scriptpkg.OverlayStyleSpec) map[string]any {
	if style == nil {
		return nil
	}
	params := map[string]any{}
	applyStyleColor(params, style.Color)
	applyStyleSize(params, style.Size)
	if style.FontFamily != "" {
		params["font_family"] = style.FontFamily
	}
	if style.StrokeColor != "" {
		params["stroke_color"] = style.StrokeColor
	}
	applyCardBackground(params, style.CardBackground)
	applyGlowParams(params, style)
	applyCursorParams(params, style.Cursor)
	applyImageParams(params, style.Image)
	applyTextShadowParams(params, style.Shadow)
	return params
}

func applyStyleColor(params map[string]any, color []float64) {
	if len(color) == 0 {
		return
	}
	fill := rgbaHex(color)
	params["color"] = append([]float64(nil), color...)
	params["fill"] = fill
	params["style"] = map[string]any{"fill": fill}
}

func applyStyleSize(params map[string]any, size *scriptpkg.OverlaySizeSpec) {
	if size == nil {
		return
	}
	if size.Width != nil {
		params["box_width"] = *size.Width
		params["width"] = *size.Width
	}
	if size.Height != nil {
		params["box_height"] = *size.Height
		params["height"] = *size.Height
	}
	if size.FontSize != nil {
		params["style"] = mergeStyleParam(params["style"], map[string]any{"font_size": *size.FontSize})
		params["font_size_px"] = *size.FontSize
	}
}

func applyCardBackground(params map[string]any, background *scriptpkg.OverlayCardBackgroundSpec) {
	if background == nil {
		return
	}
	plate := map[string]any{"color": background.Color}
	if background.Opacity != nil {
		plate["opacity"] = *background.Opacity
	}
	if background.Radius != nil {
		plate["radius"] = *background.Radius
	}
	if len(background.Padding) > 0 {
		plate["padding"] = append([]float64(nil), background.Padding...)
	}
	if background.Stroke != nil {
		plate["stroke"] = map[string]any{
			"color": background.Stroke.Color,
			"width": background.Stroke.Width,
		}
	}
	if shadow := cardBackgroundShadow(background.Shadow); shadow != nil {
		plate["shadow"] = shadow
	}
	if len(background.Motions) > 0 {
		plate["motions"] = append([]string(nil), background.Motions...)
	}
	params["style"] = mergeStyleParam(params["style"], map[string]any{"background": plate})
}

func cardBackgroundShadow(spec *scriptpkg.OverlayCardBackgroundShadowSpec) map[string]any {
	if spec == nil {
		return nil
	}
	shadow := map[string]any{}
	if spec.Color != "" {
		shadow["color"] = spec.Color
	}
	if spec.Opacity != nil {
		shadow["opacity"] = *spec.Opacity
	}
	if spec.Blur != nil {
		shadow["blur"] = *spec.Blur
	}
	if len(spec.Offset) == 2 {
		shadow["offset"] = append([]float64(nil), spec.Offset...)
	}
	return shadow
}

// applyGlowParams projects the glow, tracking and stroke sizes. An explicit
// zero disables the effect: the renderer consumes the zero in
// applyTextRuntimeOverrides and clears the preset/role effect there, while
// omitting the key would let the phrase preset's glow (42) and stroke (3.5)
// survive a payload that asked for neither. GlowColor is independent of the
// radius: a color-only override recolors an existing motion/preset glow.
func applyGlowParams(params map[string]any, style *scriptpkg.OverlayStyleSpec) {
	if style.GlowSize != nil {
		params["glow_size"] = *style.GlowSize
	}
	if style.GlowIntensity != nil {
		params["glow_intensity"] = *style.GlowIntensity
	}
	if style.LetterSpacing != nil {
		params["letter_spacing_percent"] = *style.LetterSpacing
	}
	if style.GlowColor != "" {
		params["glow_color"] = style.GlowColor
		if style.GlowSize != nil && *style.GlowSize > 0 {
			params["style"] = mergeStyleParam(params["style"], map[string]any{
				"glow": map[string]any{"color": style.GlowColor},
			})
		}
	}
	if style.StrokeSize != nil {
		params["stroke_size"] = *style.StrokeSize
	}
}

func applyCursorParams(params map[string]any, cursor *scriptpkg.OverlayCursorStyleSpec) {
	if cursor == nil {
		return
	}
	if cursor.Color != "" {
		params["cursor_color"] = cursor.Color
	}
	if cursor.Width != nil {
		params["cursor_width_px"] = *cursor.Width
	}
	if cursor.Height != nil {
		params["cursor_height_px"] = *cursor.Height
	}
	if cursor.Blink != nil {
		params["cursor_blink"] = *cursor.Blink
	}
}

// ApplyOverlayTransitions projects the run-level entrance/exit onto the
// renderer's motion windows. RenderingGen reads motion_params.enter_frames and
// motion_params.exit_frames; a private params.animation block was never
// consumed, so a payload could select a transition and see no animation at
// all. An explicit per-item window (animation_directives) is more specific and
// is preserved.
func ApplyOverlayTransitions(item *capmodel.OverlayItem, style *scriptpkg.OverlayStyleSpec) {
	if item == nil || style == nil {
		return
	}
	item.MotionParams, _ = ApplyOverlayTransitionWindows(item.MotionParams, style)
	for i := range item.ImageLayers {
		item.ImageLayers[i].MotionParams, _ = ApplyOverlayTransitionWindows(item.ImageLayers[i].MotionParams, style)
	}
}

// ApplyOverlayTransitionWindows returns a params map with the run-level
// windows applied and reports whether it changed anything. The input map is
// never mutated: a projection must not rewrite a map the caller still owns.
// An entrance with zero frames keeps the preset's certified default; an
// explicit zero exit disables the preset's exit, which is how a payload asks
// for an in-only transition.
func ApplyOverlayTransitionWindows(params map[string]any, style *scriptpkg.OverlayStyleSpec) (map[string]any, bool) {
	if style == nil {
		return params, false
	}
	out := cloneOverlayParams(params)
	changed := applyTransitionWindow(out, style.TransitionIn, "enter_frames", false)
	changed = applyTransitionWindow(out, style.TransitionOut, "exit_frames", true) || changed
	if !changed {
		return params, false
	}
	return out, true
}

func cloneOverlayParams(params map[string]any) map[string]any {
	out := make(map[string]any, len(params))
	for key, value := range params {
		out[key] = value
	}
	return out
}

// plannerDefaultEnterFrames is the entrance the Rust planner stamps on every
// phrase, image and number item (cascade's certified 8-frame snap). The value
// is a planner default, not a caller decision: a run-level transition may
// replace it. Any other value came from animation_directives, which stays the
// more specific choice, so it is preserved.
const plannerDefaultEnterFrames = 8

func applyTransitionWindow(params map[string]any, transition *scriptpkg.OverlayTransitionSpec, key string, explicitZero bool) bool {
	if transition == nil {
		return false
	}
	if transition.DurationFrames == 0 && !explicitZero {
		return false
	}
	if existing, exists := params[key]; exists {
		// Only the planner's entrance default is replaceable. A distinct
		// entrance (an explicit animation directive) wins, and the planner does
		// not stamp exits, so an existing exit is always explicit.
		if key != "enter_frames" || transitionFrames(existing) != plannerDefaultEnterFrames {
			return false
		}
	}
	params[key] = transition.DurationFrames
	return true
}

// transitionFrames reads a motion-window value from a params map. Rust emits
// JSON numbers (float64); Go-constructed plans may hold ints.
func transitionFrames(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case float32:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case json.Number:
		n, err := typed.Int64()
		if err != nil {
			return -1
		}
		return int(n)
	default:
		return -1
	}
}

func applyImageParams(params map[string]any, image *scriptpkg.OverlayImageStyleSpec) {
	if image == nil {
		return
	}
	applyImageGeometry(params, image)
	applyImageGlow(params, image.Glow)
	applyImageBorder(params, image.Border)
	applyImageStroke(params, image.Stroke)
	applyImageShadow(params, image.Shadow)
}

func applyImageGeometry(params map[string]any, image *scriptpkg.OverlayImageStyleSpec) {
	if image.Width != nil {
		params["image_width"] = *image.Width
	}
	if image.Height != nil {
		params["image_height"] = *image.Height
	}
	if image.PositionX != nil {
		params["image_position_x"] = *image.PositionX
	}
	if image.PositionY != nil {
		params["image_position_y"] = *image.PositionY
	}
	if image.Radius != nil {
		params["image_radius"] = *image.Radius
	}
	if image.Bounded != nil {
		params["image_bounded"] = *image.Bounded
	}
	if image.Fit != "" {
		params["image_fit"] = image.Fit
	}
}

func applyImageGlow(params map[string]any, glow *scriptpkg.OverlayImageGlowSpec) {
	if glow == nil {
		return
	}
	radius, intensity, color := 24.0, 0.25, "#FFFFFF"
	if glow.Radius != nil {
		radius = *glow.Radius
	}
	if glow.Intensity != nil {
		intensity = *glow.Intensity
	}
	if glow.Color != "" {
		color = glow.Color
	}
	if radius > 0 && intensity > 0 {
		params["image_glow_radius"] = radius
		params["image_glow_intensity"] = intensity
		params["image_glow_color"] = color
	}
}

func applyImageBorder(params map[string]any, border *scriptpkg.OverlayImageBorder) {
	if border == nil {
		return
	}
	params["image_border_width"] = border.Width
	if border.Color != "" {
		params["image_border_color"] = border.Color
	}
	if border.Radius != nil {
		params["image_border_radius"] = *border.Radius
	}
}

func applyImageStroke(params map[string]any, stroke *scriptpkg.OverlayImageStroke) {
	if stroke == nil {
		return
	}
	params["image_stroke_width"] = stroke.Width
	if stroke.Color != "" {
		params["image_stroke_color"] = stroke.Color
	}
}

func applyImageShadow(params map[string]any, shadow *scriptpkg.OverlayShadowSpec) {
	if shadow == nil {
		return
	}
	params["image_shadow_enabled"] = shadow.Enabled
	if shadow.Color != "" {
		params["image_shadow_color"] = shadow.Color
	}
	if shadow.Opacity != nil {
		params["image_shadow_opacity"] = *shadow.Opacity
	}
	if shadow.Blur != nil {
		// Keep the flat override inside the same native GPU range as the
		// capped Frame; frameFromImageParams would otherwise overwrite the
		// 10 px Frame value with the larger flat one.
		params["image_shadow_blur"] = *shadow.Blur
	}
	if len(shadow.Offset) >= 1 {
		params["image_shadow_offset_x"] = shadow.Offset[0]
	}
	if len(shadow.Offset) >= 2 {
		params["image_shadow_offset_y"] = shadow.Offset[1]
	}
}

func applyTextShadowParams(params map[string]any, shadow *scriptpkg.OverlayShadowSpec) {
	if shadow == nil {
		return
	}
	opacity, blur, offsetX, offsetY := 0.7, 8.0, 0.0, 4.0
	if !shadow.Enabled {
		opacity, blur, offsetX, offsetY = 0, 0, 0, 0
	}
	if shadow.Opacity != nil {
		opacity = *shadow.Opacity
	}
	if shadow.Blur != nil {
		blur = *shadow.Blur
	}
	if len(shadow.Offset) >= 2 {
		offsetX, offsetY = shadow.Offset[0], shadow.Offset[1]
	}
	resolved := map[string]any{}
	if shadow.Color != "" {
		resolved["color"] = shadow.Color
	}
	resolved["opacity"], resolved["blur"] = opacity, blur
	resolved["offset"] = []float64{offsetX, offsetY}
	params["style"] = mergeStyleParam(params["style"], map[string]any{"shadow": resolved})
	params["shadow_opacity"], params["shadow_blur_px"] = opacity, blur
	params["shadow_offset_x_px"], params["shadow_offset_y_px"] = offsetX, offsetY
}

// ImageFrame projects border, stroke, shadow and radius styling to a plan item.
func ImageFrame(style *scriptpkg.OverlayImageStyleSpec) *capmodel.OverlayItemFrame {
	if style == nil {
		return nil
	}
	frame := &capmodel.OverlayItemFrame{}
	if style.Border != nil && style.Border.Width > 0 {
		frame.Border = &capmodel.OverlayItemFrameBorder{WidthPX: style.Border.Width, Color: style.Border.Color}
		if style.Border.Radius != nil {
			frame.Border.RadiusPX = *style.Border.Radius
		}
	}
	if style.Stroke != nil && style.Stroke.Width > 0 {
		frame.Stroke = &capmodel.OverlayItemFrameStroke{WidthPX: style.Stroke.Width, Color: style.Stroke.Color}
	}
	if style.Shadow != nil && style.Shadow.Enabled {
		color := style.Shadow.Color
		if color == "" {
			color = "#000000"
		}
		// Chronon certifies separable blur on the strict Vulkan path through
		// 10 px. Keep generated image cards inside that native-GPU range.
		shadow := &capmodel.OverlayItemFrameShadow{Color: color, Opacity: 0.7, BlurPX: 10, OffsetYP: 6}
		if style.Shadow.Opacity != nil {
			shadow.Opacity = *style.Shadow.Opacity
		}
		if style.Shadow.Blur != nil {
			shadow.BlurPX = *style.Shadow.Blur
		}
		if len(style.Shadow.Offset) > 0 {
			shadow.OffsetXP = style.Shadow.Offset[0]
		}
		if len(style.Shadow.Offset) > 1 {
			shadow.OffsetYP = style.Shadow.Offset[1]
		}
		frame.Shadow = shadow
	}
	if style.Radius != nil {
		frame.ClipRadiusPX = *style.Radius
	}
	if frame.Border == nil && frame.Shadow == nil && frame.Stroke == nil && frame.ClipRadiusPX == 0 {
		return nil
	}
	return frame
}

// ImageBackdropParams projects the standalone-image backdrop treatment into
// the renderer's params.image_backdrop block. Unset values stay absent so the
// renderer's verified defaults apply; the grid is emitted as its own nested
// object because line/dot geometry is a closed contract.
func ImageBackdropParams(backdrop *scriptpkg.OverlayImageBackdropSpec) map[string]any {
	if backdrop == nil {
		return nil
	}
	params := map[string]any{}
	if backdrop.Zoom != nil {
		params["zoom"] = *backdrop.Zoom
	}
	if backdrop.BlurPX != nil {
		params["blur_px"] = *backdrop.BlurPX
	}
	if grid := backdrop.Grid; grid != nil {
		gridParams := map[string]any{}
		if grid.Enabled != nil {
			gridParams["enabled"] = *grid.Enabled
		}
		if grid.Scope != "" {
			gridParams["scope"] = grid.Scope
		}
		if grid.Style != "" {
			gridParams["style"] = grid.Style
		}
		if grid.Color != "" {
			gridParams["color"] = grid.Color
		}
		if grid.SpacingPX != nil {
			gridParams["spacing_px"] = *grid.SpacingPX
		}
		if grid.LineWidthPX != nil {
			gridParams["line_width_px"] = *grid.LineWidthPX
		}
		if grid.DotRadiusPX != nil {
			gridParams["dot_radius_px"] = *grid.DotRadiusPX
		}
		if grid.Opacity != nil {
			gridParams["opacity"] = *grid.Opacity
		}
		params["grid"] = gridParams
	}
	return params
}

// MergeRuntimeTextStyleParams applies the canonical run-level typography to
// one text-bearing item while preserving its geometry and image controls.
// Payload projection still needs it for chain segments, which are assembled
// after the planner has normalized presentation fonts.
func MergeRuntimeTextStyleParams(params, styleParams map[string]any) map[string]any {
	out := make(map[string]any, len(params)+len(styleParams))
	for key, value := range params {
		out[key] = value
	}
	for key, value := range styleParams {
		if key == "style" {
			if nested, ok := value.(map[string]any); ok {
				out[key] = mergeStyleParam(out[key], nested)
			}
			continue
		}
		if IsRuntimeTextStyleParam(key) {
			out[key] = value
		}
	}
	return out
}

// MergeImageStyle overlays a per-pin image style on the run-level one. Every
// field the pin leaves unset keeps the run-level value, so overlay_images[].
// style names only what is different about that photo; a declared effects
// stack replaces the run-level stack (an empty list is not a declaration).
func MergeImageStyle(base, override *scriptpkg.OverlayImageStyleSpec) *scriptpkg.OverlayImageStyleSpec {
	if base == nil {
		return override
	}
	if override == nil {
		return base
	}
	merged := *base
	if override.Width != nil {
		merged.Width = override.Width
	}
	if override.Height != nil {
		merged.Height = override.Height
	}
	if override.PositionX != nil {
		merged.PositionX = override.PositionX
	}
	if override.PositionY != nil {
		merged.PositionY = override.PositionY
	}
	if override.Radius != nil {
		merged.Radius = override.Radius
	}
	if override.Border != nil {
		merged.Border = override.Border
	}
	if override.Stroke != nil {
		merged.Stroke = override.Stroke
	}
	if override.Shadow != nil {
		merged.Shadow = override.Shadow
	}
	if override.Glow != nil {
		merged.Glow = override.Glow
	}
	if override.Bounded != nil {
		merged.Bounded = override.Bounded
	}
	if override.Fit != "" {
		merged.Fit = override.Fit
	}
	if len(override.Effects) > 0 {
		merged.Effects = override.Effects
	}
	if override.Grid != nil {
		merged.Grid = mergeImageGrid(base.Grid, override.Grid)
	}
	if override.Backdrop != nil {
		merged.Backdrop = override.Backdrop
	}
	return &merged
}

// mergeImageGrid overlays the supplied grid keys on the base grid. The grid
// block is all-optional by contract, so a pin can, for example, turn the grid
// off without restating its style, colour or spacing.
func mergeImageGrid(base, override *scriptpkg.OverlayImageGridSpec) *scriptpkg.OverlayImageGridSpec {
	if base == nil {
		return override
	}
	if override == nil {
		return base
	}
	merged := *base
	if override.Enabled != nil {
		merged.Enabled = override.Enabled
	}
	if override.Scope != "" {
		merged.Scope = override.Scope
	}
	if override.Style != "" {
		merged.Style = override.Style
	}
	if override.Color != "" {
		merged.Color = override.Color
	}
	if override.SpacingPX != nil {
		merged.SpacingPX = override.SpacingPX
	}
	if override.LineWidthPX != nil {
		merged.LineWidthPX = override.LineWidthPX
	}
	if override.DotRadiusPX != nil {
		merged.DotRadiusPX = override.DotRadiusPX
	}
	if override.Opacity != nil {
		merged.Opacity = override.Opacity
	}
	return &merged
}

func ApplyImageStyle(item *capmodel.OverlayItem, style *scriptpkg.OverlayImageStyleSpec) {
	if item == nil || style == nil {
		return
	}
	params := StyleParams(&scriptpkg.OverlayStyleSpec{Image: style})
	if len(params) > 0 {
		if item.Params == nil {
			item.Params = map[string]any{}
		}
		for key, value := range params {
			if strings.HasPrefix(key, "image_glow_") {
				item.Params[key] = value
				continue
			}
			if strings.HasPrefix(key, "image_") {
				item.Params[strings.TrimPrefix(key, "image_")] = value
			}
		}
	}
	// A plain photo card may author only its height. The planner stamps a
	// default width (1340) on every still, which would pin the card to a shape
	// the photo does not have and force a cover crop; dropping it lets
	// RenderingGen derive the width from the materialized asset's aspect.
	// Entity cards keep their authored square geometry.
	if item.Kind == "image" && style.Height != nil && style.Width == nil && item.Params != nil {
		delete(item.Params, "width")
		delete(item.Params, "box_width")
	}
	// image_backdrop reuses the photo as a full-canvas blurred background.
	// Standalone images and image_chain items carry it at item level; a
	// co-present entity portrait composite projects it per member, because one
	// shared background would blur a sibling's photo behind every card.
	if backdrop := ImageBackdropParams(style.Backdrop); backdrop != nil &&
		(len(item.ImageLayers) == 0 || item.Kind == string(capmodel.KindEntityImage)) {
		if item.Params == nil {
			item.Params = map[string]any{}
		}
		item.Params["image_backdrop"] = backdrop
	}
	ApplyImageTreatments(item, style)
	item.Frame = ImageFrame(style)
	for i := range item.ImageLayers {
		if item.ImageLayers[i].Params == nil {
			item.ImageLayers[i].Params = map[string]any{}
		}
		for key, value := range params {
			if strings.HasPrefix(key, "image_glow_") {
				item.ImageLayers[i].Params[key] = value
				continue
			}
			if strings.HasPrefix(key, "image_") {
				item.ImageLayers[i].Params[strings.TrimPrefix(key, "image_")] = value
			}
		}
		item.ImageLayers[i].Frame = ImageFrame(style)
	}
	NormalizeEntityImageLayer(item)
	item.RenderKey = ""
}

// NormalizeEntityImageLayer removes the legacy image radius override while
// preserving the planner's centered hero geometry and caption-safe vertical
// position.
func NormalizeEntityImageLayer(item *capmodel.OverlayItem) {
	if item == nil || item.Kind != string(capmodel.KindEntityImage) {
		return
	}
	if item.Params != nil {
		delete(item.Params, "radius")
	}
	for i := range item.ImageLayers {
		if item.ImageLayers[i].Params != nil {
			delete(item.ImageLayers[i].Params, "radius")
		}
	}
}

// IsImageOverlayKind reports kinds lowered by RenderingGen as image-backed
// overlay content, independent of whether the producer has attached its asset
// refs yet (chain segments own their asset refs separately).
func IsImageOverlayKind(kind string) bool {
	switch kind {
	case "image", string(capmodel.KindEntityImage), string(capmodel.KindEntityCard), string(capmodel.KindImagePopup), string(capmodel.KindProduct), string(capmodel.KindLogo):
		return true
	default:
		return false
	}
}

// IsAssetImageOverlayItem reports image-backed overlay items except map plans.
func IsAssetImageOverlayItem(item capmodel.OverlayItem) bool {
	if item.Map != nil || len(item.AssetRefs) == 0 {
		return false
	}
	return IsImageOverlayKind(item.Kind)
}

// IsRuntimeTextStyleParam reports flat renderer keys for text styling.
func IsRuntimeTextStyleParam(key string) bool {
	switch key {
	case "font_family", "font_size_px", "fill", "glow_size", "glow_intensity", "letter_spacing_percent", "glow_color", "stroke_size", "stroke_color", "shadow_blur_px", "shadow_opacity", "shadow_offset_x_px", "shadow_offset_y_px",
		"cursor_color", "cursor_width_px", "cursor_height_px", "cursor_blink":
		return true
	default:
		return false
	}
}

// IsTextOverlayKind reports whether an item is a renderer text primitive.
func IsTextOverlayKind(kind string) bool {
	kind = strings.ToLower(strings.TrimSpace(kind))
	return strings.HasPrefix(kind, "text_") || kind == "phrase" || kind == "important_phrase" ||
		kind == "short_phrase" || kind == "keyword" || kind == "important_word" ||
		kind == "number" || kind == "date_number" || kind == "quote" || kind == "brand_text" || kind == "brand-text"
}

// MergeStyleParam merges keys into an existing style map without aliasing it.
func MergeStyleParam(existing any, add map[string]any) map[string]any {
	return mergeStyleParam(existing, add)
}

func mergeStyleParam(existing any, add map[string]any) map[string]any {
	out := map[string]any{}
	if current, ok := existing.(map[string]any); ok {
		for key, value := range current {
			out[key] = value
		}
	}
	for key, value := range add {
		out[key] = value
	}
	return out
}

func rgbaHex(color []float64) string {
	if len(color) < 3 {
		return ""
	}
	clamp := func(value float64) int {
		if value < 0 {
			value = 0
		}
		if value > 1 {
			value = 1
		}
		return int(value*255 + 0.5)
	}
	return fmt.Sprintf("#%02X%02X%02X", clamp(color[0]), clamp(color[1]), clamp(color[2]))
}
