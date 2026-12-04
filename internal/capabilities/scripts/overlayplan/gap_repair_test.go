package overlayplan

import (
	"fmt"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialgate"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// 240 s scene, ten stills concentrated in the first 120 s: the exact shape that
// used to abort a strict run with one 135 s hole even though 8 further verified
// stills were ready and unused. The repair must offer those bytes back until
// the gate's max_gap criterion passes, without inventing media.
func TestRepairOverlayPlanGapsFillsWithVerifiedUnusedStills(t *testing.T) {
	const sceneID = "scene-01"
	const planEndMS = int64(240_000)
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan", VideoID: "video",
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationMS: planEndMS,
	}
	for i := 0; i < 5; i++ {
		start := int64(i) * 25_000
		plan.Items = append(plan.Items, capmodel.OverlayItem{
			ID: fmt.Sprintf("used-%02d", i), SceneID: sceneID, Kind: "image", TemplateID: "image_popup",
			PresetID: "image_focus_in", StartMs: start, EndMs: start + 5_000,
			AssetRefs: []capmodel.OverlayAssetRef{{
				AssetID: fmt.Sprintf("used-asset-%02d", i),
				SHA256:  strings.Repeat(fmt.Sprintf("%x", i+1), 64),
			}},
		})
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("seed plan is invalid: %v", err)
	}
	result := &contract.GenerateResult{}
	result.CanonicalTimeline = &capabilityaudio.CanonicalTimeline{
		DurationUS: planEndMS * 1000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: sceneID, TimelineStartUS: 0, DurationUS: planEndMS * 1000,
		}},
	}
	for i := 0; i < 8; i++ {
		result.Segments = append(result.Segments, scriptpkg.VidRushSegmentResult{
			SegmentID: sceneID, SceneID: sceneID,
			Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{{
				SegmentID: sceneID, AssetID: fmt.Sprintf("spare-%02d", i), Provider: "searxng",
				AcquisitionStatus:  scriptpkg.VidRushStatusAcquired,
				VerificationStatus: scriptpkg.VidRushStatusVerified,
				PersistenceStatus:  scriptpkg.VidRushStatusPersisted,
				ContentSHA256:      fmt.Sprintf("%064x", i+100),
				SourceURL:          fmt.Sprintf("https://assets.example/spare-%d.jpg", i),
				MIMEType:           "image/jpeg",
			}}},
		})
	}

	report, err := RepairOverlayPlanGaps(result, plan, contract.Language("en"), 25_000)
	if err != nil {
		t.Fatalf("repair failed: %v", err)
	}
	if report.AutoRepairedGaps == 0 || len(report.AddedItems) == 0 {
		t.Fatalf("expected the 135s gap to be repaired, got %+v", report)
	}
	if report.RemainingGaps != 0 {
		t.Fatalf("remaining gaps = %d, want 0 (report %+v)", report.RemainingGaps, report)
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("repaired plan is invalid: %v", err)
	}
	gate := editorialgate.Evaluate(editorialgate.Config{
		Policy: editorialgate.PolicyStrict, DurationMS: planEndMS, Items: plan.Items,
		MaxGapMS: 25_000, MinCoveragePercent: 1, AutoRepairedGaps: report.AutoRepairedGaps,
	})
	var maxGap *editorialgate.Criterion
	for i := range gate.Criteria {
		if gate.Criteria[i].Name == "max_gap" {
			maxGap = &gate.Criteria[i]
			break
		}
	}
	if maxGap == nil || maxGap.Status != editorialgate.StatusPass {
		t.Fatalf("max_gap did not pass after repair: %+v", maxGap)
	}
	if gate.AutoRepairedGaps != report.AutoRepairedGaps {
		t.Fatalf("gate auto_repaired_gaps = %d, want %d", gate.AutoRepairedGaps, report.AutoRepairedGaps)
	}
}

// A gap with no verified spare and no standalone image contract to clone must
// stay untouched: the gate still fails closed instead of receiving invented
// media.
func TestRepairOverlayPlanGapsFailsClosedWithoutCandidates(t *testing.T) {
	const sceneID = "scene-01"
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan", VideoID: "video",
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationMS: 60_000,
		Items: []capmodel.OverlayItem{{
			ID: "phrase", SceneID: sceneID, Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
			StartMs: 0, EndMs: 4_000, Text: "a phrase",
		}},
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("seed plan is invalid: %v", err)
	}
	before := len(plan.Items)
	report, err := RepairOverlayPlanGaps(nil, plan, contract.Language("en"), 25_000)
	if err != nil {
		t.Fatalf("repair failed: %v", err)
	}
	if len(report.AddedItems) != 0 || len(plan.Items) != before {
		t.Fatalf("repair invented items without candidates: %+v", report)
	}
	if report.RemainingGaps == 0 {
		t.Fatal("a 56s gap must remain reported when no candidate exists")
	}
}
