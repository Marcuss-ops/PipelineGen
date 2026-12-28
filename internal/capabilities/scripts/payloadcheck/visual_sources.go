package payloadcheck

// visual_sources.go — the submit-time answer to "does every scene have a
// visual?". The final-job builder routes a scene with no clip_ids, no stock
// binding and no enabled image/phrase lane to appendClipScene, which requires a
// certified localized render the payload never asked anyone to produce. On
// 2026-12-09 payload v3 passed preflight and died after 25m51s in
// PUBLISHING_DOCUMENTS with:
//
//	final_job clip-only scene "epilogo-01" has no certified rendered clip for language "it"
//
// The check belongs here, next to the stock-binding validator, because it is
// the same question asked one step earlier: WHICH scenes does the payload give
// a visual source?

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// sceneVisualSourceErrors rejects a final_job in which a scene has NO visual
// source the builder can materialize. Only final_job is gated: a script_only
// payload legitimately produces text and audio without a video.
func sceneVisualSourceErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil || !env.FinalJob {
		return nil
	}
	var out []string
	for i := range env.Items {
		item := &env.Items[i]
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		bound := make(map[int]bool, len(item.Output.StockBindings))
		unresolvedSceneID := false
		for _, binding := range item.Output.StockBindings {
			if strings.TrimSpace(binding.SceneID) != "" && strings.TrimSpace(binding.SegmentID) == "" && !binding.IndexSet {
				// scene_id is created by the generator at runtime: the payload
				// cannot prove it covers a script segment here.
				unresolvedSceneID = true
				continue
			}
			if pos, ok := stockBindingPosition(item, binding); ok {
				bound[pos] = true
			}
		}
		for pos := range item.ScriptParams.Segments {
			segment := item.ScriptParams.Segments[pos]
			if bound[pos] {
				continue
			}
			if len(segment.ClipIDs) > 0 {
				continue
			}
			if strings.TrimSpace(segment.StockFolderID) != "" || strings.TrimSpace(segment.StockFolderLink) != "" {
				continue
			}
			// stock_only chooses its assets during the run: the choice is not
			// statically provable here, and the stock gate owns the missing
			// pool/folder finding.
			if item.MediaMode == scriptpkg.MediaModeStockOnly {
				continue
			}
			// Scene images are a visual only when the postprocessor is on AND
			// the budget asks for at least one image.
			if item.Output.GenerateSceneImages == scriptpkg.ToggleEnabled && item.ScriptParams.ImagesPerScene > 0 {
				continue
			}
			// The phrase-only fallback produces a certified full-frame render,
			// but only when the text_phrase lane is enabled for this scene.
			if segmentAllowsPhraseOverlay(item, segment) {
				continue
			}
			out = append(out, fmt.Sprintf(
				"%s: SCENE_WITHOUT_VISUAL_SOURCE: segment %q (kind=%s) has no clip_ids, no stock_binding/pool and no enabled image or phrase lane; a final_job would route it to the clip-only path and fail after TTS/render. Bind a clip, a stock folder/pool, or enable a visual lane",
				ref, segmentLabel(segment, pos), segment.Kind))
		}
		if unresolvedSceneID && len(out) > 0 {
			out = append(out, ref+": SCENE_VISUAL_SOURCE_UNPROVEN: a scene_id-only stock binding cannot be resolved at submit time; use segment_id or index")
		}
	}
	return out
}

// sceneVisualSourceWarnings reports a stock_only item that names no concrete
// asset and no pool/folder. Direct asset and Drive-file bindings are complete
// caller-selected sources too; warning on them would contradict the media-mode
// validator, which explicitly accepts those bindings without a folder lookup.
func sceneVisualSourceWarnings(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil || !env.FinalJob {
		return nil
	}
	var out []string
	for i := range env.Items {
		item := &env.Items[i]
		if item.MediaMode != scriptpkg.MediaModeStockOnly {
			continue
		}
		if itemHasStockSource(item) {
			continue
		}
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", i)
		}
		out = append(out, ref+": STOCK_SOURCE_MISSING: media_mode=stock_only but no stock pool or folder is declared; the run must choose assets it was never told about")
	}
	return out
}

func itemHasStockSource(item *scriptpkg.GenerationItemV2) bool {
	if item == nil {
		return false
	}
	for _, binding := range item.Output.StockBindings {
		if binding.IsPool() || strings.TrimSpace(binding.AssetID) != "" || strings.TrimSpace(binding.DriveLink) != "" {
			return true
		}
	}
	for _, segment := range item.ScriptParams.Segments {
		if strings.TrimSpace(segment.StockFolderID) != "" || strings.TrimSpace(segment.StockFolderLink) != "" {
			return true
		}
	}
	return false
}

// segmentAllowsPhraseOverlay mirrors the overlay lane resolution: an explicit
// segment toggle wins, and an omitted one inherits the item-level default.
func segmentAllowsPhraseOverlay(item *scriptpkg.GenerationItemV2, segment scriptpkg.ScriptSegment) bool {
	if segment.ShortPhraseOverlay {
		return true
	}
	if toggle, ok := segment.OverlayCategories[scriptpkg.OverlayCategoryPhrases]; ok {
		return toggle == scriptpkg.ToggleEnabled
	}
	if item == nil {
		return false
	}
	return item.OverlayCategories[scriptpkg.OverlayCategoryPhrases] == scriptpkg.ToggleEnabled
}

func segmentLabel(segment scriptpkg.ScriptSegment, pos int) string {
	if id := strings.TrimSpace(segment.ID); id != "" {
		return id
	}
	return fmt.Sprintf("segments[%d]", pos)
}
