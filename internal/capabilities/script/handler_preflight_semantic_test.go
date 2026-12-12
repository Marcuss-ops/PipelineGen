package script

import (
	"context"
	"errors"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type semanticProbeStub struct {
	err       error
	languages []string
}

func (s *semanticProbeStub) Probe(_ context.Context, language string) error {
	s.languages = append(s.languages, language)
	return s.err
}

type semanticProbeCodedError struct {
	code string
}

func (e semanticProbeCodedError) Error() string { return e.code + ": boom" }
func (e semanticProbeCodedError) PreflightCode() string {
	return e.code
}

func semanticProbeReport(t *testing.T, probe SemanticEngineProbe) preflightReport {
	t.Helper()
	h := &HandlerGenerate{}
	h.SetSemanticProbe(probe)
	report := preflightReport{}
	h.collectPreflightSemanticEngine(context.Background(), &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{ID: "item-1", Language: "de"}},
	}, &report)
	return report
}

func TestPreflightSemanticProbeMarksOk(t *testing.T) {
	probe := &semanticProbeStub{}
	report := semanticProbeReport(t, probe)
	if len(report.Errors) != 0 {
		t.Fatalf("errors = %v", report.Errors)
	}
	if report.SemanticEngine != "ok" {
		t.Fatalf("semantic_engine = %q, want ok", report.SemanticEngine)
	}
	if len(probe.languages) != 1 || probe.languages[0] != "de" {
		t.Fatalf("probed languages = %v, want the payload language", probe.languages)
	}
}

func TestPreflightSemanticProbeFailsClosedWithItsCode(t *testing.T) {
	report := semanticProbeReport(t, &semanticProbeStub{err: semanticProbeCodedError{code: "SEMANTIC_ENGINE_REJECTS_FIXTURE"}})
	if report.SemanticEngine != "SEMANTIC_ENGINE_REJECTS_FIXTURE" {
		t.Fatalf("semantic_engine = %q", report.SemanticEngine)
	}
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "SEMANTIC_ENGINE_REJECTS_FIXTURE") {
		t.Fatalf("errors = %v, want the probe code", report.Errors)
	}
}

func TestPreflightSemanticProbeUsesGenericCodeWithoutCoder(t *testing.T) {
	report := semanticProbeReport(t, &semanticProbeStub{err: errors.New("exec: no such file")})
	if report.SemanticEngine != "SEMANTIC_ENGINE_UNAVAILABLE" {
		t.Fatalf("semantic_engine = %q", report.SemanticEngine)
	}
}

func TestPreflightSemanticProbeIsSilentWhenUnwired(t *testing.T) {
	h := &HandlerGenerate{}
	report := preflightReport{}
	h.collectPreflightSemanticEngine(context.Background(), &scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{ID: "item-1", Language: "it"}},
	}, &report)
	if report.SemanticEngine != "" || len(report.Errors) != 0 {
		t.Fatalf("unwired probe changed the report: engine=%q errors=%v", report.SemanticEngine, report.Errors)
	}
}
