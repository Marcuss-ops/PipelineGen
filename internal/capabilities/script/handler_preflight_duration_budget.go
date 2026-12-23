package script

import (
	"fmt"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// collectDurationBudget rejects a payload whose own text cannot fill the
// declared runtime. The 2026-12-09 incident delivered 5:30 videos against a
// ~30 minute request: /api/script/preflight returned ok, the LLM budget gate
// refused the long scenes, and the duration contract was never compared with
// the words the voice would actually speak. The estimate is text/rate based
// (EstimateRequestDuration), so it cannot be satisfied by inflating planned
// duration_ms windows that no audio fills.
func collectDurationBudget(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index := range env.Items {
		item := &env.Items[index]
		spec := item.ScriptParams
		if spec.MinDurationMS <= 0 && spec.MaxDurationMS <= 0 {
			continue
		}
		// The estimate is per narrated segment. A payload that declares no
		// segment budgets has nothing to add up here; durationContractErrors
		// already owns the half-declared contract.
		if len(spec.Segments) == 0 {
			continue
		}
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		estimate := scriptgen.EstimateRequestDurationForLanguage(spec, item.Intro, item.Outro, item.Output.TTSRate, item.Language)
		// In a final job the post-segment codas ARE materialized as fixed-media
		// audio scenes (finalJobAudioInput): their original clip audio extends the
		// certified master (v21: 2.571 s). They must therefore count in the
		// estimate exactly when they will exist (env.FinalJob), or the preflight
		// refuses a valid 30–45 min master (ST-03).
		if env.FinalJob {
			for _, post := range item.MediaPlan.PostSegments {
				estimate.EstimatedMS += post.TargetDurationMs
			}
		}
		if estimate.UnknownSegments > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: DURATION_BUDGET_UNPROVEN: %d verbatim segment(s) declare no text or word budget; the runtime estimate cannot be compared with min_duration_ms=%d",
				label, estimate.UnknownSegments, spec.MinDurationMS))
			continue
		}
		if spec.MaxDurationMS > 0 && estimate.EstimatedMS > spec.MaxDurationMS {
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: DURATION_BUDGET_OVERFLOW: estimated %ds exceeds max_duration_ms=%ds; shorten the text or keep the declared maximum honest",
				label, estimate.EstimatedMS/1000, spec.MaxDurationMS/1000))
		}
		if spec.MinDurationMS > 0 && estimate.EstimatedMS < spec.MinDurationMS {
			deficitMS := spec.MinDurationMS - estimate.EstimatedMS
			// 150 wpm is the canonical rate; naming the shortfall in words makes
			// the remedy concrete without pretending to know the voice's exact
			// pacing.
			missingWords := deficitMS * scriptpkg.DefaultSpeechWordsPerMinute / 60_000
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: DURATION_BUDGET_SHORTFALL: text/rate estimate is %ds but min_duration_ms=%d (%ds short, about %d words at %d wpm). Add text or raise target_words; do NOT reduce the requested runtime",
				label, estimate.EstimatedMS/1000, spec.MinDurationMS/1000, deficitMS/1000, missingWords, scriptpkg.DefaultSpeechWordsPerMinute))
		}
	}
}
