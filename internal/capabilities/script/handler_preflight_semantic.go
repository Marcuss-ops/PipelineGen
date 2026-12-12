package script

import (
	"context"
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SemanticEngineProbe answers one question before a job starts: can the
// configured semantic engine analyze a minimal fixture in this language?
//
// The engine is allowed to reject an individual scene (a malformed transcript
// fragment). It is not allowed to reject its own fixture: that means the model,
// the binary or the version is missing, and the job would run for minutes only
// to produce an empty script. The probe turns that into a preflight error.
type SemanticEngineProbe interface {
	Probe(ctx context.Context, language string) error
}

// semanticProbeCoder lets a probe attach a stable preflight code without this
// package importing the adapter that produced it.
type semanticProbeCoder interface {
	PreflightCode() string
}

// SetSemanticProbe wires the engine probe. A nil probe keeps the route
// contract-only: it never reports the engine as verified.
func (h *HandlerGenerate) SetSemanticProbe(probe SemanticEngineProbe) {
	if h == nil {
		return
	}
	h.preflightSemantic = probe
}

// collectPreflightSemanticEngine runs the probe once per request, in the
// payload language. It is silent when no probe is wired (tests build the
// handler without an engine) and fatal when the engine refuses its own fixture.
func (h *HandlerGenerate) collectPreflightSemanticEngine(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || h.preflightSemantic == nil || env == nil || report == nil {
		return
	}
	language := preflightProbeLanguage(env)
	if language == "" {
		// A payload with no language is rejected by the envelope validator;
		// probing with an invented language would report a misleading failure.
		return
	}
	if err := h.preflightSemantic.Probe(ctx, language); err != nil {
		code := "SEMANTIC_ENGINE_UNAVAILABLE"
		if coder, ok := err.(semanticProbeCoder); ok && strings.TrimSpace(coder.PreflightCode()) != "" {
			code = strings.TrimSpace(coder.PreflightCode())
		}
		report.SemanticEngine = code
		report.Errors = append(report.Errors, fmt.Sprintf("%s: %s: %v", language, code, err))
		return
	}
	report.SemanticEngine = "ok"
}

// preflightProbeLanguage returns the first non-empty language declared by the
// payload. The engine probe is per language: a run whose source is German must
// prove the German pipeline, not the English one.
func preflightProbeLanguage(env *scriptpkg.GenerationEnvelopeV2) string {
	if env == nil {
		return ""
	}
	for _, item := range env.Items {
		if language := strings.TrimSpace(string(item.Language)); language != "" {
			return language
		}
	}
	return ""
}
