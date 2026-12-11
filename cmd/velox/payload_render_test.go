package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// templatePath points at the real checked-in template. Tests run from the
// package directory, so the repo-root-relative default is prefixed with ../..
// instead of copying the template into the test: the point of the test is that
// the file ops/jobs actually uses renders and validates.
func templatePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join("..", "..", defaultPayloadTemplate)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("template %s: %v", path, err)
	}
	return path
}

func TestPayloadRenderWritesContentAddressedValidatedFile(t *testing.T) {
	outDir := t.TempDir()
	code, out, errOut := capture(t, func() int {
		return run([]string{
			"payload", "render",
			"--template", templatePath(t),
			"--id", "Milton Leite / r7",
			"--title", `Un titolo con "virgolette"`,
			"--source-text", "testo di prova",
			"--folder", "Milton Leite r7",
			"--target-words", "180",
			"--out", outDir,
		})
	})
	if code != exitOK {
		t.Fatalf("exit=%d out=%q err=%q", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "sha256=") {
		t.Fatalf("output = %q", out)
	}
	path := lines[0]
	if filepath.Dir(path) != outDir {
		t.Fatalf("path %q is not inside %q", path, outDir)
	}
	// Content-addressed, filename-safe, and the id is not the raw text.
	base := filepath.Base(path)
	if !strings.HasPrefix(base, "milton-leite-r7.") || !strings.HasSuffix(base, ".json") {
		t.Fatalf("base = %q", base)
	}
	if !strings.Contains(base, lines[1][len("sha256="):len("sha256=")+12]) {
		t.Fatalf("base %q does not carry the sha prefix from %q", base, lines[1])
	}
	rendered, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rendered payload: %v", err)
	}
	if err := validateRenderedPayload(rendered); err != nil {
		t.Fatalf("rendered payload does not validate: %v", err)
	}
	body := string(rendered)
	for _, want := range []string{`\"virgolette\"`, `"target_words": 180`, `"drive_subfolder_name": "Milton Leite r7"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("rendered body missing %s:\n%s", want, body)
		}
	}
}

// TestCanonicalLongformTemplate is the ticket-12 acceptance check for the
// canonical 27-33 minute stock-pool payload: it must render, pass the same
// ingress validation/lint the submit path uses, and estimate inside its own
// declared duration band without overrides.
func TestCanonicalLongformTemplate(t *testing.T) {
	templateFile := filepath.Join("..", "..", "ops", "jobs", "canonical", "longform-30m-drive-stock-v3.json")
	outPath := filepath.Join(t.TempDir(), "canonical-30m.json")
	code, _, errOut := capture(t, func() int {
		return run([]string{
			"payload", "render", "--template", templateFile,
			"--id", "canonical-30m", "--title", "Canonico trenta minuti",
			"--project", "canonical", "--topic", "tema canonico", "--source-text", "testo canonico",
			"--folder", "canonical-folder", "--stock-folder", "stock-folder-1",
			"--drive-folder-id", "drive-folder-1",
			"--intro-clip-1", "intro-1", "--intro-clip-2", "intro-2", "--intro-clip-3", "intro-3",
			"--outro-clip-1", "outro-1", "--out", outPath,
		})
	})
	if code != exitOK {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRenderedPayload(raw); err != nil {
		t.Fatalf("canonical payload does not validate: %v", err)
	}
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if findings := payloadcheck.SubmissionErrors(&env); len(findings) > 0 {
		t.Fatalf("canonical payload does not lint: %v", findings)
	}
	item := env.Items[0]
	estimate := scriptgen.EstimateRequestDurationForLanguage(item.ScriptParams, item.Intro, item.Outro, item.Output.TTSRate, "")
	if estimate.EstimatedMS < item.ScriptParams.MinDurationMS || estimate.EstimatedMS > item.ScriptParams.MaxDurationMS {
		t.Fatalf("estimate %dms is outside %d..%dms", estimate.EstimatedMS, item.ScriptParams.MinDurationMS, item.ScriptParams.MaxDurationMS)
	}
}

func TestPayloadRenderOverridesReplaceTopLevelKeys(t *testing.T) {
	dir := t.TempDir()
	overrides := filepath.Join(dir, "overrides.json")
	if err := os.WriteFile(overrides, []byte(`{"language":"en","target_words":95}`), 0o644); err != nil {
		t.Fatalf("write overrides: %v", err)
	}
	outPath := filepath.Join(dir, "payload.json")
	code, _, errOut := capture(t, func() int {
		return run([]string{
			"payload", "render",
			"--template", templatePath(t),
			"--id", "override-1",
			"--title", "Override",
			"--folder", "Override Folder",
			"--overrides", overrides,
			"--out", outPath,
		})
	})
	if code != exitOK {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	rendered, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read rendered payload: %v", err)
	}
	body := string(rendered)
	if !strings.Contains(body, `"language": "en"`) || !strings.Contains(body, `"target_words": 95`) {
		t.Fatalf("overrides not applied:\n%s", body)
	}
}

func TestPayloadRenderRejectsMissingRequiredValues(t *testing.T) {
	raw, err := os.ReadFile(templatePath(t))
	if err != nil {
		t.Fatalf("read template: %v", err)
	}
	_, err = renderPayloadTemplate(templatePath(t), raw, map[string]any{
		"id": "x", "title": "t", "drive_folder": "  ",
	})
	if err == nil || !strings.Contains(err.Error(), "--drive-folder is required") {
		t.Fatalf("error = %v", err)
	}
}

func TestPayloadRenderRejectsInvalidTemplateResult(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version":3,"items":[{"id":{{json .id}},"unknown_field":1}]}`), 0o644); err != nil {
		t.Fatalf("write bad template: %v", err)
	}
	code, _, errOut := capture(t, func() int {
		return run([]string{
			"payload", "render",
			"--template", bad,
			"--id", "bad-1",
			"--title", "Bad",
			"--folder", "Bad Folder",
			"--out", dir,
		})
	})
	if code != exitFailure {
		t.Fatalf("exit=%d err=%q", code, errOut)
	}
	if !strings.Contains(errOut, "rendered payload is not a valid envelope") {
		t.Fatalf("err = %q", errOut)
	}
}

func TestPayloadOutputPathIsContentAddressed(t *testing.T) {
	sha := "0123456789abcdef0123"
	got, err := payloadOutputPath("", "Milton Leite r7", sha)
	if err != nil {
		t.Fatalf("payloadOutputPath: %v", err)
	}
	want := filepath.Join("ops", "jobs", "generated", "milton-leite-r7.0123456789ab.json")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// A distinct payload must not overwrite the previous render.
	other, _ := payloadOutputPath("", "Milton Leite r7", "ffffffffffffffff")
	if other == got {
		t.Fatal("different digests must produce different filenames")
	}
	// An explicit .json path is honored verbatim.
	explicit := filepath.Join(t.TempDir(), "one.json")
	if got, err := payloadOutputPath(explicit, "x", sha); err != nil || got != explicit {
		t.Fatalf("explicit out: got %q err %v", got, err)
	}
	if _, err := payloadOutputPath(filepath.Join(t.TempDir(), "one.yaml"), "x", sha); err == nil {
		t.Fatal("a non-JSON --out path must be rejected")
	}
	if _, err := payloadOutputPath("", "", sha); err == nil {
		t.Fatal("an empty --id must be rejected for a generated name")
	}
}
