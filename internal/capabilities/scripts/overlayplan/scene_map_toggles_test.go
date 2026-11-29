package overlayplan

import (
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestApplySceneMapTogglesDropsOnlyExplicitlyDisabledSceneMaps(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "map-off", SceneID: "scene-0", Kind: "map"},
		{ID: "phrase-off", SceneID: "scene-0", Kind: "text_phrase"},
		{ID: "map-on", SceneID: "scene-1", Kind: "map"},
	}}
	result := &contract.GenerateResult{Scenes: []contract.Scene{{
		ID: "scene-0",
		OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
			scriptpkg.OverlayCategoryMaps: scriptpkg.ToggleDisabled,
		},
	}}}

	applySceneMapToggles(plan, result)
	if len(plan.Items) != 2 {
		t.Fatalf("items after map toggle = %+v, want phrase and enabled-scene map", plan.Items)
	}
	if plan.Items[0].ID != "phrase-off" || plan.Items[1].ID != "map-on" {
		t.Fatalf("items after map toggle = %+v, want phrase-off and map-on", plan.Items)
	}
}
