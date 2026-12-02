package renderqueue

import (
	"testing"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// TestMapRunSeedPrefersCreativeIdentity pins the cache-bust fix: the sealed
// creative seed and the project identity outrank submission ids, which change
// on every retry and must not change a project's map style.
func TestMapRunSeedPrefersCreativeIdentity(t *testing.T) {
	cases := []struct {
		name string
		plan capmodel.OverlayPlan
		want string
	}{
		{
			name: "creative seed wins",
			plan: capmodel.OverlayPlan{MotionSeed: "creative", ProjectID: "project", ResultJobID: "retry-2", PlanID: "plan"},
			want: "creative",
		},
		{
			name: "project identity outranks submission ids",
			plan: capmodel.OverlayPlan{ProjectID: "project", ResultJobID: "retry-2", PlanID: "plan"},
			want: "project",
		},
		{
			name: "plan identity remains the fallback",
			plan: capmodel.OverlayPlan{PlanID: "plan", ResultJobID: "retry-2"},
			want: "plan",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapRunSeed(tc.plan); got != tc.want {
				t.Fatalf("mapRunSeed() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMapPayloadDropsPinLabelsOnlyWhenLabelsAreOff pins the cross-language
// cache contract: with labels disabled the localized text leaves the render
// payload so identical maps share a content cache across languages, while the
// labelled path keeps the label.
func TestMapPayloadDropsPinLabelsOnlyWhenLabelsAreOff(t *testing.T) {
	plan := capmodel.OverlayPlan{
		Items:  []capmodel.OverlayItem{{}},
		FPSNum: 25, FPSDen: 1, DurationMS: 1000,
	}
	profile := capoverlay.MapEncodeProfile{}

	labelled := mapRenderPresentation{
		Label: "Roma",
		Pins:  []map[string]any{{"id": "city:roma", "label": "Roma", "latitude": 41.9, "longitude": 12.5}},
	}
	pins := labelled.payload(plan, 1920, 1080, "cpu", profile)["pins"].([]map[string]any)
	if pins[0]["label"] != "Roma" {
		t.Fatalf("labelled mode must keep the pin label, got %v", pins[0])
	}

	unlabelled := mapRenderPresentation{
		Label: "none",
		Pins:  []map[string]any{{"id": "city:roma", "label": "Roma", "latitude": 41.9, "longitude": 12.5}},
	}
	pins = unlabelled.payload(plan, 1920, 1080, "cpu", profile)["pins"].([]map[string]any)
	if _, present := pins[0]["label"]; present {
		t.Fatalf("label=none must strip the pin label from the payload, got %v", pins[0])
	}
	if pins[0]["id"] != "city:roma" {
		t.Fatalf("label stripping must keep pin identity, got %v", pins[0])
	}
}
