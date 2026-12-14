package workunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func streamingStockRequest() contract.GenerateRequest {
	return contract.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
			{ID: "s0"},
			{ID: "cut", NoVoiceover: true},
			{ID: "s2"},
			{ID: "s3"},
		}},
		// Index is the position in script_params.segments, the same space the
		// preflight and contract.Scene.Index use.
		StockBindings: []scriptpkg.StockBindingInput{
			{SegmentID: "s0", Index: 0, IndexSet: true, AssetID: "asset-0"},
			{SegmentID: "s2", Index: 2, IndexSet: true, AssetID: "asset-2"},
			{SegmentID: "s3", Index: 3, IndexSet: true, AssetID: "asset-3"},
		},
	}
}

// TestStreamingBodyOrdinalIsIndependentOfEmissionOrder pins the fix for the
// concurrent streaming race: positions are derived from the immutable request
// segments, not from the order in which scene generation completes. A
// no_voiceover cutaway becomes fixed media and owns no body position.
func TestStreamingBodyOrdinalIsIndependentOfEmissionOrder(t *testing.T) {
	req := streamingStockRequest()
	want := map[string]int{"s0": 0, "s2": 1, "s3": 2}
	for id, position := range want {
		scene := contract.Scene{ID: id, Index: segmentIndex(req, id)}
		got, ok := StreamingBodyOrdinal(req, scene)
		if !ok {
			t.Fatalf("scene %q: the request segments must determine a body position", id)
		}
		if got != position {
			t.Fatalf("scene %q body ordinal = %d, want %d", id, got, position)
		}
	}
	if _, ok := StreamingBodyOrdinal(req, contract.Scene{ID: "cut", Index: 1}); ok {
		t.Fatal("a no_voiceover cutaway must not receive a body position")
	}
	if _, ok := StreamingBodyOrdinal(req, contract.Scene{ID: "unknown", Index: 99}); ok {
		t.Fatal("a scene outside the request segments must not receive a guessed position")
	}
}

// TestApplyDurableStockBindingToSceneFollowsSegmentsNotArrival pins the
// end-to-end projection: s3, s2, s0 are completed in that order (the worst
// case the old atomic arrival counter handled), yet each scene must receive
// its own binding and no other scene's stock.
func TestApplyDurableStockBindingToSceneFollowsSegmentsNotArrival(t *testing.T) {
	req := streamingStockRequest()
	indexes := map[string]int{"s0": 0, "s2": 2, "s3": 3}
	for _, id := range []string{"s3", "s2", "s0"} {
		scene := contract.Scene{ID: id, Index: indexes[id]}
		ordinal, ok := StreamingBodyOrdinal(req, scene)
		if !ok {
			t.Fatalf("scene %q: missing body ordinal", id)
		}
		if err := ApplyDurableStockBindingToScene(req, &scene, ordinal); err != nil {
			t.Fatalf("scene %q: %v", id, err)
		}
		if scene.Stock == nil {
			t.Fatalf("scene %q: no stock binding projected", id)
		}
		if want := "asset-" + id[1:]; scene.Stock.AssetID != want {
			t.Fatalf("scene %q received stock %q, want %q", id, scene.Stock.AssetID, want)
		}
	}
}

func segmentIndex(req contract.GenerateRequest, id string) int {
	for i := range req.ScriptParams.Segments {
		if req.ScriptParams.Segments[i].ID == id {
			return i
		}
	}
	return -1
}
