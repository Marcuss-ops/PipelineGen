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
	// The closing Role is assigned only to a fixed-media outro. A generated
	// epilogue (segment kind epilogue) produces an ordinary body scene, so
	// counting Role alone reported "0 words" for every generated epilogue
	// (EPILOGUE_WORD_BUDGET_MISSING on villa-milano-01). Identify the epilogue
	// the same way preflight does: by segment identity.
	epilogueIDs := epilogueSceneIDs(req)
	var words int
	var closingScenes []string
	for _, scene := range scenes {
		if !isEpilogueScene(scene, epilogueIDs) {
			continue
		}
		text := strings.TrimSpace(scene.Text[req.SourceLanguage])
		if text == "" {
			continue
		}
		words += scriptpkg.WordCount(text)
		closingScenes = append(closingScenes, scene.ID)
	}
	if words > bounds.MaxEpilogueWords {
		return fmt.Errorf("EPILOGUE_WORD_BUDGET_EXCEEDED scenes=%s generated %d source-language words, max %d",
			strings.Join(closingScenes, ","), words, bounds.MaxEpilogueWords)
	}
	return nil
}

func isEpilogueScene(scene contract.Scene, epilogueIDs map[string]struct{}) bool {
	if scene.Role == scriptpkg.SceneRoleClosing {
		return true
	}
	if _, ok := epilogueIDs[strings.TrimSpace(scene.ID)]; ok {
		return true
	}
	identity := strings.ToLower(scene.ID + " " + string(scene.Role))
	return strings.Contains(identity, "epilog") || strings.Contains(identity, "outro")
}

// epilogueSceneIDs lists the IDs of the payload's epilogue segments.
func epilogueSceneIDs(req contract.GenerateRequest) map[string]struct{} {
	ids := make(map[string]struct{})
	for _, seg := range req.ScriptParams.Segments {
		identity := strings.ToLower(seg.ID + " " + seg.Kind)
		if strings.Contains(identity, "epilog") || strings.Contains(identity, "outro") {
			if id := strings.TrimSpace(seg.ID); id != "" {
				ids[id] = struct{}{}
			}
		}
	}
	return ids
}
