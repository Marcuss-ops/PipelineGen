package scriptgeneration

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const longformEditorialThresholdMS = int64(35 * 60_000)

// validateGeneratedEpilogueWordBudget applies the payload's longform policy
// to the final source-language text. Preflight can only inspect declared
// words; this gate sees the generated and injected text before TTS or render.
func validateGeneratedEpilogueWordBudget(req contract.GenerateRequest, scenes []contract.Scene) error {
	if req.ScriptParams.MinDurationMS < longformEditorialThresholdMS && req.ScriptParams.MaxDurationMS < longformEditorialThresholdMS {
		return nil
	}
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
	if words > scriptpkg.LongformEpilogueMaxWords {
		return fmt.Errorf("EPILOGUE_WORD_BUDGET_EXCEEDED scenes=%s generated %d source-language words, max %d",
			strings.Join(closingScenes, ","), words, scriptpkg.LongformEpilogueMaxWords)
	}
	return nil
}
