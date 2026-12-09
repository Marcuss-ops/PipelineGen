package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestPromoteUnmeasuredExtradataOnlyForFinalJob(t *testing.T) {
	unmeasured := "stock A: extradata_sha256 assente in catalogo — la compatibilità packet-copy non è misurata"

	finalChecks := []stockPreflightCheck{{Warnings: []string{unmeasured}, Resolved: true}}
	promoteUnmeasuredExtradataForFinalJob(&scriptpkg.GenerationEnvelopeV2{FinalJob: true}, finalChecks)
	if len(finalChecks[0].Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", finalChecks[0].Warnings)
	}
	joined := strings.Join(finalChecks[0].Problems, "\n")
	if !strings.Contains(joined, "SOURCE_CERTIFICATION_UNMEASURED") {
		t.Fatalf("problems = %v, want SOURCE_CERTIFICATION_UNMEASURED", finalChecks[0].Problems)
	}

	plainChecks := []stockPreflightCheck{{Warnings: []string{unmeasured}, Resolved: true}}
	promoteUnmeasuredExtradataForFinalJob(&scriptpkg.GenerationEnvelopeV2{FinalJob: false}, plainChecks)
	if len(plainChecks[0].Problems) != 0 || len(plainChecks[0].Warnings) != 1 {
		t.Fatalf("non-final check mutated: %+v", plainChecks[0])
	}
}
