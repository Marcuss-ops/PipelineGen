package governance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

func writeContextBackgroundFixture(t *testing.T, root, rel, source, allowlist string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = allowlist
}

func writeContextBackgroundAllowlist(t *testing.T, root, allowlist string) {
	t.Helper()
	archDir := filepath.Join(root, "architecture")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archDir, "context-background-allowlist.txt"), []byte(allowlist), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanContextBackgroundFlagsRequestPath(t *testing.T) {
	root := t.TempDir()
	writeContextBackgroundFixture(t, root, "internal/capabilities/demo/handler.go", `package demo
import "context"
func Handle() { _ = context.Background() }
`, "")

	var r report.Report
	ScanContextBackgroundInRequestPaths(root, nil, &r)
	if len(r.Violations) != 1 {
		t.Fatalf("expected one violation, got %#v", r.Violations)
	}
	if r.Violations[0].Rule != contextBackgroundRule {
		t.Fatalf("unexpected rule %q", r.Violations[0].Rule)
	}
}

func TestScanContextBackgroundAcceptsAllowlistCommentsAndTests(t *testing.T) {
	root := t.TempDir()
	writeContextBackgroundFixture(t, root, "internal/capabilities/demo/worker.go", `package demo
import "context"
// context.Background() in a comment is not a call.
func Run() { _ = context.Background() }
`, "")
	writeContextBackgroundAllowlist(t, root, "internal/capabilities/demo/worker.go  # background worker\n")
	writeContextBackgroundFixture(t, root, "internal/capabilities/demo/clean.go", `package demo
import "context"
func Run(ctx context.Context) { _ = ctx }
`, "")
	writeContextBackgroundFixture(t, root, "internal/capabilities/demo/x_test.go", `package demo
import "context"
func helper() { _ = context.Background() }
`, "")

	var r report.Report
	ScanContextBackgroundInRequestPaths(root, nil, &r)
	if len(r.Violations) != 0 {
		t.Fatalf("expected no violations, got %#v", r.Violations)
	}
}

func TestScanContextBackgroundFlagsStaleAllowlist(t *testing.T) {
	root := t.TempDir()
	writeContextBackgroundFixture(t, root, "internal/capabilities/demo/clean.go", `package demo
`, "")
	writeContextBackgroundAllowlist(t, root, "internal/capabilities/demo/gone.go  # removed\n")

	var r report.Report
	ScanContextBackgroundInRequestPaths(root, nil, &r)
	if len(r.Violations) != 1 || r.Violations[0].Rule != contextBackgroundStaleRule {
		t.Fatalf("expected one stale violation, got %#v", r.Violations)
	}
}
