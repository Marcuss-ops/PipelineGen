package main

// canonical_test.go keeps the reference payload honest.
//
// ops/jobs/canonical/script-generate-reference-20261126.json is the drift-free
// example the schema page points operators at. It must decode through the same
// strict gate as the endpoint, pass gencore's validator and produce no semantic
// findings — otherwise the documentation recommends a payload the API rejects.
//
// The fixture lives in the OUTER project (refactored is published on its own),
// so the test skips when the checkout has no ops/ directory.

import (
	"os"
	"path/filepath"
	"testing"
)

// canonicalDirs returns every canonical corpus location this checkout may
// carry: refactored publishes its own ops/ tree, while the outer workspace
// keeps a copy beside it.
func canonicalDirs() []string {
	return []string{
		filepath.Join("..", "..", "ops", "jobs", "canonical"),       // refactored/ops/jobs/canonical
		filepath.Join("..", "..", "..", "ops", "jobs", "canonical"), // outer workspace
	}
}

func lintCanonical(t *testing.T, mode string) {
	t.Helper()
	var present []string
	for _, dir := range canonicalDirs() {
		if _, err := os.Stat(dir); err == nil {
			present = append(present, dir)
		}
	}
	if len(present) == 0 {
		t.Skip("canonical reference not present in this checkout")
	}
	checked := 0
	for _, dir := range present {
		report, err := lintDirWithOptions(dir, true, mode)
		if err != nil {
			t.Fatalf("lintDir(%s): %v", dir, err)
		}
		checked += report.Checked
		for _, payload := range report.Payloads {
			for _, problem := range payload.Errors {
				t.Errorf("%s: %s", payload.File, problem)
			}
			for _, warning := range payload.Warnings {
				t.Errorf("%s: warning: %s", payload.File, warning)
			}
		}
		if !report.OK {
			t.Fatalf("the canonical %s payloads under %s must lint clean, warnings included", mode, dir)
		}
	}
	if checked == 0 {
		t.Fatal("no envelope found under the canonical corpus")
	}
}

func TestCanonicalReferencePayloadLintsClean(t *testing.T) {
	lintCanonical(t, lintModeDefault)
}

// TestCanonicalCompilationPayloadPassesCompilationMode keeps the compilation
// template honest: the reference shape ticket 22 requires must satisfy the
// compilation gate itself, not only the default contract. Only the compilation
// reference is checked in this mode: a future non-compilation reference in the
// same corpus must not be forced through the compilation contract.
func TestCanonicalCompilationPayloadPassesCompilationMode(t *testing.T) {
	const reference = "compilation-reference-20261204.json"
	found := false
	for _, dir := range canonicalDirs() {
		path := filepath.Join(dir, reference)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		found = true
		problems, warnings := checkEnvelope(raw, lintModeCompilation)
		for _, problem := range problems {
			t.Errorf("%s: %s", path, problem)
		}
		for _, warning := range warnings {
			t.Errorf("%s: warning: %s", path, warning)
		}
	}
	if !found {
		t.Skipf("canonical compilation reference %s not present in this checkout", reference)
	}
}
