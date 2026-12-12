package scriptpreflight

// Semantic engine probe (ticket 11, 2026-12-12).
//
// The engine is allowed to reject an individual scene: a transcript fragment
// can be unanalyzable. It is not allowed to reject its own fixture. That
// verdict is the difference between "this text produced few facts" and "the
// model is missing", and a job cannot tell them apart after the fact: both
// arrive as a script with no entities. The probe answers it in one bounded
// call, before TTS.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
)

// Probe result codes. They are stable: an operator reads them in the report.
const (
	ProbeCodeNotConfigured = "SEMANTIC_ENGINE_NOT_CONFIGURED"
	ProbeCodeUnavailable   = "SEMANTIC_ENGINE_UNAVAILABLE"
	ProbeCodeRejectsSample = "SEMANTIC_ENGINE_REJECTS_FIXTURE"
)

// ProbeError carries both the code and the underlying cause.
type ProbeError struct {
	Code string
	Err  error
}

func (e *ProbeError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return e.Code
	}
	return fmt.Sprintf("%s: %v", e.Code, e.Err)
}

func (e *ProbeError) Unwrap() error { return e.Err }

// PreflightCode makes ProbeError satisfy the script handler's coder interface.
func (e *ProbeError) PreflightCode() string {
	if e == nil {
		return ""
	}
	return e.Code
}

// SemanticProbe runs one minimal analyze_script call against the configured
// engine. It spawns nothing else and writes nothing.
type SemanticProbe struct {
	enginePath string
	ffmpegPath string
	timeout    time.Duration
	log        *zap.Logger
}

// NewSemanticProbe builds the probe from the same configuration the runner
// uses. A missing engine path is not a construction error: it becomes a
// preflight error for every payload, which is the visible outcome the operator
// needs.
func NewSemanticProbe(enginePath, ffmpegPath string, log *zap.Logger) *SemanticProbe {
	if log == nil {
		log = zap.NewNop()
	}
	return &SemanticProbe{
		enginePath: strings.TrimSpace(enginePath),
		ffmpegPath: strings.TrimSpace(ffmpegPath),
		timeout:    20 * time.Second,
		log:        log,
	}
}

// WithTimeout overrides the probe timeout. Tests use a short value.
func (p *SemanticProbe) WithTimeout(d time.Duration) *SemanticProbe {
	if p != nil && d > 0 {
		p.timeout = d
	}
	return p
}

// Probe analyzes one synthetic scene. The fixture is short, neutral and has a
// person and a place, so a working engine returns at least one identity; a
// broken one returns a rejected scene or an execution error.
func (p *SemanticProbe) Probe(ctx context.Context, language string) error {
	if p == nil {
		return nil
	}
	if p.enginePath == "" {
		return &ProbeError{Code: ProbeCodeNotConfigured, Err: fmt.Errorf("external.rust_semantic_engine_path is empty")}
	}
	language = strings.TrimSpace(language)
	if language == "" {
		language = "en"
	}
	probeCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	executor := rustexec.NewSemanticEngineExecutor(p.enginePath, p.ffmpegPath, p.log)
	defer executor.Close()
	adapter, err := rustexec.NewSemanticEngineAdapter(executor)
	if err != nil {
		return &ProbeError{Code: ProbeCodeNotConfigured, Err: err}
	}
	result, err := adapter.SemanticScript(probeCtx, language, []semantic.SemanticSceneInput{{
		SceneID: "preflight-probe",
		Text:    probeText(language),
	}})
	if err != nil {
		if probeCtx.Err() == context.DeadlineExceeded {
			return &ProbeError{Code: ProbeCodeUnavailable, Err: fmt.Errorf("engine did not answer within %s", p.timeout)}
		}
		return &ProbeError{Code: ProbeCodeUnavailable, Err: err}
	}
	if result == nil || len(result.Scenes) == 0 {
		return &ProbeError{Code: ProbeCodeRejectsSample, Err: fmt.Errorf("engine returned no scene for the probe fixture")}
	}
	if result.RejectedSceneCount() > 0 {
		return &ProbeError{Code: ProbeCodeRejectsSample, Err: fmt.Errorf("engine rejected the probe fixture")}
	}
	return nil
}

// probeText is a neutral sentence per language. It is a fixture, not a
// template: it must be analyzable by every supported language pack.
func probeText(language string) string {
	base := strings.ToLower(strings.SplitN(strings.TrimSpace(language), "-", 2)[0])
	switch base {
	case "it":
		return "Maria Rossi visita Roma in primavera."
	case "de":
		return "Anna Schmidt besucht Berlin im Frühling."
	case "fr":
		return "Marie Dupont visite Paris au printemps."
	case "es":
		return "María López visita Madrid en primavera."
	case "pt":
		return "Maria Silva visita Lisboa na primavera."
	default:
		return "Maria Rossi visits Rome in the spring."
	}
}
