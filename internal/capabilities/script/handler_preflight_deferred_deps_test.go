package script

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestFinalJobPlanDryRunNamesTheDependencyOfEveryDeferredCheck pins ticket 12:
// a deferred plan check must say which input unblocks it, otherwise a green
// preflight hides an unresolvable verdict. The two lists stay aligned so a new
// deferred check cannot ship without its dependency.
func TestFinalJobPlanDryRunNamesTheDependencyOfEveryDeferredCheck(t *testing.T) {
	report := preflightReport{}
	collectFinalJobPlanDryRun(&scriptpkg.GenerationEnvelopeV2{FinalJob: true}, &report)
	if report.FinalJob == nil {
		t.Fatal("FinalJob section missing for a final_job payload")
	}
	if report.FinalJob.PlanDryRun != "deferred" {
		t.Fatalf("plan_dry_run = %q, want deferred", report.FinalJob.PlanDryRun)
	}
	if len(report.FinalJob.DeferredChecks) != len(report.FinalJob.Deferred) {
		t.Fatalf("deferred_checks = %d, deferred = %d; every deferred check needs its dependency",
			len(report.FinalJob.DeferredChecks), len(report.FinalJob.Deferred))
	}
	seen := make(map[string]struct{}, len(report.FinalJob.DeferredChecks))
	for i, check := range report.FinalJob.DeferredChecks {
		if check.Check == "" || check.Requires == "" {
			t.Fatalf("deferred_checks[%d] = %+v; both check and requires must be set", i, check)
		}
		if _, duplicate := seen[check.Check]; duplicate {
			t.Fatalf("deferred_checks[%d] repeats %q", i, check.Check)
		}
		seen[check.Check] = struct{}{}
	}
}

// TestFinalJobPlanDryRunIsAbsentForNonFinalJob keeps the section scoped: a
// scene-assets payload has no compiled plan to defer.
func TestFinalJobPlanDryRunIsAbsentForNonFinalJob(t *testing.T) {
	report := preflightReport{}
	collectFinalJobPlanDryRun(&scriptpkg.GenerationEnvelopeV2{}, &report)
	if report.FinalJob != nil {
		t.Fatalf("FinalJob = %+v, want nil for a non-final_job payload", report.FinalJob)
	}
}
