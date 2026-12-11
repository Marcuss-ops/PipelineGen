package finaljob

import (
	"context"
	"fmt"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	finaljobdto "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// poolCursorResolver is a folder whose files may be valid (duration_ms) or
// invalid (absent from durations). It counts every resolver call so the test
// can prove that a rejected file is not paid for twice.
type poolCursorResolver struct {
	files     []FinalJobStockFile
	durations map[string]int64
	calls     map[string]int
}

func (r *poolCursorResolver) ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error) {
	return FinalJobRuntimeAssetV1{}, nil
}

func (r *poolCursorResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 1_000, nil
}

func (r *poolCursorResolver) ListFinalJobStockFolder(context.Context, string) ([]FinalJobStockFile, error) {
	return r.files, nil
}

func (r *poolCursorResolver) ResolveFinalJobStockAsset(_ context.Context, id string) (FinalJobRuntimeAssetV1, error) {
	r.calls[id]++
	durationMS, ok := r.durations[id]
	if !ok {
		return FinalJobRuntimeAssetV1{}, fmt.Errorf("stock file %s is not indexed", id)
	}
	asset, err := finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": id, "drive_file_id": id, "url": "velox-drive://" + id,
		"sha256": strings.Repeat("c", 64), "size_bytes": int64(4_000_000), "duration_ms": durationMS,
	})
	return asset, err
}

func newPoolCursorBuilder(resolver *poolCursorResolver) *finalJobSceneBuilder {
	return newFinalJobSceneBuilder(context.Background(),
		contract.GenerateRequest{MediaMode: scriptpkg.MediaModeStockOnly},
		&contract.GenerateResult{
			Scenes:      []contract.Scene{{ID: "scene-1", Index: 0}},
			AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{}},
		},
		resolver, "pool-folder")
}

func poolFiles(ids ...string) []FinalJobStockFile {
	files := make([]FinalJobStockFile, 0, len(ids))
	for _, id := range ids {
		files = append(files, FinalJobStockFile{ID: id, Name: id + ".mp4"})
	}
	return files
}

func placedAssetIDs(builder *finalJobSceneBuilder) []string {
	ids := make([]string, 0, len(builder.remoteScenes))
	for _, scene := range builder.remoteScenes {
		ids = append(ids, FinalJobStringValue(scene.Stock["asset_id"]))
	}
	return ids
}

// TestExpandedStockPoolSkipsInvalidFirstAsset pins Bug A: a single unresolvable
// file at the cursor must be skipped, not retried len(files) times.
func TestExpandedStockPoolSkipsInvalidFirstAsset(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("bad0", "good1", "good2"),
		durations: map[string]int64{"good1": 5_000, "good2": 5_000},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 9_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	if got := strings.Join(placedAssetIDs(builder), ","); got != "good1,good2" {
		t.Fatalf("placed %s, want good1,good2", got)
	}
	if resolver.calls["bad0"] != 1 {
		t.Fatalf("bad0 resolved %d times, want exactly 1", resolver.calls["bad0"])
	}
}

// TestExpandedStockPoolSkipsInvalidMiddleAsset keeps the cursor advancing over
// a rejected candidate in the middle of the listing.
func TestExpandedStockPoolSkipsInvalidMiddleAsset(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("good0", "bad1", "good2"),
		durations: map[string]int64{"good0": 5_000, "good2": 5_000},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 9_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	if got := strings.Join(placedAssetIDs(builder), ","); got != "good0,good2" {
		t.Fatalf("placed %s, want good0,good2", got)
	}
	if resolver.calls["bad1"] != 1 {
		t.Fatalf("bad1 resolved %d times, want exactly 1", resolver.calls["bad1"])
	}
}

// TestExpandedStockPoolSkipsSubFrameVisibleAsset covers a file whose physical
// duration leaves less than one output frame after the safety margin.
func TestExpandedStockPoolSkipsSubFrameVisibleAsset(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("tiny", "good1"),
		durations: map[string]int64{"tiny": 210, "good1": 5_000},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 5_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	if resolver.calls["tiny"] != 1 {
		t.Fatalf("tiny resolved %d times, want exactly 1", resolver.calls["tiny"])
	}
	for _, scene := range builder.remoteScenes {
		if FinalJobStringValue(scene.Stock["asset_id"]) == "tiny" {
			t.Fatalf("sub-frame asset was placed: %+v", scene)
		}
	}
}

// TestExpandedStockPoolCyclesValidAssetsForLongScene pins Bug B: a scene longer
// than the folder must cycle the pool instead of failing at len(files) tries.
func TestExpandedStockPoolCyclesValidAssetsForLongScene(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("good0", "good1"),
		durations: map[string]int64{"good0": 5_000, "good1": 5_000},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 18_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	ids := placedAssetIDs(builder)
	if got := strings.Join(ids, ","); got != "good0,good1,good0,good1" {
		t.Fatalf("placed %s, want good0,good1,good0,good1", got)
	}
	var total int64
	for _, scene := range builder.remoteScenes {
		total += int64(scene.DurationSeconds * 1000)
	}
	if total != 18_000 {
		t.Fatalf("placements sum to %dms, want 18000", total)
	}
	if resolver.calls["good0"] != 1 || resolver.calls["good1"] != 1 {
		t.Fatalf("calls = %v, want one lookup per valid file", resolver.calls)
	}
}

// TestExpandedStockPoolCyclesSkippingInvalidAndMemoizesFailures proves that a
// rejected file is resolved once and reused from the invalid set on later turns.
func TestExpandedStockPoolCyclesSkippingInvalidAndMemoizesFailures(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("bad0", "good1"),
		durations: map[string]int64{"good1": 5_000},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 14_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	if got := strings.Join(placedAssetIDs(builder), ","); got != "good1,good1,good1" {
		t.Fatalf("placed %s, want good1,good1,good1", got)
	}
	if resolver.calls["bad0"] != 1 || resolver.calls["good1"] != 1 {
		t.Fatalf("calls = %v, want bad0=1 good1=1", resolver.calls)
	}
}

// TestExpandedStockPoolFailsClosedWhenAllAssetsInvalid keeps the failure
// explicit and bound to one full pass over the folder.
func TestExpandedStockPoolFailsClosedWhenAllAssetsInvalid(t *testing.T) {
	resolver := &poolCursorResolver{
		files:     poolFiles("bad0", "bad1", "bad2"),
		durations: map[string]int64{},
		calls:     map[string]int{},
	}
	builder := newPoolCursorBuilder(resolver)

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 9_000_000}, contract.Scene{ID: "scene-1"}, false)
	if err == nil {
		t.Fatal("all-invalid pool must fail closed")
	}
	if !strings.Contains(err.Error(), "scanned 3 candidates") || !strings.Contains(err.Error(), "not indexed") {
		t.Fatalf("err = %v, want candidate count and last error", err)
	}
	for _, id := range []string{"bad0", "bad1", "bad2"} {
		if resolver.calls[id] != 1 {
			t.Fatalf("%s resolved %d times, want exactly 1 (%v)", id, resolver.calls[id], resolver.calls)
		}
	}
}
