package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type testEntityImageDrivePolicy struct{ required bool }

func (p testEntityImageDrivePolicy) RequiresDrivePublication(_ scriptpkg.SegmentAssetCandidate, _ bool) bool {
	return p.required
}

func TestEntityImageDriveRequirementUsesEffectiveFinalizerPolicy(t *testing.T) {
	plan := &scriptpkg.ResolvedGenerationPlan{}
	plan.MediaPlan.Extraction.EntityImages.UploadToDrive = true
	candidate := scriptpkg.SegmentAssetCandidate{Provider: scriptpkg.VidRushProviderInternetImages}

	if !entityImageDriveRequired(plan, candidate, nil) {
		t.Fatal("missing policy reporter must preserve the explicit Drive requirement")
	}
	if entityImageDriveRequired(plan, candidate, testEntityImageDrivePolicy{required: false}) {
		t.Fatal("deliverables-only policy must not require Drive for an intermediate entity image")
	}
	if !entityImageDriveRequired(plan, candidate, testEntityImageDrivePolicy{required: true}) {
		t.Fatal("historical all-artifacts policy must preserve the explicit Drive requirement")
	}
	if entityImageDriveSatisfied(plan, candidate, testEntityImageDrivePolicy{required: false}) != true {
		t.Fatal("CAS-backed image must be reusable without a Drive link under deliverables-only policy")
	}
}
