// payload_render.go — generate a script.generate payload from a template.
//
// Why it exists (ticket 12): ops/jobs held 2.642 JSON files and 31 hand-made
// versions of five payloads. A copy is how a field is silently forgotten, and
// the r6/r5 collision came from editing a folder name by hand. This command
// renders a parameterized template, validates the result with the SAME strict
// decoder and semantic gate as POST /api/script/generate, and names the output
// by its SHA-256 prefix instead of a hand-written version.
//
// The template is text/template over a flat map. Use {{json .name}} for JSON
// values (it quotes and escapes), {{.target_words}} for numbers. A JSON file
// passed to --overrides replaces top-level keys, so arrays of clips/texts do
// not need a template change.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

const defaultPayloadTemplate = "ops/jobs/_templates/payload.template.json"

func cmdPayload(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "velox payload: expected a subcommand (render, upgrade-v3)")
		return exitUsage
	}
	switch args[0] {
	case "render":
		return cmdPayloadRender(args[1:])
	case "upgrade-v3":
		return cmdPayloadUpgradeV3(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "velox payload: unknown subcommand %q\n", args[0])
		return exitUsage
	}
}

func cmdPayloadRender(args []string) int {
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: %v\n", err)
		return exitUsage
	}
	templatePath := fs.get("template", defaultPayloadTemplate)
	raw, err := os.ReadFile(templatePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: read template: %v\n", err)
		return exitUsage
	}
	values := map[string]any{
		"id":           fs.get("id", ""),
		"language":     fs.get("language", "it"),
		"title":        fs.get("title", ""),
		"topic":        fs.get("topic", fs.get("title", "")),
		"source_text":  fs.get("source-text", fs.get("title", "")),
		"drive_folder": fs.get("folder", ""),
		"target_words": fs.get("target-words", "150"),
		// Canonical long-form template keys (longform-30m-drive-stock-v3):
		// the stock pool, the Drive destination id and the archival intro/outro.
		"project":         fs.get("project", ""),
		"stock_folder_id": fs.get("stock-folder", ""),
		"drive_folder_id": fs.get("drive-folder-id", ""),
		"intro_clip_1":    fs.get("intro-clip-1", ""),
		"intro_clip_2":    fs.get("intro-clip-2", ""),
		"intro_clip_3":    fs.get("intro-clip-3", ""),
		"outro_clip_1":    fs.get("outro-clip-1", ""),
	}
	if overridesPath := fs.get("overrides", ""); overridesPath != "" {
		overrides, err := readPayloadOverrides(overridesPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "velox payload render: %v\n", err)
			return exitUsage
		}
		for key, value := range overrides {
			values[key] = value
		}
	}
	rendered, err := renderPayloadTemplate(templatePath, raw, values)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: %v\n", err)
		return exitFailure
	}
	if err := validateRenderedPayload(rendered); err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: %v\n", err)
		return exitFailure
	}
	sha := digest.SHA256Bytes(rendered)
	outputPath, err := payloadOutputPath(fs.get("out", ""), fs.get("id", ""), sha)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: %v\n", err)
		return exitUsage
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: create output directory: %v\n", err)
		return exitFailure
	}
	if err := atomicwrite.WriteFile(outputPath, rendered, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "velox payload render: write %s: %v\n", outputPath, err)
		return exitFailure
	}
	if fs.has("json") {
		return emitJSON(map[string]any{
			"ok":     true,
			"path":   outputPath,
			"sha256": sha,
			"bytes":  len(rendered),
		})
	}
	fmt.Printf("%s\nsha256=%s\n", outputPath, sha)
	return exitOK
}

// renderPayloadTemplate executes the template with a strict map. The `json`
// func is what makes a string safe inside JSON (quotes and backslashes are
// escaped); a template that interpolates a string directly would produce
// invalid JSON for a title with a quote.
func renderPayloadTemplate(name string, raw []byte, values map[string]any) ([]byte, error) {
	tmpl, err := template.New(filepath.Base(name)).
		Option("missingkey=error").
		Funcs(template.FuncMap{
			"json": func(value any) (string, error) {
				encoded, err := json.Marshal(value)
				if err != nil {
					return "", err
				}
				return string(encoded), nil
			},
		}).
		Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template: %w", err)
	}
	for _, required := range []string{"id", "title", "drive_folder"} {
		if strings.TrimSpace(fmt.Sprint(values[required])) == "" {
			return nil, fmt.Errorf("--%s is required (or provide it in --overrides)", strings.ReplaceAll(required, "_", "-"))
		}
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, values); err != nil {
		return nil, fmt.Errorf("render template: %w", err)
	}
	return out.Bytes(), nil
}

// validateRenderedPayload applies the ingress decoder, the envelope validator
// and the same submission semantic gate as preflight. A generated payload that
// would be a 400 or a late failure never reaches ops/jobs.
func validateRenderedPayload(rendered []byte) error {
	env, err := scriptpkg.DecodeGenerationEnvelopeStrict(rendered)
	if err != nil {
		return fmt.Errorf("rendered payload is not a valid envelope: %w", err)
	}
	if errs := envelopeErrors(env); len(errs) > 0 {
		return fmt.Errorf("rendered payload is invalid: %s", strings.Join(errs, "; "))
	}
	if errs := payloadcheck.SubmissionErrors(env); len(errs) > 0 {
		return fmt.Errorf("rendered payload violates the submission contract: %s", strings.Join(errs, "; "))
	}
	return nil
}

// readPayloadOverrides reads a JSON object of template values. Only top-level
// keys are replaced; that is enough for clips/texts arrays and keeps the
// template the single place where the document shape lives.
func readPayloadOverrides(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read overrides: %w", err)
	}
	var overrides map[string]any
	if err := json.Unmarshal(raw, &overrides); err != nil {
		return nil, fmt.Errorf("overrides must be a JSON object: %w", err)
	}
	return overrides, nil
}

// payloadOutputPath keeps the name content-addressed. An explicit FILE is
// honored; a directory (or no --out) gets <id>.<sha12>.json, so a re-render of
// a changed payload cannot overwrite the previous one — the r6/r5 hazard.
func payloadOutputPath(out, id, sha string) (string, error) {
	out = strings.TrimSpace(out)
	if out != "" && !strings.HasSuffix(out, string(os.PathSeparator)) && !isDirectory(out) {
		if !strings.HasSuffix(strings.ToLower(out), ".json") {
			return "", fmt.Errorf("--out %q must be a .json file or a directory", out)
		}
		return out, nil
	}
	dir := out
	if dir == "" {
		dir = filepath.Join("ops", "jobs", "generated")
	}
	slug := payloadSlug(id)
	if slug == "" {
		return "", fmt.Errorf("a content-addressed name needs --id")
	}
	short := strings.TrimPrefix(sha, "sha256:")
	if len(short) > 12 {
		short = short[:12]
	}
	return filepath.Join(dir, slug+"."+short+".json"), nil
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// payloadSlug is the same filename-safe projection the CLI uses for
// idempotency keys: lowercase alphanumerics and single dashes.
func payloadSlug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
