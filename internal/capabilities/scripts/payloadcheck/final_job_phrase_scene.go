package payloadcheck

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// finalJobPhraseOnlyAmbiguityErrors refuses a final job whose phrase-only
// scene may render more than one full-frame phrase. A phrase-only scene has no
// base video, so the certified phrase animation IS the visual: with several
// rendered phrases the final-job compiler cannot choose one and fails after the
// whole voiceover (final_job_phrase_clip.go:40-45, 2026-12-09).
//
// The payload cannot know how many phrases the planner will render, but
// max_overlays_per_scene is its declared ceiling. Above one, the ambiguity is
// possible by construction; the remedy is a stock folder (a real base visual)
// or an explicit ceiling of one.
func finalJobPhraseOnlyAmbiguityErrors(env *scriptpkg.GenerationEnvelopeV2) []string {
	if env == nil || !env.FinalJob {
		return nil
	}
	var out []string
	for index := range env.Items {
		item := &env.Items[index]
		if len(item.Output.StockBindings) > 0 {
			continue // a base visual exists; the phrase becomes an overlay
		}
		if item.MaxOverlaysPerScene <= 1 {
			continue
		}
		ref := strings.TrimSpace(item.ID)
		if ref == "" {
			ref = fmt.Sprintf("items[%d]", index)
		}
		out = append(out, fmt.Sprintf(
			"%s: PHRASE_VISUAL_AMBIGUOUS: a phrase-only scene (no stock_bindings) declares max_overlays_per_scene=%d; the final job cannot choose among multiple rendered phrases. Set it to 1 or bind a stock folder_id as the base visual",
			ref, item.MaxOverlaysPerScene))
	}
	return out
}
