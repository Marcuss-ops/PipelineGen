package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func voiceLanguagePreflightReport(language, voice string) preflightReport {
	h := &HandlerGenerate{voiceForLanguage: func(string) string { return voice }}
	report := preflightReport{}
	h.collectPreflightVoiceLanguages(&scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{ID: "item-1", Language: language}},
	}, &report)
	return report
}

func TestPreflightRejectsEdgeRemyForItalian(t *testing.T) {
	report := voiceLanguagePreflightReport("it-IT", "fr-FR-RemyMultilingualNeural")
	if len(report.Errors) != 1 {
		t.Fatalf("errors = %v, want exactly one voice/language refusal", report.Errors)
	}
	message := report.Errors[0]
	if !strings.Contains(message, "TTS_VOICE_LANGUAGE_UNSUPPORTED") {
		t.Fatalf("error does not expose the stable code: %s", message)
	}
	if !strings.Contains(message, "it-IT-GiuseppeNeural") {
		t.Fatalf("error does not suggest a certified Italian voice: %s", message)
	}
}

func TestPreflightAllowsRemyForFrench(t *testing.T) {
	report := voiceLanguagePreflightReport("fr-FR", "fr-FR-RemyMultilingualNeural")
	if len(report.Errors) != 0 {
		t.Fatalf("French Remy rejected: %v", report.Errors)
	}
}

func TestPreflightVoiceCheckIsOptInWithoutAResolver(t *testing.T) {
	h := &HandlerGenerate{}
	report := preflightReport{}
	h.collectPreflightVoiceLanguages(&scriptpkg.GenerationEnvelopeV2{
		Items: []scriptpkg.GenerationItemV2{{ID: "item-1", Language: "it-IT"}},
	}, &report)
	if len(report.Errors) != 0 {
		t.Fatalf("nil resolver produced errors: %v", report.Errors)
	}
}
