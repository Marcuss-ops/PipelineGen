// cmd/admin/internal/doctor/doctor.go — `admin doctor` (ticket
// belen-stefano-postmortem/10).
//
// The admin CLI used to discover a missing prerequisite only after opening the
// database or building the asset committer ("canonical AssetCommitter is
// required"). The doctor is the cheap, read-only surface that lists EVERY
// missing field at once, before anything is opened, and exits 2 so scripts can
// tell "environment incomplete" apart from a command failure (exit 1).
//
// It never opens the database and never prints a secret: tokens are reported as
// present/absent, never echoed.
package doctor

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// ErrPrerequisites is returned after the report was printed and at least one
// prerequisite is missing or invalid. main maps it to exit code 2.
var ErrPrerequisites = errors.New("admin doctor: prerequisites incomplete")

// Finding statuses.
const (
	StatusOK      = "ok"
	StatusMissing = "missing"
	StatusInvalid = "invalid"
)

// Finding is one prerequisite field and its verdict.
type Finding struct {
	Field  string `json:"field"`
	Env    string `json:"env"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Report is the complete doctor result.
type Report struct {
	OK         bool      `json:"ok"`
	ConfigFile string    `json:"config_file"`
	CheckedAt  string    `json:"checked_at"`
	Findings   []Finding `json:"findings"`
	// Missing lists the field names that are not usable, in report order.
	Missing []string `json:"missing,omitempty"`
}

// HasFailures reports whether at least one finding is not OK.
func (r Report) HasFailures() bool { return len(r.Missing) > 0 }

// RunDoctor is the command handler registered in cmd/admin/subcommands.go.
func RunDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", "config.yaml", "Config file to validate")
	jsonOut := fs.Bool("json", false, "Output the report as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, loadErr := config.GetFromPath(*configPath)
	report := BuildReport(cfg, *configPath, loadErr, os.Getenv)
	if *jsonOut {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fmt.Errorf("doctor: encode report: %w", err)
		}
		fmt.Println(string(encoded))
	} else {
		printReport(report)
	}
	if report.HasFailures() {
		return ErrPrerequisites
	}
	return nil
}

// BuildReport evaluates every prerequisite without touching the database.
// A nil cfg with a nil loadErr is treated as "config unavailable".
func BuildReport(cfg *config.Config, configPath string, loadErr error, getenv func(string) string) Report {
	report := Report{ConfigFile: configPath, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	add := func(f Finding) { report.Findings = append(report.Findings, f) }

	if loadErr != nil {
		add(Finding{
			Field:  "config",
			Env:    "PIPELINEGEN_CONFIG / config.yaml",
			Status: StatusInvalid,
			Detail: loadErr.Error(),
		})
	}
	if cfg == nil {
		if loadErr == nil {
			add(Finding{Field: "config", Env: "PIPELINEGEN_CONFIG / config.yaml", Status: StatusMissing, Detail: "configuration could not be loaded"})
		}
		report.finish()
		return report
	}

	add(checkDirectory("storage.data_dir", "VELOX_DATA_DIR", cfg.Storage.DataDir))
	add(checkDirectory("storage.temp_dir", "VELOX_TEMP_DIR", cfg.Storage.TempDir))
	add(checkDirectory("storage.media_dir", "PIPELINEGEN_MEDIA_DIR", cfg.Storage.MediaDir))

	dbPath := cfg.Storage.PrimaryDBFullPath()
	add(checkFile("storage.primary_db (derived from storage.data_dir)", "", dbPath))

	add(checkSecret("security.admin_token (VELOX_ADMIN_TOKEN)", "VELOX_ADMIN_TOKEN", cfg.Security.AdminToken, getenv))
	add(checkSecret("security.worker_token", "VELOX_WORKER_TOKEN", cfg.Security.WorkerToken, getenv))

	report.finish()
	return report
}

func (r *Report) finish() {
	r.Missing = nil
	for _, finding := range r.Findings {
		if finding.Status != StatusOK {
			r.Missing = append(r.Missing, finding.Field)
		}
	}
	sort.SliceStable(r.Findings, func(i, j int) bool { return r.Findings[i].Field < r.Findings[j].Field })
	r.OK = len(r.Missing) == 0
}

// checkDirectory requires a configured, existing directory. It does not create
// anything: the doctor is a report, not a repair.
func checkDirectory(field, env, dir string) Finding {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return Finding{Field: field, Env: env, Status: StatusMissing, Detail: "empty path"}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return Finding{Field: field, Env: env, Status: StatusMissing, Detail: fmt.Sprintf("%s does not exist (%s)", dir, err)}
	}
	if !info.IsDir() {
		return Finding{Field: field, Env: env, Status: StatusInvalid, Detail: dir + " is not a directory"}
	}
	return Finding{Field: field, Env: env, Status: StatusOK, Detail: dir}
}

// checkFile requires a non-empty path whose parent directory exists. A missing
// database file is reported as missing: an admin command that opens it would
// fail on the next step.
func checkFile(field, env, path string) Finding {
	path = strings.TrimSpace(path)
	if path == "" {
		return Finding{Field: field, Env: env, Status: StatusMissing, Detail: "empty path"}
	}
	if _, err := os.Stat(path); err != nil {
		return Finding{Field: field, Env: env, Status: StatusMissing, Detail: fmt.Sprintf("%s does not exist (%s)", path, err)}
	}
	return Finding{Field: field, Env: env, Status: StatusOK, Detail: path}
}

// checkSecret requires a non-empty, non-placeholder credential. The value is
// never copied into the finding.
func checkSecret(field, env, value string, getenv func(string) string) Finding {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" && getenv != nil {
		trimmed = strings.TrimSpace(getenv(env))
	}
	switch {
	case trimmed == "":
		return Finding{Field: field, Env: env, Status: StatusMissing, Detail: "not set"}
	case config.IsPlaceholderValue(trimmed):
		return Finding{Field: field, Env: env, Status: StatusInvalid, Detail: "placeholder value"}
	default:
		return Finding{Field: field, Env: env, Status: StatusOK}
	}
}

func printReport(report Report) {
	fmt.Printf("admin doctor — config %s\n", filepath.Clean(report.ConfigFile))
	for _, finding := range report.Findings {
		prefix := "OK     "
		switch finding.Status {
		case StatusMissing:
			prefix = "MISSING"
		case StatusInvalid:
			prefix = "INVALID"
		}
		env := ""
		if finding.Env != "" {
			env = " (" + finding.Env + ")"
		}
		fmt.Printf("%s %s%s", prefix, finding.Field, env)
		if finding.Detail != "" {
			fmt.Printf(": %s", finding.Detail)
		}
		fmt.Println()
	}
	if report.HasFailures() {
		fmt.Printf("\n%d prerequisite(s) missing or invalid: %s\n", len(report.Missing), strings.Join(report.Missing, ", "))
		return
	}
	fmt.Println("\nall prerequisites present")
}
