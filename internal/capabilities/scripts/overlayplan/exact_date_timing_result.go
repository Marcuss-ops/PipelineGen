package overlayplan

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// exactDateResultTimingDiagnostics describes the actual in-memory source
// scene passed through the final plan seal. This separates a missing TTS
// projection from a Rust planner drop when an exact directive has no visible
// leaf after compilation.
func exactDateResultTimingDiagnostics(result *contract.GenerateResult, language contract.Language, directives []scriptpkg.AnimationDirective) string {
	if result == nil {
		return "[result=missing]"
	}
	rows := make([]string, 0, len(directives))
	for _, directive := range directives {
		if directive.Mode != scriptpkg.AnimationDirectiveExact || directive.Target != scriptpkg.AnimationTargetDate {
			continue
		}
		content := strings.TrimSpace(directive.Content)
		found := false
		for _, scene := range result.Scenes {
			if scene.ID != directive.SceneRef {
				continue
			}
			found = true
			text := scene.Text[language]
			row := fmt.Sprintf("scene=%q content=%q text_contains=%t", scene.ID, content, strings.Contains(text, content))
			ref, ok := scene.Voiceover[language]
			if !ok || ref.Timing == nil {
				rows = append(rows, row+" timing=missing")
				continue
			}
			starts := make([]int64, 0, 3)
			for _, word := range ref.Timing.Words {
				wordYear := strings.TrimFunc(word.Text, func(ch rune) bool { return ch < '0' || ch > '9' })
				if wordYear == content {
					starts = append(starts, word.StartUS)
				}
			}
			rows = append(rows, fmt.Sprintf("%s timing_words=%d matching_words=%d starts_us=%v", row, len(ref.Timing.Words), len(starts), starts))
		}
		if !found {
			rows = append(rows, fmt.Sprintf("scene=%q content=%q scene=missing", directive.SceneRef, content))
		}
	}
	if len(rows) == 0 {
		return "[]"
	}
	return "[" + strings.Join(rows, "; ") + "]"
}
