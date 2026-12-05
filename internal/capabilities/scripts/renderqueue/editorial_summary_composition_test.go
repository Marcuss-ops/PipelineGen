package renderqueue

import (
	"encoding/json"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func summaryHostParentPlan(t *testing.T) capmodel.OverlayPlan {
	t.Helper()
	plan := capmodel.OverlayPlan{
		SchemaVersion:                capmodel.SchemaVersionPlan,
		PlanID:                       "summary-host-parent",
		VideoID:                      "summary-host-video",
		Width:                        1920,
		Height:                       1080,
		FPSNum:                       24,
		FPSDen:                       1,
		DurationMS:                   20_000,
		EditorialCompositionsEnabled: true,
		EditorialCompositions: []json.RawMessage{json.RawMessage(`{
		  "schema_version": "editorial_composition.v1",
		  "composition_id": "plan:scene-01:micro-summary",
		  "scene_id": "scene-01",
		  "window": {"start_us": 10000000, "duration_us": 6000000},
		  "members": [{
		    "member_id": "scene-01-micro-summary",
		    "kind": "summary",
		    "start_us": 11000000,
		    "duration_us": 4000000,
		    "reveal": "progressive",
		    "points": [
		      {"text": "one", "start_us": 11000000, "duration_us": 1500000},
		      {"text": "two", "start_us": 13000000, "duration_us": 2000000}
		    ]
		  }]
		}`)},
	}
	plan.Items = []capmodel.OverlayItem{{
		ID: "scene-01-micro-summary", SceneID: "scene-01", Kind: capmodel.KindSummary,
		TemplateID: capmodel.TemplateSummary, StartUS: 11_000_000, DurationUS: 4_000_000,
		StartMs: 11_000, EndMs: 15_000, Params: map[string]any{"summary_host": true},
	}}
	if err := plan.Validate(); err != nil {
		t.Fatalf("parent plan: %v", err)
	}
	return plan
}

func TestSeparateOverlayItemPlanRebasesASummaryHost(t *testing.T) {
	plan := summaryHostParentPlan(t)
	child, metadata, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.ItemID != "scene-01-micro-summary" {
		t.Fatalf("metadata item id = %q", metadata.ItemID)
	}
	if child.DurationMS != 4000 || child.Items[0].DurationUS != 4_000_000 {
		t.Fatalf("summary child window = %dms / %dus, want the whole 4s member", child.DurationMS, child.Items[0].DurationUS)
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("summary child compositions = %d, want exactly the rebased one", len(child.EditorialCompositions))
	}
	var document struct {
		Window struct {
			StartUS    int64 `json:"start_us"`
			DurationUS int64 `json:"duration_us"`
		} `json:"window"`
		Members []struct {
			StartUS    int64 `json:"start_us"`
			DurationUS int64 `json:"duration_us"`
			Points     []struct {
				StartUS    int64 `json:"start_us"`
				DurationUS int64 `json:"duration_us"`
			} `json:"points"`
		} `json:"members"`
	}
	if err := json.Unmarshal(child.EditorialCompositions[0], &document); err != nil {
		t.Fatal(err)
	}
	if document.Window.StartUS != 0 || document.Window.DurationUS != 4_000_000 {
		t.Fatalf("rebased composition window = %+v", document.Window)
	}
	if len(document.Members) != 1 || document.Members[0].StartUS != 0 || document.Members[0].DurationUS != 4_000_000 {
		t.Fatalf("rebased summary member = %+v", document.Members)
	}
	if len(document.Members[0].Points) != 2 {
		t.Fatalf("rebased summary points = %d", len(document.Members[0].Points))
	}
	if document.Members[0].Points[0].StartUS != 0 || document.Members[0].Points[1].StartUS != 2_000_000 {
		t.Fatalf("rebased point starts = %d, %d", document.Members[0].Points[0].StartUS, document.Members[0].Points[1].StartUS)
	}
}

func TestSummaryChildRejectsAPointOutsideItsWindow(t *testing.T) {
	plan := summaryHostParentPlan(t)
	plan.EditorialCompositions[0] = json.RawMessage(`{
	  "schema_version": "editorial_composition.v1",
	  "composition_id": "bad", "scene_id": "scene-01",
	  "window": {"start_us": 10000000, "duration_us": 6000000},
	  "members": [{
	    "member_id": "scene-01-micro-summary", "kind": "summary",
	    "start_us": 11000000, "duration_us": 4000000, "reveal": "progressive",
	    "points": [{"text": "late", "start_us": 18000000, "duration_us": 1000000}]
	  }]
	}`)
	if _, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0); err == nil {
		t.Fatal("a summary point outside the child window must fail closed")
	}
}
