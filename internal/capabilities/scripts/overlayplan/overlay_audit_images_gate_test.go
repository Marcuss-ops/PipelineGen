package overlayplan

import (
	"strings"
	"testing"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestEnforceEntityImageGateRejectsZeroSelectedWhenRequired(t *testing.T) {
	audit := &contract.OverlayAudit{EntityImages: &contract.OverlayAuditEntityImages{
		Required: true,
		Selected: 0,
	}}
	err := EnforceEntityImageGate(audit)
	if err == nil || !strings.Contains(err.Error(), "zero entity-image promises") {
		t.Fatalf("gate error = %v, want zero-selected failure", err)
	}
}

func TestEnforceEntityImageGateAllowsOptionalDegradationWithCoverage(t *testing.T) {
	audit := &contract.OverlayAudit{EntityImages: &contract.OverlayAuditEntityImages{
		Required: true,
		Selected: 2, Bound: 1, Missing: 1,
		Primary: 1, PrimaryBound: 1, Optional: 1, OptionalMissing: 1,
		Coverage: &contract.OverlayAuditImageCoverage{
			RequirePrimary: true, AllowOptionalTextOnly: true,
		},
		Reasons: map[string]int{EntityImageReasonBound: 1, EntityImageReasonSearchEmpty: 1},
	}}
	if err := EnforceEntityImageGate(audit); err != nil {
		t.Fatalf("optional degradation must not fail the gate: %v", err)
	}
}

func TestEnforceEntityImageGateFailsOnPrimaryMissing(t *testing.T) {
	audit := &contract.OverlayAudit{EntityImages: &contract.OverlayAuditEntityImages{
		Required: true,
		Selected: 2, Bound: 1, Missing: 1,
		Primary: 1, PrimaryMissing: 1, Optional: 1, OptionalMissing: 0,
		Coverage: &contract.OverlayAuditImageCoverage{
			RequirePrimary: true, AllowOptionalTextOnly: true,
		},
		Reasons: map[string]int{EntityImageReasonBound: 1, EntityImageReasonSearchEmpty: 1},
	}}
	err := EnforceEntityImageGate(audit)
	if err == nil || !strings.Contains(err.Error(), "primary") {
		t.Fatalf("gate error = %v, want primary-missing failure", err)
	}
}

func TestEnforceEntityImageGateRejectsMinBound(t *testing.T) {
	audit := &contract.OverlayAudit{EntityImages: &contract.OverlayAuditEntityImages{
		Required: true,
		Selected: 1, Bound: 1,
		Coverage: &contract.OverlayAuditImageCoverage{MinBound: 3},
	}}
	err := EnforceEntityImageGate(audit)
	if err == nil || !strings.Contains(err.Error(), "min_bound") {
		t.Fatalf("gate error = %v, want min_bound failure", err)
	}
}

func TestEnforceEntityImageGateKeepsStrictDefaultWithoutCoverage(t *testing.T) {
	audit := &contract.OverlayAudit{EntityImages: &contract.OverlayAuditEntityImages{
		Required: true,
		Selected: 2, Bound: 1, Missing: 1,
	}}
	if err := EnforceEntityImageGate(audit); err == nil {
		t.Fatal("nil coverage must preserve the historical any-missing failure")
	}
}

func TestBuildOverlayAuditClassifiesPrimaryAndOptionalAndCountsPipeline(t *testing.T) {
	audit := &contract.OverlayAudit{
		DetectedEntities: []contract.OverlayAuditEntity{
			{
				ID: "person-1", Type: "PERSON", CanonicalEntityID: "person:belen",
				SceneID: "scene-1", SelectedForVideo: true, ImageRequired: true,
				ImageStatus: "planned", HasVerifiedImage: true,
			},
			{
				ID: "work-1", Type: "WORK_OF_ART", CanonicalEntityID: "work:domenica-in",
				SceneID: "scene-1", SelectedForVideo: true, ImageRequired: true,
				ImageStatus: "missing",
			},
			{
				ID: "person-2", Type: "PERSON", SceneID: "scene-2",
				SelectedForVideo: true, ImageRequired: true, ImageStatus: "missing",
			},
		},
		PlannedOverlays: []contract.OverlayAuditItem{{ID: "image-1", SceneID: "scene-1", ImageCount: 1}},
	}
	bundle := &capabilityoverlay.SemanticRenderBundleV1{Assets: []capabilityoverlay.BoundAsset{{
		EntityID: "person-1", AssetID: "asset-person-1",
		ContentHash: strings.Repeat("a", 64), Verified: true,
	}}}
	info := buildOverlayAuditEntityImages(audit, bundle, nil)
	if info == nil {
		t.Fatal("nil entity-image audit")
	}
	if info.Selected != 3 || info.Primary != 2 || info.Optional != 1 {
		t.Fatalf("classification = selected:%d primary:%d optional:%d, want 3/2/1", info.Selected, info.Primary, info.Optional)
	}
	if info.Bound != 1 || info.PrimaryBound != 1 || info.PrimaryMissing != 1 || info.OptionalMissing != 1 {
		t.Fatalf("coverage = bound:%d primary_bound:%d primary_missing:%d optional_missing:%d", info.Bound, info.PrimaryBound, info.PrimaryMissing, info.OptionalMissing)
	}
	if info.Pipeline == nil || info.Pipeline.Detected != 3 || info.Pipeline.Linked != 2 || info.Pipeline.Rendered != 1 {
		t.Fatalf("pipeline = %+v, want detected=3 linked=2 rendered=1", info.Pipeline)
	}
	if len(info.SceneTraces) != 2 {
		t.Fatalf("scene traces = %+v, want one per scene", info.SceneTraces)
	}
	if info.SceneTraces[0].SceneID != "scene-1" || info.SceneTraces[0].Detected != 2 || info.SceneTraces[0].Linked != 2 {
		t.Fatalf("scene-1 trace = %+v", info.SceneTraces[0])
	}
}
