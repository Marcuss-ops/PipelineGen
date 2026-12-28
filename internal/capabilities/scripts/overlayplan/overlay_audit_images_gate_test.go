package overlayplan

import (
	"strings"
	"testing"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestBuildOverlayAuditIncludesNestedChainMotions(t *testing.T) {
	chain := capmodel.OverlayItem{ID: "chain-1", Kind: "mixed_chain", StartMs: 1000, EndMs: 5000, MotionID: "chain_motion"}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "date", Text: "December 16, 2026", MotionID: "typewriter_date", StartUS: 1_000_000, DurationUS: 1_500_000},
		{Kind: "money", Text: "$2 million", MotionID: "typewriter_metric", StartUS: 2_500_000, DurationUS: 2_000_000},
	})
	audit := BuildOverlayAuditWithLineage(nil, &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{chain}}, nil)
	if len(audit.PlannedOverlays) != 1 {
		t.Fatalf("planned overlay count = %d, want 1", len(audit.PlannedOverlays))
	}
	item := audit.PlannedOverlays[0]
	if item.MotionID != "chain_motion" || len(item.ChainSegments) != 2 {
		t.Fatalf("chain audit = %+v", item)
	}
	if item.ChainSegments[0].Text != "December 16, 2026" || item.ChainSegments[0].MotionID != "typewriter_date" || item.ChainSegments[1].MotionID != "typewriter_metric" {
		t.Fatalf("nested semantic motions = %+v", item.ChainSegments)
	}
}

func TestBuildOverlayAuditIncludesRenderedMapPinScope(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "map-nevada", Kind: "map", Map: &capmodel.MapOverlay{Pins: []capmodel.MapOverlayPin{{
			ID: "nevada", Label: "Nevada", Scope: "region", Latitude: 39.0, Longitude: -116.5,
		}}},
	}}}
	audit := BuildOverlayAuditWithLineage(nil, plan, nil)
	if len(audit.PlannedOverlays) != 1 || len(audit.PlannedOverlays[0].MapPins) != 1 {
		t.Fatalf("map audit = %+v", audit.PlannedOverlays)
	}
	pin := audit.PlannedOverlays[0].MapPins[0]
	if pin.Label != "Nevada" || pin.Scope != "region" || pin.Latitude != 39.0 || pin.Longitude != -116.5 {
		t.Fatalf("map pin audit = %+v", pin)
	}
}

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

func TestEntityImageOutcomeDoesNotInventSearchAttempt(t *testing.T) {
	entity := contract.OverlayAuditEntity{ID: "date-1", Type: "DATE", ImageStatus: "missing"}
	if got := EntityImageOutcome(entity, map[string]bool{}); got != EntityImageReasonSearchNotExecuted {
		t.Fatalf("untraced missing image reason = %q, want %q", got, EntityImageReasonSearchNotExecuted)
	}
	entity.ImageFailureReason = EntityImageReasonSearchEmpty
	if got := EntityImageOutcome(entity, map[string]bool{}); got != EntityImageReasonSearchEmpty {
		t.Fatalf("explicit empty-search reason = %q, want %q", got, EntityImageReasonSearchEmpty)
	}
}

func TestBuildOverlayAuditSceneImageTracesSeparateNotApplicableEntities(t *testing.T) {
	audit := &contract.OverlayAudit{DetectedEntities: []contract.OverlayAuditEntity{
		{ID: "maria", Type: "PERSON", SceneID: "scene-1", ImageRequired: true, SelectedForVideo: true, ImageStatus: "planned", HasVerifiedImage: true},
		{ID: "date", Type: "DATE", SceneID: "scene-1", ImageStatus: "missing"},
		{ID: "number", Type: "NUMBER", SceneID: "scene-1", ImageStatus: "missing"},
	}}
	traces := buildOverlayAuditSceneImageTraces(audit)
	if len(traces) != 1 {
		t.Fatalf("trace count = %d, want 1", len(traces))
	}
	trace := traces[0]
	if trace.Detected != 3 || trace.NotApplicable != 2 || trace.Reasons[EntityImageReasonBound] != 1 || len(trace.Reasons) != 1 {
		t.Fatalf("trace misclassified non-image entities: %+v", trace)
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
