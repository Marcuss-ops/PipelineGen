package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtractionPayloadWithEffectsFails pins the guardrail of ticket 03: an
// effects key on a POST /api/clips/process payload is refused by the endpoint's
// strict decoder, and the linter must name the reason instead of letting the
// operator read a bare `unknown field`.
func TestExtractionPayloadWithEffectsFails(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("process.json", `{"url":"https://www.youtube.com/watch?v=abc","segments":[{"start":"00:10","end":"00:20"}]}`)
	write("process-with-effects.json", `{"url":"https://www.youtube.com/watch?v=abc","segments":[{"start":"00:10","end":"00:20"}],"effects":[{"type":"glitch","amount":0.6}]}`)
	// A job dump quoting a request must stay skipped: it has no top-level url.
	write("dump.json", `{"request":{"url":"https://x","segments":[]},"status":"SUCCEEDED"}`)

	report, err := lintDirWithOptions(dir, false, lintModeDefault)
	if err != nil {
		t.Fatalf("lintDirWithOptions: %v", err)
	}
	if report.Failed != 1 {
		t.Fatalf("failed = %d, want 1 (only the payload carrying effects)", report.Failed)
	}
	if report.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 (the job dump)", report.Skipped)
	}
	var joined strings.Builder
	for _, payload := range report.Payloads {
		for _, problem := range payload.Errors {
			joined.WriteString(problem + "\n")
		}
	}
	if !strings.Contains(joined.String(), "EXTRACTION_HAS_NO_EFFECTS") {
		t.Fatalf("errors = %q, want EXTRACTION_HAS_NO_EFFECTS", joined.String())
	}
	if !strings.Contains(joined.String(), "/api/clips/render") {
		t.Fatalf("errors = %q, want the remediation path", joined.String())
	}
}
