package model

import (
	"encoding/json"
	"testing"
)

const summaryHostComposition = `{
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
      {"text": "Japan had 56 million people in 2005", "start_us": 11000000, "duration_us": 1500000},
      {"text": "By 2015 it had 70 million", "start_us": 13000000, "duration_us": 2000000}
    ]
  }]
}`

func summaryHostPlan(enabled bool) OverlayPlan {
	return OverlayPlan{
		SchemaVersion:                SchemaVersionPlan,
		PlanID:                       "summary-host-plan",
		VideoID:                      "summary-host-video",
		Width:                        1920,
		Height:                       1080,
		FPSNum:                       24,
		FPSDen:                       1,
		EditorialCompositions:        []json.RawMessage{json.RawMessage(summaryHostComposition)},
		EditorialCompositionsEnabled: enabled,
	}
}

func TestMaterializeEditorialSummaryItemsAddsOneHostPerSummary(t *testing.T) {
	plan := summaryHostPlan(true)
	if err := MaterializeEditorialSummaryItems(&plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("summary hosts = %d, want 1: %+v", len(plan.Items), plan.Items)
	}
	host := plan.Items[0]
	if host.ID != "scene-01-micro-summary" || host.Kind != KindSummary || host.TemplateID != TemplateSummary {
		t.Fatalf("summary host identity = %+v", host)
	}
	if host.SceneID != "scene-01" || host.StartUS != 11_000_000 || host.DurationUS != 4_000_000 {
		t.Fatalf("summary host window = %+v", host)
	}
	if host.StartMs != 11_000 || host.EndMs != 15_000 {
		t.Fatalf("summary host millisecond projection = %d..%d", host.StartMs, host.EndMs)
	}
	if host.Params["summary_host"] != true {
		t.Fatalf("summary host marker missing: %+v", host.Params)
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("materialized plan must validate: %v", err)
	}
	// Idempotence: a second pass (localized plans are enabled twice) must not
	// duplicate the clip.
	if err := MaterializeEditorialSummaryItems(&plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("second materialize pass duplicated the host: %+v", plan.Items)
	}
}

func TestMaterializeEditorialSummaryItemsIsDisabledWithoutOptIn(t *testing.T) {
	plan := summaryHostPlan(false)
	if err := MaterializeEditorialSummaryItems(&plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 0 {
		t.Fatalf("disabled plan must stay unchanged: %+v", plan.Items)
	}
}

func TestMaterializeEditorialSummaryItemsKeepsAnExistingItem(t *testing.T) {
	plan := summaryHostPlan(true)
	plan.Items = []OverlayItem{{
		ID: "scene-01-micro-summary", TemplateID: "IMPORTANT_PHRASE", Kind: "text_phrase",
		StartUS: 11_000_000, DurationUS: 4_000_000, StartMs: 11_000, EndMs: 15_000,
	}}
	if err := MaterializeEditorialSummaryItems(&plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 1 || plan.Items[0].TemplateID != "IMPORTANT_PHRASE" {
		t.Fatalf("an item with the member id must win over the host: %+v", plan.Items)
	}
}
