package boundaries

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

func writePlatformCapabilitiesFixture(t *testing.T, root, rel, source, allowlist string) {
	t.Helper()
	dir := filepath.Join(root, "internal", "platform", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if source != "" {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archDir := filepath.Join(root, "architecture")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(archDir, "platform-capabilities-allowlist.txt"), []byte(allowlist), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanPlatformCapabilitiesBoundaryRejectsNewImport(t *testing.T) {
	root := t.TempDir()
	writePlatformCapabilitiesFixture(t, root, "bad.go", `package demo
import "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
`, "")

	var r report.Report
	ScanPlatformCapabilitiesBoundary(root, nil, &r)
	if len(r.Violations) != 1 {
		t.Fatalf("expected exactly one violation, got %#v", r.Violations)
	}
	if r.Violations[0].Rule != platformCapabilitiesBoundaryRule || r.Violations[0].MatchedRule != "platform_imports_capability" {
		t.Fatalf("unexpected violation %#v", r.Violations[0])
	}
}

func TestScanPlatformCapabilitiesBoundaryAcceptsAllowlistAndKernel(t *testing.T) {
	root := t.TempDir()
	writePlatformCapabilitiesFixture(t, root, "debt.go", `package demo
import "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
`, "internal/platform/demo/debt.go -> internal/capabilities/delivery\n")
	clean := filepath.Join(root, "internal", "platform", "demo", "clean.go")
	if err := os.WriteFile(clean, []byte(`package demo
import "github.com/Marcuss-ops/PipelineGen/internal/kernel/delivery"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	// The test-only file must be ignored.
	if err := os.WriteFile(filepath.Join(root, "internal", "platform", "demo", "x_test.go"), []byte(`package demo
import "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
`), 0o600); err != nil {
		t.Fatal(err)
	}

	var r report.Report
	ScanPlatformCapabilitiesBoundary(root, nil, &r)
	if len(r.Violations) != 0 {
		t.Fatalf("expected no violations, got %#v", r.Violations)
	}
}

func TestScanPlatformCapabilitiesBoundaryFlagsStaleEntry(t *testing.T) {
	root := t.TempDir()
	writePlatformCapabilitiesFixture(t, root, "clean.go", `package demo
`, "internal/platform/demo/gone.go -> internal/capabilities/remote\n")

	var r report.Report
	ScanPlatformCapabilitiesBoundary(root, nil, &r)
	if len(r.Violations) != 1 {
		t.Fatalf("expected one stale violation, got %#v", r.Violations)
	}
	if r.Violations[0].Rule != platformCapabilitiesInventoryStaleRule {
		t.Fatalf("unexpected rule %q", r.Violations[0].Rule)
	}
}
