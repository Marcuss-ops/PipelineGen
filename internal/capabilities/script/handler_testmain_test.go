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
func TestMain(m *testing.M) {
	runtimefacts.SetFinalJobHandoffWired(true)
	os.Exit(m.Run())
}
