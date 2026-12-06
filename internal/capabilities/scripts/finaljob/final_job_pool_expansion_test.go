package finaljob

import (
	"context"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	finaljobdto "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// poolExpansionResolver is a stock library of five 5 s clips plus the folder
// listing the Producer needs to expand a pool slot.
type poolExpansionResolver struct {
	files []FinalJobStockFile
	err   error
}

func (r poolExpansionResolver) ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error) {
	return FinalJobRuntimeAssetV1{}, nil
}

func (r poolExpansionResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 1_000, nil
}

func (r poolExpansionResolver) ListFinalJobStockFolder(context.Context, string) ([]FinalJobStockFile, error) {
	return r.files, r.err
}

func (r poolExpansionResolver) ResolveFinalJobStockAsset(_ context.Context, id string) (FinalJobRuntimeAssetV1, error) {
	return finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": id, "drive_file_id": id, "url": "velox-drive://" + id,
		"sha256": strings.Repeat("c", 64), "size_bytes": int64(4_000_000), "duration_ms": int64(5_000),
	})
}

func newPoolExpansionResolver() poolExpansionResolver {
	files := make([]FinalJobStockFile, 0, 5)
	for _, suffix := range []string{"a", "b", "c", "d", "e"} {
		files = append(files, FinalJobStockFile{ID: "stock-" + suffix, Name: "clip_" + suffix + ".mp4"})
	}
	return poolExpansionResolver{files: files}
}

// TestFinalJobExpandsStockPoolIntoDistinctConcreteScenes pins the 2026-12-06
// fix: a pool slot is no longer an opaque `stockpool:<file id>` handoff the
// Master's asset bridge rejects. The Producer lists the folder, resolves one
// clip per window and splits the scene exactly, so a three-minute scene cycles
// the library instead of looping a single 5 s file.
func TestFinalJobExpandsStockPoolIntoDistinctConcreteScenes(t *testing.T) {
	builder := newFinalJobSceneBuilder(context.Background(),
		contract.GenerateRequest{MediaMode: scriptpkg.MediaModeStockOnly},
		&contract.GenerateResult{Scenes: []contract.Scene{{ID: "scene-1", Index: 0}}, AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{}}},
		newPoolExpansionResolver(), "pool-folder")

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 10_000_000}, contract.Scene{ID: "scene-1"}, true)
	if err != nil {
		t.Fatalf("expand pool: %v", err)
	}
	if !builder.poolExpanded {
		t.Fatal("a resolver that lists the folder must expand the pool and suppress the remote shuffle")
	}
	var total int64
	seen := make(map[string]bool)
	for _, scene := range builder.remoteScenes {
		if scene.StockPoolSlot {
			t.Fatalf("expanded scene %s is still a pool slot", scene.SceneID)
		}
		if scene.Kind != "stock" {
			t.Fatalf("expanded scene %s kind = %q, want stock", scene.SceneID, scene.Kind)
		}
		total += int64(scene.DurationSeconds * 1000)
		id := FinalJobStringValue(scene.Stock["asset_id"])
		if id == "" {
			t.Fatalf("expanded scene %s carries no stock asset", scene.SceneID)
		}
		seen[id] = true
	}
	if total != 10_000 {
		t.Fatalf("expanded scenes sum to %dms, want the 10000ms scene duration", total)
	}
	if len(seen) < 2 {
		t.Fatalf("expansion reused a single asset (%v); the pool must cycle the library", seen)
	}
	if window := builder.stockBoundWindowsMS[builder.remoteScenes[0].SceneID]; window != finalJobPoolChunkMS {
		t.Fatalf("first window = %dms, want the %dms pool chunk", window, finalJobPoolChunkMS)
	}
}

// TestFinalJobRejectsPoolWithoutFolderLister closes the opaque fallback: a
// resolver that cannot list the folder can no longer leave `stockpool:<id>` for
// the Master, because the Producer cannot certify what it did not resolve. The
// failure names the pool and happens before any render spend.
func TestFinalJobRejectsPoolWithoutFolderLister(t *testing.T) {
	builder := newFinalJobSceneBuilder(context.Background(),
		contract.GenerateRequest{MediaMode: scriptpkg.MediaModeStockOnly},
		&contract.GenerateResult{Scenes: []contract.Scene{{ID: "scene-1", Index: 0}}, AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{}}},
		listerlessPoolResolver{}, "pool-folder")

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 10_000_000}, contract.Scene{ID: "scene-1"}, true)
	if err == nil || !strings.Contains(err.Error(), "STOCK_POOL_NOT_EXPANDABLE") {
		t.Fatalf("err = %v, want STOCK_POOL_NOT_EXPANDABLE", err)
	}
	if builder.poolExpanded || len(builder.remoteScenes) != 0 {
		t.Fatalf("a refused pool must not emit scenes: expanded=%v scenes=%d", builder.poolExpanded, len(builder.remoteScenes))
	}
}

// TestFinalJobRejectsEmptyStockPool pins the other silent path: an empty Drive
// listing used to fall back to the opaque slot as well.
func TestFinalJobRejectsEmptyStockPool(t *testing.T) {
	builder := newFinalJobSceneBuilder(context.Background(),
		contract.GenerateRequest{MediaMode: scriptpkg.MediaModeStockOnly},
		&contract.GenerateResult{Scenes: []contract.Scene{{ID: "scene-1", Index: 0}}, AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{}}},
		poolExpansionResolver{}, "pool-folder")

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 10_000_000}, contract.Scene{ID: "scene-1"}, true)
	if err == nil || !strings.Contains(err.Error(), "STOCK_POOL_EMPTY") {
		t.Fatalf("err = %v, want STOCK_POOL_EMPTY", err)
	}
}

// TestFinalJobRejectsPoolListingError keeps a transient Drive outage visible:
// degrading it to an opaque slot sent the failure to the Master after render.
func TestFinalJobRejectsPoolListingError(t *testing.T) {
	builder := newFinalJobSceneBuilder(context.Background(),
		contract.GenerateRequest{MediaMode: scriptpkg.MediaModeStockOnly},
		&contract.GenerateResult{Scenes: []contract.Scene{{ID: "scene-1", Index: 0}}, AudioOutput: contract.AudioOutput{CanonicalTimeline: &capabilityaudio.CanonicalTimeline{}}},
		poolExpansionResolver{err: context.DeadlineExceeded}, "pool-folder")

	err := builder.appendExpandedStockPoolScene(
		capabilityaudio.TimelineSegment{ID: "scene-1", DurationUS: 10_000_000}, contract.Scene{ID: "scene-1"}, true)
	if err == nil || !strings.Contains(err.Error(), "STOCK_POOL_NOT_EXPANDABLE") {
		t.Fatalf("err = %v, want STOCK_POOL_NOT_EXPANDABLE", err)
	}
}

type listerlessPoolResolver struct{}

func (listerlessPoolResolver) ResolveFinalJobAsset(context.Context, string) (FinalJobRuntimeAssetV1, error) {
	return FinalJobRuntimeAssetV1{}, nil
}

func (listerlessPoolResolver) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 0, nil
}
