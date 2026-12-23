package scriptgeneration

import (
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/duration"
)

// wordBudgetShortfall refuses a run whose declared narration cannot reach the
// payload's min_duration_ms BEFORE the first TTS call. The runtime certification
// (durationShortfallAtRuntime) stays as the final defense, but on a long job it
// fires only after every scene has been synthesized and compiled; a payload
// whose word budget is already short is a deterministic contract failure that
// must cost seconds, not tens of minutes.
func wordBudgetShortfall(req contract.GenerateRequest) error {
	spec := req.ScriptParams
	if spec.MinDurationMS <= 0 {
		return nil
	}
	estimate := duration.EstimateRequestDurationForLanguage(
		spec, req.Intro, req.Outro, req.TTSRate, string(req.SourceLanguage))
	if estimate.UnknownSegments > 0 {
		// Not provable here: payloadcheck/preflight own the UNPROVEN verdict.
		return nil
	}
	// A verbatim request's text is the narration; a generated run's budget is
	// TargetWords. EstimateRequestDurationForLanguage already applies that
	// contract, so a short estimate is a real shortfall.
	if estimate.EstimatedMS >= spec.MinDurationMS {
		return nil
	}
	deficitMS := spec.MinDurationMS - estimate.EstimatedMS
	return fmt.Errorf(
		"%s: declared narration is about %.1fs but min_duration_ms=%.1fs (%.1fs short); "+
			"refusing to start TTS. Add narration text or raise target_words; "+
			"do NOT reduce the requested runtime",
		DurationShortfallAtRuntimeCode,
		float64(estimate.EstimatedMS)/1000, float64(spec.MinDurationMS)/1000,
		float64(deficitMS)/1000)
}
