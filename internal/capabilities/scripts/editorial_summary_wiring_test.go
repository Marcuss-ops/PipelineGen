package scriptgeneration

import (
	"encoding/json"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func TestEnableEditorialCompositionsMaterializesTheSummaryHost(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan,
		PlanID:        "summary-wiring",
		VideoID:       "summary-wiring-video",
		Width:         1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		DurationMS: 20_000,
		Items: []capmodel.OverlayItem{{
			ID: "scene-01-phrase", SceneID: "scene-01", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", PresetID: "phrase_default",
			Text: "A grounded phrase", StartUS: 1_000_000, DurationUS: 2_000_000,
			StartMs: 1_000, EndMs: 3_000,
		}},
		EditorialCompositions: []json.RawMessage{json.RawMessage(`{
		  "schema_version": "editorial_composition.v1",
		  "composition_id": "plan:scene-01:micro-summary",
		  "scene_id": "scene-01",
		  "window": {"start_us": 1000000, "duration_us": 6000000},
		  "members": [{
		    "member_id": "scene-01-micro-summary", "kind": "summary",
		    "start_us": 2000000, "duration_us": 4000000, "reveal": "progressive",
		    "points": [
		      {"text": "first ground", "start_us": 2000000, "duration_us": 1500000},
		      {"text": "second ground", "start_us": 3500000, "duration_us": 2500000}
		    ]
		  }]
		}`)},
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("input plan: %v", err)
	}
	if err := enableEditorialCompositions(plan); err != nil {
		t.Fatalf("enable editorial compositions: %v", err)
	}
	if !plan.EditorialCompositionsEnabled {
		t.Fatal("editorial compositions were not enabled")
	}
	var host *capmodel.OverlayItem
	for index := range plan.Items {
		if plan.Items[index].ID == "scene-01-micro-summary" {
			host = &plan.Items[index]
		}
	}
	if host == nil {
		t.Fatalf("summary host missing from the sealed plan: %+v", plan.Items)
	}
	if host.Kind != capmodel.KindSummary || host.DurationUS != 4_000_000 {
		t.Fatalf("summary host = %+v", *host)
	}
	if plan.Fingerprint == "" {
		t.Fatal("materializing the host must seal a fingerprint")
	}
	// The pipeline enables the parent and then localized copies; the second
	// pass must be a no-op.
	if err := enableEditorialCompositions(plan); err != nil {
		t.Fatalf("second enable: %v", err)
	}
	count := 0
	for _, item := range plan.Items {
		if item.ID == "scene-01-micro-summary" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("summary host duplicated: %d", count)
	}
}
