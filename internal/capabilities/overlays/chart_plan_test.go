package overlays

import (
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func chartMaterializePlan(items ...capmodel.OverlayItem) *capmodel.OverlayPlan {
	return &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan,
		PlanID:        "chart-plan",
		VideoID:       "chart-video",
		Width:         1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		DurationMS: 20_000,
		Items:      items,
	}
}

func chartValueItem(id, text string, startUS, durationUS int64) capmodel.OverlayItem {
	return capmodel.OverlayItem{
		ID: id, SceneID: "scene-01", Kind: "number", TemplateID: "NUMBER",
		Text: text, StartUS: startUS, DurationUS: durationUS,
		StartMs: startUS / 1000, EndMs: (startUS + durationUS + 999) / 1000,
		Params: map[string]any{"chart": true},
	}
}

func TestMaterializeChartItemsBuildsALabelAndNativeBars(t *testing.T) {
	plan := chartMaterializePlan(
		chartValueItem("japan-2005", "56", 1_000_000, 2_000_000),
		chartValueItem("japan-2015", "70", 3_000_000, 2_000_000),
	)
	cards, err := MaterializeChartItems(plan)
	if err != nil {
		t.Fatal(err)
	}
	if cards != 1 || plan.ChartCards != 1 {
		t.Fatalf("chart cards = %d / %d, want 1", cards, plan.ChartCards)
	}
	var label *capmodel.OverlayItem
	bars := 0
	for index := range plan.Items {
		item := &plan.Items[index]
		if item.Params["chart_card"] == true {
			label = item
		}
		if item.Params["chart_bar"] == true {
			bars++
			if item.Kind != "shape" || item.MotionID != chartBarMotionID {
				t.Fatalf("chart bar = %+v", *item)
			}
		}
		if item.Params["chart"] == true {
			t.Fatalf("the per-value chart number must be replaced by the graph: %+v", *item)
		}
	}
	if label == nil {
		t.Fatalf("chart label card missing: %+v", plan.Items)
	}
	if label.Text != "56\n70" {
		t.Fatalf("chart label text = %q, want the two grounded values", label.Text)
	}
	if label.StartUS != 1_000_000 || label.DurationUS != 4_000_000 {
		t.Fatalf("chart window = %d..%d", label.StartUS, label.StartUS+label.DurationUS)
	}
	if bars != 2 {
		t.Fatalf("chart bars = %d, want one per value", bars)
	}
	if plan.Fingerprint == "" {
		t.Fatal("materialized chart plan must be re-sealed")
	}
	// Idempotent: a second pass after the card exists must not add a second graph.
	if again, err := MaterializeChartItems(plan); err != nil || again != 1 || len(plan.Items) != 3 {
		t.Fatalf("second materialize = %d items=%d err=%v", again, len(plan.Items), err)
	}
}

func TestMaterializeChartItemsLeavesUnreadableValuesAlone(t *testing.T) {
	plan := chartMaterializePlan(
		chartValueItem("spoken", "56 milioni", 1_000_000, 2_000_000),
		chartValueItem("plain", "70", 3_000_000, 2_000_000),
	)
	if cards, err := MaterializeChartItems(plan); err != nil || cards != 0 {
		t.Fatalf("unreadable value must not fabricate a chart: cards=%d err=%v", cards, err)
	}
	if len(plan.Items) != 2 {
		t.Fatalf("unreadable values were rewritten: %+v", plan.Items)
	}
}

func TestMaterializeChartItemsSkipsACrowdedWindow(t *testing.T) {
	plan := chartMaterializePlan(
		chartValueItem("a", "56", 1_000_000, 2_000_000),
		chartValueItem("b", "70", 3_000_000, 2_000_000),
	)
	for i := 0; i < DefaultOverlapBudget; i++ {
		plan.Items = append(plan.Items, capmodel.OverlayItem{
			ID: "phrase-" + string(rune('a'+i)), SceneID: "scene-01", Kind: "text_phrase",
			TemplateID: "IMPORTANT_PHRASE", Text: "already on screen",
			StartUS: 1_000_000, DurationUS: 4_000_000, StartMs: 1_000, EndMs: 5_000,
		})
	}
	if cards, err := MaterializeChartItems(plan); err != nil || cards != 0 {
		t.Fatalf("crowded window must stay untouched: cards=%d err=%v", cards, err)
	}
}
