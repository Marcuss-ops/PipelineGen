package scriptgeneration

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const longformEditorialThresholdMS = scriptpkg.EditorialMinDurationMS

// validateGeneratedEpilogueWordBudget applies the payload's longform policy
// to the final source-language text. Preflight can only inspect declared
// words; this gate sees the generated and injected text before TTS or render.
func validateGeneratedEpilogueWordBudget(req contract.GenerateRequest, scenes []contract.Scene) error {
	if req.ScriptParams.MinDurationMS < longformEditorialThresholdMS && req.ScriptParams.MaxDurationMS < longformEditorialThresholdMS {
		return nil
	}
	bounds := scriptpkg.EditorialBudgetForRange(req.ScriptParams.MinDurationMS, req.ScriptParams.MaxDurationMS)
	var words int
	var closingScenes []string
	for _, scene := range scenes {
		if scene.Role != scriptpkg.SceneRoleClosing {
			continue
		}
		text := strings.TrimSpace(scene.Text[req.SourceLanguage])
		if text == "" {
			continue
		}
		words += scriptpkg.WordCount(text)
		closingScenes = append(closingScenes, scene.ID)
	}
	if words < bounds.MinEpilogueWords {
		return fmt.Errorf("EPILOGUE_WORD_BUDGET_MISSING scenes=%s generated %d source-language words, want %d-%d",
			strings.Join(closingScenes, ","), words, bounds.MinEpilogueWords, bounds.MaxEpilogueWords)
	}
	if words > bounds.MaxEpilogueWords {
		return fmt.Errorf("EPILOGUE_WORD_BUDGET_EXCEEDED scenes=%s generated %d source-language words, max %d",
			strings.Join(closingScenes, ","), words, bounds.MaxEpilogueWords)
	}
	return nil
}
