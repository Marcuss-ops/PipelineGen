package finaljob

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ticket 02: a scene the payload bound to stock must never be routed through
// the clip-only path when the projection lost the binding.
func TestAppendSegmentReportsLostStockBinding(t *testing.T) {
	req := contract.GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		StockBindings: []scriptpkg.StockBindingInput{{
			Index: 44, IndexSet: true, SegmentID: "epilogo-riflessione-01", AssetID: "asset-1",
		}},
	}
	builder := &finalJobSceneBuilder{
		req:        req,
		scenesByID: map[string]contract.Scene{"epilogo-riflessione-01": {ID: "epilogo-riflessione-01"}},
	}
	err := builder.appendSegment(capabilityaudio.TimelineSegment{ID: "epilogo-riflessione-01"})
	if err == nil || !strings.Contains(err.Error(), "STOCK_BINDING_LOST") {
		t.Fatalf("lost stock binding error = %v", err)
	}
}

func TestDeclaredStockBindingForSegmentMatchesBothIdentities(t *testing.T) {
	bindings := []scriptpkg.StockBindingInput{
		{SegmentID: "epilogo-finale"},
		{SceneID: "scene-0"},
	}
	if !declaredStockBindingForSegment(bindings, "epilogo-finale") {
		t.Fatal("segment_id binding not detected")
	}
	if !declaredStockBindingForSegment(bindings, "scene-0") {
		t.Fatal("scene_id binding not detected")
	}
	if declaredStockBindingForSegment(bindings, "clip-00") {
		t.Fatal("unbound segment reported as bound")
	}
}
