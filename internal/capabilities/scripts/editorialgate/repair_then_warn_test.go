package editorialgate

import (
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// repair_then_warn gets the deterministic repair, then publishes the residual
// without refusing the render. Strict must keep failing on the same plan.
func TestRepairThenWarnPublishesResidualWithoutFailing(t *testing.T) {
	items := []capmodel.OverlayItem{
		{ID: "a", Kind: "text_phrase", StartMs: 0, EndMs: 1_000},
	}
	cfg := Config{Policy: PolicyRepairThenWarn, DurationMS: 60_000, Items: items, MinCoveragePercent: 25}
	report := Evaluate(cfg)
	if report.Status != StatusFail {
		t.Fatalf("report status = %q, want fail for the uncovered interval", report.Status)
	}
	if err := report.Enforce(); err != nil {
		t.Fatalf("repair_then_warn must not refuse the render: %v", err)
	}
	if report.Policy != PolicyRepairThenWarn {
		t.Fatalf("policy = %q, want %q", report.Policy, PolicyRepairThenWarn)
	}

	strict := Evaluate(Config{Policy: PolicyStrict, DurationMS: 60_000, Items: items, MinCoveragePercent: 25})
	if err := strict.Enforce(); err == nil {
		t.Fatal("strict must still refuse the same plan")
	}
}

func TestNormalizePolicyAcceptsRepairThenWarn(t *testing.T) {
	cases := map[string]string{
		"warn":             PolicyWarn,
		" STRICT ":         PolicyStrict,
		"repair_then_warn": PolicyRepairThenWarn,
		"repair-then-warn": "",
		"":                 "",
		"unknown":          "",
	}
	for input, want := range cases {
		if got := NormalizePolicy(input); got != want {
			t.Fatalf("NormalizePolicy(%q) = %q, want %q", input, got, want)
		}
	}
}
