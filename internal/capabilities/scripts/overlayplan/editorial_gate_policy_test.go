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

	// repair_then_warn is a real policy: a request may strengthen warn to it,
	// and it may not weaken an operator-enforced strict policy.
	t.Setenv("PIPELINEGEN_EDITORIAL_GATE_POLICY", editorialgate.PolicyWarn)
	if got := editorialGatePolicy(editorialgate.PolicyRepairThenWarn); got != editorialgate.PolicyRepairThenWarn {
		t.Fatalf("repair job override = %q, want %q", got, editorialgate.PolicyRepairThenWarn)
	}
	t.Setenv("PIPELINEGEN_EDITORIAL_GATE_POLICY", editorialgate.PolicyRepairThenWarn)
	if got := editorialGatePolicy(""); got != editorialgate.PolicyRepairThenWarn {
		t.Fatalf("server repair fallback = %q, want %q", got, editorialgate.PolicyRepairThenWarn)
	}
	if got := editorialGatePolicy("warn"); got != editorialgate.PolicyRepairThenWarn {
		t.Fatalf("warn job override weakened server repair policy to %q", got)
	}
	if got := editorialGatePolicy("strict"); got != editorialgate.PolicyStrict {
		t.Fatalf("strict job override = %q, want strict", got)
	}
	t.Setenv("PIPELINEGEN_EDITORIAL_GATE_POLICY", editorialgate.PolicyStrict)
	if got := editorialGatePolicy(editorialgate.PolicyRepairThenWarn); got != editorialgate.PolicyStrict {
		t.Fatalf("repair job override weakened server strict policy to %q", got)
	}
}
