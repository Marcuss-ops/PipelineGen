package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

func completeConfig(t *testing.T) *config.Config {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	tempDir := filepath.Join(root, "tmp")
	mediaDir := filepath.Join(root, "media")
	for _, dir := range []string{dataDir, tempDir, mediaDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	cfg := &config.Config{}
	cfg.Storage.DataDir = dataDir
	cfg.Storage.TempDir = tempDir
	cfg.Storage.MediaDir = mediaDir
	cfg.Security.AdminToken = "admin-token-value"
	cfg.Security.WorkerToken = "worker-token-value"
	if err := os.MkdirAll(filepath.Dir(cfg.Storage.PrimaryDBFullPath()), 0o755); err != nil {
		t.Fatalf("create db dir: %v", err)
	}
	if err := os.WriteFile(cfg.Storage.PrimaryDBFullPath(), []byte("db"), 0o644); err != nil {
		t.Fatalf("write db: %v", err)
	}
	return cfg
}

func noEnv(string) string { return "" }

func findingFor(report Report, field string) (Finding, bool) {
	for _, finding := range report.Findings {
		if finding.Field == field {
			return finding, true
		}
	}
	return Finding{}, false
}

func TestBuildReportAcceptsCompleteEnvironment(t *testing.T) {
	report := BuildReport(completeConfig(t), "config.yaml", nil, noEnv)
	if !report.OK || report.HasFailures() {
		t.Fatalf("complete environment reported failures: %+v", report)
	}
	for _, field := range []string{
		"storage.data_dir",
		"storage.temp_dir",
		"storage.media_dir",
		"storage.primary_db (derived from storage.data_dir)",
		"security.admin_token (VELOX_ADMIN_TOKEN)",
		"security.worker_token",
	} {
		if finding, ok := findingFor(report, field); !ok || finding.Status != StatusOK {
			t.Fatalf("field %s status = %+v, want ok", field, finding)
		}
	}
}

func TestBuildReportListsEveryMissingField(t *testing.T) {
	cfg := completeConfig(t)
	cfg.Storage.TempDir = filepath.Join(t.TempDir(), "absent")
	cfg.Security.AdminToken = ""
	cfg.Security.WorkerToken = "CHANGE_ME_WORKER"

	report := BuildReport(cfg, "config.yaml", nil, noEnv)
	if report.OK {
		t.Fatal("incomplete environment reported OK")
	}
	missing := strings.Join(report.Missing, ",")
	for _, want := range []string{"storage.temp_dir", "security.admin_token", "security.worker_token"} {
		if !strings.Contains(missing, want) {
			t.Fatalf("missing list %q does not name %s", missing, want)
		}
	}
	temp, _ := findingFor(report, "storage.temp_dir")
	if temp.Status != StatusMissing {
		t.Fatalf("temp_dir status = %q, want missing", temp.Status)
	}
	worker, _ := findingFor(report, "security.worker_token")
	if worker.Status != StatusInvalid {
		t.Fatalf("placeholder worker_token status = %q, want invalid", worker.Status)
	}
}

func TestBuildReportNeverEchoesSecrets(t *testing.T) {
	report := BuildReport(completeConfig(t), "config.yaml", nil, noEnv)
	for _, finding := range report.Findings {
		if strings.Contains(finding.Detail, "admin-token-value") || strings.Contains(finding.Detail, "worker-token-value") {
			t.Fatalf("report leaked a secret: %+v", finding)
		}
	}
}

func TestBuildReportSurfacesConfigLoadError(t *testing.T) {
	report := BuildReport(nil, "config.yaml", os.ErrPermission, noEnv)
	if report.OK {
		t.Fatal("config load error reported OK")
	}
	cfg, ok := findingFor(report, "config")
	if !ok || cfg.Status != StatusInvalid {
		t.Fatalf("config finding = %+v, want invalid", cfg)
	}
}
