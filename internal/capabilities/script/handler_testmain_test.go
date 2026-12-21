package script

import (
	"os"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
)

// TestMain installs the process-local wiring fact a job-running deployment has.
// Most preflight fixtures are final_job payloads and would otherwise be refused
// by FINAL_JOB_HANDOFF_NOT_WIRED for a reason unrelated to what they test; the
// unwired verdict has its own test that flips the flag explicitly.
//
// Same for the Object Store: a job-running Producer has
// OBJECTSTORE_PUBLIC_URL configured, and the SG-31 final_video gate would
// otherwise refuse every final_job fixture for an unrelated reason. The
// gate's own test overrides the variable per-case with t.Setenv.
func TestMain(m *testing.M) {
	runtimefacts.SetFinalJobHandoffWired(true)
	if _, ok := os.LookupEnv("OBJECTSTORE_PUBLIC_URL"); !ok {
		os.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example.test")
	}
	os.Exit(m.Run())
}
