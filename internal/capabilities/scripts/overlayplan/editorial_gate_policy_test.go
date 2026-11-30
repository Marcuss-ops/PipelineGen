package overlayplan

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialgate"
)

func TestEditorialGatePolicyJobOverrideAndServerFallback(t *testing.T) {
	t.Setenv("PIPELINEGEN_EDITORIAL_GATE_POLICY", editorialgate.PolicyWarn)
	t.Setenv("VELOX_EDITORIAL_GATE_POLICY", "")

	if got := editorialGatePolicy(" STRICT "); got != editorialgate.PolicyStrict {
		t.Fatalf("strict job override = %q, want strict", got)
	}
	if got := editorialGatePolicy("warn"); got != editorialgate.PolicyWarn {
		t.Fatalf("warn job override = %q, want warn", got)
	}
	if got := editorialGatePolicy(""); got != editorialgate.PolicyWarn {
		t.Fatalf("empty job override = %q, want server warn fallback", got)
	}
	if got := editorialGatePolicy("unknown"); got != editorialgate.PolicyStrict {
		t.Fatalf("invalid job override = %q, want fail-closed strict", got)
	}
	t.Setenv("PIPELINEGEN_EDITORIAL_GATE_POLICY", editorialgate.PolicyStrict)
	if got := editorialGatePolicy("warn"); got != editorialgate.PolicyStrict {
		t.Fatalf("warn job override weakened server strict policy to %q", got)
	}
}
