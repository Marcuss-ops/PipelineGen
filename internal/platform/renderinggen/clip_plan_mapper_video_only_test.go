package renderinggen

import (
	"encoding/json"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// A video-only plan is the final-job assembly lane: the audio is a separate
// final mix, so the plan must not declare an audio block. The operator profile
// it carries (V3) is what certifies zero audio streams, and the worker rejects
// the document otherwise.
func TestMapClipPlanToOverlayPlanVideoOnlyOmitsAudio(t *testing.T) {
	plan := mapperPlan(t, &scriptpkg.VideoVisualStyleSpec{
		Font: "inter", Color: "#FFFFFF", FontSizePX: 54, Position: "bottom_center",
	})
	plan.Output.ContractID = kernelmedia.OverlayVideoOnlyProfileID
	if err := plan.Seal(); err != nil {
		t.Fatalf("seal video-only plan: %v", err)
	}

	raw, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map video-only plan: %v", err)
	}
	var doc struct {
		OutputProfileID string          `json:"output_profile_id"`
		Audio           json.RawMessage `json:"audio"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode overlay plan: %v", err)
	}
	if doc.OutputProfileID != kernelmedia.OverlayVideoOnlyProfileID {
		t.Fatalf("output profile = %q, want %q", doc.OutputProfileID, kernelmedia.OverlayVideoOnlyProfileID)
	}
	if len(doc.Audio) != 0 {
		t.Fatalf("video-only plan declared an audio block: %s", doc.Audio)
	}
}

// The same plan under the canonical assembly profile keeps its audio block: a
// local-lane render is the deliverable and its sound must survive.
func TestMapClipPlanToOverlayPlanKeepsAudioForTheLocalLane(t *testing.T) {
	plan := mapperPlan(t, &scriptpkg.VideoVisualStyleSpec{
		Font: "inter", Color: "#FFFFFF", FontSizePX: 54, Position: "bottom_center",
	})
	raw, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map plan: %v", err)
	}
	var doc struct {
		Audio json.RawMessage `json:"audio"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode overlay plan: %v", err)
	}
	if len(doc.Audio) == 0 {
		t.Fatal("local-lane plan lost its audio block")
	}
}
