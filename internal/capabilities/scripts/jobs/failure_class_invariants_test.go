package jobs

import (
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runstate"
)

// LEAN-03: every terminal failure surfaced by the durable run must carry a
// stable code and a human-readable terminal message. An empty code or a
// message that only says "no error" makes /full unusable for triage.
func TestEveryFailureClassHasCodeAndTerminalEvent(t *testing.T) {
	cases := []struct{ stage, code, message string }{
		{"COMPILING_AUDIO", "ASSET_NOT_REGISTERED", "asset absent from catalog"},
		{"PUBLISHING_DOCUMENTS", "REMOTE_CAPABILITY_MISSING", "capability is unavailable"},
		{"ENQUEUE", "ENQUEUE_FAILED", "plan compilation failed"},
		{"GENERATING_SCENE_TEXT", "TEXT_GENERATION_FAILED", "no model available"},
		{"WAITING_RENDER", "PROVIDER_TIMEOUT", "provider timed out"},
	}
	for _, c := range cases {
		run := &scriptgen.GenerationRun{
			ID:           "run-" + c.code,
			Status:       scriptgen.RunStatusFailed,
			FailedStage:  runstate.Stage(c.stage),
			ErrorCode:    c.code,
			ErrorMessage: c.message,
			AttemptCount: 1,
		}
		err := incompleteRunError(run)
		if err == nil {
			t.Fatalf("%s: a failed run must produce a terminal error", c.code)
		}
		if class := classifyRunFailure(c.stage, c.code, c.message); class == "" {
			t.Fatalf("%s: empty failure class", c.code)
		}
		text := err.Error()
		if strings.Contains(text, "code= ") || strings.Contains(text, "code=NO_ERROR_CODE") {
			t.Fatalf("%s: missing stable code in %q", c.code, text)
		}
		if strings.Contains(text, "message=no error message recorded") {
			t.Fatalf("%s: missing terminal message in %q", c.code, text)
		}
	}
}
