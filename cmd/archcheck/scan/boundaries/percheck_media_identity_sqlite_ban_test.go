package boundaries

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/cmd/archcheck/report"
)

func TestScanMediaIdentitySQLiteBan(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, mediaIdentitySQLiteScanDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	bad := "package media\n\nimport (\n\t_ \"" + mediaIdentitySQLiteImportPath + "\"\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte(bad), 0o644); err != nil {
		t.Fatalf("write bad.go: %v", err)
	}
	good := "package media\n\nimport \"database/sql\"\n\nvar _ *sql.DB\n"
	if err := os.WriteFile(filepath.Join(dir, "good.go"), []byte(good), 0o644); err != nil {
		t.Fatalf("write good.go: %v", err)
	}

	r := &report.Report{}
	ScanMediaIdentitySQLiteBan(root, nil, r)
	if len(r.Violations) != 1 {
		t.Fatalf("violations = %d, want 1: %+v", len(r.Violations), r.Violations)
	}
	v := r.Violations[0]
	if v.File != "internal/app/wiring/media/bad.go" || v.Line != 4 {
		t.Fatalf("violation = %+v, want bad.go:4", v)
	}
	if v.Rule != mediaIdentitySQLiteBanRule {
		t.Fatalf("rule = %q, want %q", v.Rule, mediaIdentitySQLiteBanRule)
	}
}
