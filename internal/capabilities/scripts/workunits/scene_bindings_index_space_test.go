package workunits

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Ticket 01 (Sauce Walka, 2026-12-13): a clip segment and its comment segment
// fuse into one scene, so the position in script_params.segments (1) differs
// from the body ordinal (0). The declared index is a SEGMENT position and must
// be accepted by both the batch projection and the preflight.
func fusedSceneFixture() (contract.GenerateRequest, []contract.Scene) {
	req := contract.GenerateRequest{
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "intro-clip-01"},
			{ID: "chapter-01"}, // fuses with the clip above into one scene
			{ID: "chapter-clip-01", NoVoiceover: true},
			{ID: "epilogue-01"},
		}},
		StockBindings: []scriptpkg.StockBindingInput{
			{SegmentID: "chapter-01", Index: 1, IndexSet: true, AssetID: "asset-fused"},
		},
	}
	scenes := []contract.Scene{
		{ID: "intro-clip-01", Index: 0, ExecutionMode: scriptpkg.SceneExecutionGenerated},
		{ID: "chapter-01", Index: 1, ExecutionMode: scriptpkg.SceneExecutionGenerated},
		{ID: "epilogue-01", Index: 3, ExecutionMode: scriptpkg.SceneExecutionGenerated},
	}
	return req, scenes
}

func TestApplyDurableStockBindingsAcceptsSegmentPosition(t *testing.T) {
	req, scenes := fusedSceneFixture()
	if err := ApplyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("segment position rejected: %v", err)
	}
	if scenes[1].Stock == nil || scenes[1].Stock.AssetID != "asset-fused" {
		t.Fatalf("fused scene did not receive the stock binding: %+v", scenes[1].Stock)
	}
}

func TestApplyDurableStockBindingsRejectsBodyOrdinal(t *testing.T) {
	req, scenes := fusedSceneFixture()
	req.StockBindings[0].Index = 0 // the body ordinal: no longer the contract
	err := ApplyDurableStockBindings(req, scenes)
	if err == nil {
		t.Fatal("body ordinal accepted as a segment position")
	}
	if !strings.Contains(err.Error(), "segment position") {
		t.Fatalf("error does not name the expected space: %v", err)
	}
	if strings.Contains(err.Error(), "scene position") {
		t.Fatalf("error still names the old space: %v", err)
	}
}

func TestApplyDurableStockBindingToSceneUsesSegmentIndex(t *testing.T) {
	req, scenes := fusedSceneFixture()
	scene := scenes[1]
	// Streaming passes a body ordinal (0) for a scene whose segment position
	// is 1. The declared index 1 must still match.
	if err := ApplyDurableStockBindingToScene(req, &scene, 0); err != nil {
		t.Fatalf("segment position rejected in streaming: %v", err)
	}
	if scene.Stock == nil || scene.Stock.AssetID != "asset-fused" {
		t.Fatalf("streamed scene did not receive the stock binding: %+v", scene.Stock)
	}
}

func TestIndexOnlyBindingResolvesSegmentPosition(t *testing.T) {
	req, scenes := fusedSceneFixture()
	req.StockBindings = []scriptpkg.StockBindingInput{
		{Index: 3, IndexSet: true, AssetID: "asset-epilogue"},
	}
	if err := ApplyDurableStockBindings(req, scenes); err != nil {
		t.Fatalf("segment position rejected: %v", err)
	}
	if scenes[2].Stock == nil || scenes[2].Stock.AssetID != "asset-epilogue" {
		t.Fatalf("epilogue did not receive the stock binding: %+v", scenes[2].Stock)
	}

	// A fixed cutaway owns no body scene, so an index pointing at it fails.
	req.StockBindings = []scriptpkg.StockBindingInput{
		{Index: 2, IndexSet: true, AssetID: "asset-cut"},
	}
	if err := ApplyDurableStockBindings(req, scenes); err == nil {
		t.Fatal("index pointing at a fixed cutaway was accepted")
	}
}
