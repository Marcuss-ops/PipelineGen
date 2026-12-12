package scriptpreflight

import (
	"context"
	"strings"
	"testing"
)

// TestSemanticProbeFailsClosedWithoutEnginePath: the probe must name the
// configuration problem, not report a healthy engine.
func TestSemanticProbeFailsClosedWithoutEnginePath(t *testing.T) {
	probe := NewSemanticProbe("", "", nil)
	err := probe.Probe(context.Background(), "it")
	if err == nil {
		t.Fatal("probe accepted an empty engine path")
	}
	coder, ok := err.(interface{ PreflightCode() string })
	if !ok || coder.PreflightCode() != ProbeCodeNotConfigured {
		t.Fatalf("code = %v, want %s", err, ProbeCodeNotConfigured)
	}
	if !strings.Contains(err.Error(), "rust_semantic_engine_path") {
		t.Fatalf("error does not name the setting: %v", err)
	}
}

func TestProbeTextIsDefinedForEveryCorpusLanguage(t *testing.T) {
	seen := make(map[string]string, 6)
	for _, language := range []string{"it", "en", "de", "fr", "es", "pt", "de-AT"} {
		text := probeText(language)
		if strings.TrimSpace(text) == "" {
			t.Fatalf("empty probe fixture for %s", language)
		}
		seen[language] = text
	}
	if probeText("it") == probeText("de") {
		t.Fatal("the fixture is not localized: a German payload would prove the Italian pipeline")
	}
}
