package renderunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestRenderUnitKeyIncludesClipIndexAndWindow(t *testing.T) {
	scene := contract.Scene{
		ID:            "intro",
		ExecutionMode: kernelscript.SceneExecutionFixedMedia,
		Clips: []*contract.ClipReference{
			{ID: "clip-1", SourceInMS: 0, SourceOutMS: 28_000},
			{ID: "clip-1", SourceInMS: 10_000, SourceOutMS: 55_000},
		},
	}
	units := RenderUnitsForScene(scene)
	if len(units) != 2 {
		t.Fatalf("units = %d, want 2", len(units))
	}
	keyA := RenderUnitKeyForUnit(units[0])
	keyB := RenderUnitKeyForUnit(units[1])
	if keyA == keyB {
		t.Fatalf("two placements of the same clip share key %q", keyA)
	}
	if got, want := RenderUnitKeyWithWindow("intro", "clip-1", 0, 0, 28_000), keyA; got != want {
		t.Fatalf("keyA = %q, want %q", keyA, want)
	}
	// Identical placement and window must reuse the same key.
	identical := SceneRenderUnit{Scene: scene, ClipIndex: 0, Clip: &contract.ClipReference{ID: "clip-1", SourceInMS: 0, SourceOutMS: 28_000}}
	if got := RenderUnitKeyForUnit(identical); got != keyA {
		t.Fatalf("identical unit key = %q, want %q", got, keyA)
	}
}
