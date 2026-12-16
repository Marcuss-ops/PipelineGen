package cliprender

// style_resolver.go expands a catalog style and the named subtitle preset into
// the typed request blocks, with an explicit precedence:
//  1. contract defaults (applied later by Normalize)
//  2. versioned catalog preset
//  3. caller's EXPLICIT fields (presence-aware: false/0/[]/null are values)
//  4. normalization + validation
//
// Presence matters: `"grid": null`, `"enabled": false` and
// `"foreground_scale_percent": 0` must override the preset, while an absent key
// must inherit it. Each spec records its decoded keys for exactly that reason.
// Arrays are REPLACED wholesale, never appended.

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ResolveRequestStyle expands req's style_id/style_version (if any) and its
// subtitle style_id into the typed blocks of a resolved clone, leaving the
// caller's request untouched. It never validates: callers run Validate after it
// so the expanded document passes the same gate as a hand-written one.
//
// A request that already carries Style came from a previous resolution (a job
// payload); re-applying it would let a catalog edit change an in-flight job.
// The HTTP boundary rejects a caller-supplied style block before calling this;
// worker replays simply never call it.
func ResolveRequestStyle(req *RenderRequest, catalog *StyleCatalog) (*RenderRequest, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request is nil", ErrInvalidRequest)
	}
	resolved := cloneRenderRequest(req)
	styleID := strings.ToLower(strings.TrimSpace(resolved.StyleID))
	var style ClipStyle
	if styleID == "" {
		if resolved.StyleVersion != 0 {
			return nil, fmt.Errorf("%w: style_version requires style_id", ErrInvalidRequest)
		}
		if resolved.Style != nil {
			return nil, fmt.Errorf("%w: style is server-populated; use style_id/style_version", ErrInvalidRequest)
		}
	} else {
		resolvedStyle, err := catalog.Resolve(styleID, resolved.StyleVersion)
		if err != nil {
			return nil, err
		}
		style = resolvedStyle
		applyClipStyle(resolved, style)
		resolved.Style = &StyleRef{ID: style.ID, Version: style.Version, Digest: style.Digest}
	}

	resolveSubtitleTypography(resolved, style)
	return resolved, nil
}

func cloneRenderRequest(req *RenderRequest) *RenderRequest {
	out := *req
	out.Background, out.Output, out.Subtitles = cloneRequestBlock(req.Background), cloneRequestBlock(req.Output), cloneRequestBlock(req.Subtitles)
	return &out
}

func cloneRequestBlock[T any](in *T) *T {
	if in == nil {
		return nil
	}
	value := *in
	return &value
}

