package payloadcheck

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// finalJobLongFormMS is the point above which repeated stock is a visible
// regression rather than an acceptable shortcut.
const finalJobLongFormMS int64 = 10 * 60 * 1000

// defaultNarrationWPM mirrors the preflight estimate. It is used only when the
// payload declares no duration contract; the gate must not need the estimator
// package (that would import this one).
const defaultNarrationWPM = 165.0

// finalJobStockDiversityErrors refuses a long final job whose visuals are two
// concrete clips repeated across every scene. The 2026-12-09 session replaced
// the Drive pool with two ClipRender assets to work around a stock_bindings
// problem; the result was a 30-minute video with no visual variety. A real
// pool (folder_id) is always accepted: the Master picks the files.
func finalJobStockDiversityErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil || !env.FinalJob {
		return nil
	}
	var out []string
	for index := range env.Items {
		item := &env.Items[index]
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", index)
		}
		if estimatedItemDurationMS(item) <= finalJobLongFormMS {
			continue
		}
		bindings := item.Output.StockBindings
		if len(bindings) == 0 {
			continue
		}
		distinct := make(map[string]struct{}, len(bindings))
		pool := false
		for _, binding := range bindings {
			if binding.IsPool() || strings.TrimSpace(binding.FolderID) != "" {
				pool = true
				break
			}
			id := strings.ToLower(strings.TrimSpace(binding.AssetID))
			if id == "" {
				id = strings.ToLower(strings.TrimSpace(binding.DriveLink))
			}
			if id != "" {
				distinct[id] = struct{}{}
			}
		}
		if pool || len(distinct) > 2 {
			continue
		}
		out = append(out, fmt.Sprintf(
			"%s: STOCK_DIVERSITY_TOO_LOW: a %.0f-minute final job uses only %d distinct stock asset(s) with no folder_id pool; use the Drive stock pool or at least 4 distinct assets",
			ref, float64(estimatedItemDurationMS(item))/60000, len(distinct)))
	}
	return out
}

// estimatedItemDurationMS prefers the declared contract and falls back to the
// narration words at the canonical rate. It never returns 0 for a payload with
// spoken text.
func estimatedItemDurationMS(item *scriptpkg.GenerationItemV2) int64 {
	if item == nil {
		return 0
	}
	if item.ScriptParams.MinDurationMS > 0 {
		return item.ScriptParams.MinDurationMS
	}
	if item.ScriptParams.MaxDurationMS > 0 {
		return item.ScriptParams.MaxDurationMS
	}
	words := 0
	if text := strings.TrimSpace(item.Source.SourceText); text != "" {
		words = len(strings.Fields(text))
	} else {
		for _, segment := range item.ScriptParams.Segments {
			if segment.NoVoiceover {
				continue
			}
			words += segment.TargetWords
		}
	}
	if words <= 0 {
		return 0
	}
	return int64(float64(words) / defaultNarrationWPM * 60000)
}