// applyClipStyle overlays one catalog preset UNDER the caller's explicit keys.
func applyClipStyle(draft *RenderRequest, style ClipStyle) {
	if style.Background != nil {
		if draft.Background == nil {
			draft.Background = &BackgroundSpec{}
		}
		background := draft.Background
		if !blockKeyPresent(background.present, "mode", background.Mode != "") {
			background.Mode = style.Background.Mode
		}
		// Blur/zoom describe a derived plate. If the effective mode is not
		// blur_source (preset says so, or the caller explicitly chose another
		// mode), the preset treatment must not leak into an asset/none plate.
		if background.Mode == BackgroundModeBlurSource {
			if !blockKeyPresent(background.present, "blur_px", background.BlurPX != 0) {
				background.BlurPX = style.Background.BlurPX
			}
			if !blockKeyPresent(background.present, "zoom", background.Zoom != 0) {
				background.Zoom = style.Background.Zoom
			}
		} else {
			if !blockKeyPresent(background.present, "blur_px", background.BlurPX != 0) {
				background.BlurPX = 0
			}
			if !blockKeyPresent(background.present, "zoom", background.Zoom != 0) {
				background.Zoom = 0
			}
		}
	}

	if style.Output != nil {
		if draft.Output == nil {
			draft.Output = &OutputSpec{}
		}
		output := draft.Output
		if !blockKeyPresent(output.present, "foreground_scale_percent", output.ForegroundScalePercent != 0) && style.Output.ForegroundScalePercent != nil {
			output.ForegroundScalePercent = *style.Output.ForegroundScalePercent
		}
		// Whole blocks: an explicit null removes the preset block, an explicit
		// object replaces it (no deep merging of half-declared cards).
		if !blockKeyPresent(output.present, "source_frame", output.SourceFrame != nil) {
			output.SourceFrame = clonePlanSourceFrame(style.Output.SourceFrame)
		}
		if !blockKeyPresent(output.present, "effects", output.Effects != nil) {
			output.Effects = cloneClipEffects(style.Output.Effects)
		}
		if !blockKeyPresent(output.present, "grid", output.Grid != nil) {
			output.Grid = cloneClipGrid(style.Output.Grid)
		}
		// The request-level light_leak has no presence map, so nil means
		// "the caller did not select one" and the preset fills it. A caller
		// that declared a motion always wins over the catalog.
		if draft.LightLeak == nil && style.Output.LightLeak != nil {
			leak := *style.Output.LightLeak
			draft.LightLeak = &leak
		}
	}

	if style.Subtitles != nil {
		if draft.Subtitles == nil {
			draft.Subtitles = &SubtitlesSpec{}
		}
		subtitles := draft.Subtitles
		if !blockKeyPresent(subtitles.present, "enabled", subtitles.Enabled) {
			// A declared subtitle block means "subtitles are part of this
			// style"; the caller can still say false explicitly.
			subtitles.Enabled = style.Subtitles.Enabled == nil || *style.Subtitles.Enabled
		}
		if !blockKeyPresent(subtitles.present, "mode", subtitles.Mode != "") && style.Subtitles.Mode != "" {
			subtitles.Mode = style.Subtitles.Mode
		}
		if !blockKeyPresent(subtitles.present, "style_id", subtitles.StyleID != "") && style.Subtitles.StyleID != "" {
			subtitles.StyleID = style.Subtitles.StyleID
		}
		// The style block is merged AFTER typography resolution below so the
		// catalog can layer color/plate on top of a named preset.
	}
}

// resolveSubtitleTypography makes the burned ASS and the plan's text layer use
// the same font/size/weight/color. Before this step, style_id only influenced
// the sidecar while the burn used hard-coded defaults.
func resolveSubtitleTypography(draft *RenderRequest, style ClipStyle) {
	subtitles := draft.Subtitles
	if subtitles == nil || !subtitles.Enabled {
		return
	}
	base := scriptpkg.VideoVisualStyleSpec{}
	if presetStyle, ok := scriptpkg.SubtitlePresetStyle(subtitles.StyleID); ok {
		base = presetStyle
	}
	// Catalog-level subtitle style (if the request named a catalog style).
	if style.Subtitles != nil && style.Subtitles.Style != nil {
		base = scriptpkg.MergeSubtitleStyle(base, style.Subtitles.Style)
	}
	if subtitles.Style != nil {
		base = scriptpkg.MergeSubtitleStyle(base, subtitles.Style)
	}
	// Only materialize a style when one of the inputs actually described one.
	if base.Font == "" && base.FontSizePX == 0 && base.Color == "" && base.Stroke == nil && base.Shadow == nil && base.Background == nil {
		return
	}
	subtitles.Style = &base
}

// blockKeyPresent answers "did the caller set this field?". A decoded block
// carries an explicit key map (false/0/[]/null included). A Go literal has no
// map, so a non-zero value is treated as explicit: internal callers that build
// a request in code must not have a preset overwrite what they set.
func blockKeyPresent(present map[string]bool, key string, literalNonZero bool) bool {
	if present != nil {
		return present[key]
	}
	return literalNonZero
}

func clonePlanSourceFrame(in *PlanSourceFrame) *PlanSourceFrame {
	if in == nil {
		return nil
	}
	out := *in
	if in.Border != nil {
		border := *in.Border
		out.Border = &border
	}
	if in.Shadow != nil {
		shadow := *in.Shadow
		out.Shadow = &shadow
	}
	if in.Stroke != nil {
		stroke := *in.Stroke
		out.Stroke = &stroke
	}
	return &out
}

func cloneClipGrid(in *ClipGridSpec) *ClipGridSpec {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

func cloneClipEffects(in []ClipEffectSpec) []ClipEffectSpec {
	if in == nil {
		return nil
	}
	return append([]ClipEffectSpec(nil), in...)
}
