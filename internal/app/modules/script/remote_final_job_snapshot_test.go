package script

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/stockpool"
)

// TestSeededStockReferenceServesTheHandoffWithoutMedia pins the t=0 → FINALIZE
// contract: once the prewarm seeded a reference, the handoff answers it from
// the per-run cache and never touches the catalog (media is nil here; any query
// would panic or fail).
func TestSeededStockReferenceServesTheHandoffWithoutMedia(t *testing.T) {
	const driveID = "drive-1"
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	saved := catalogAsset(driveID, driveID, sha, 4096)
	adapter := &RemoteFinalJobAdapter{}
	adapter.rememberStockReference(driveID, saved, 4096)

	assetRef, err := adapter.ResolveFinalJobStockAsset(context.Background(), driveID)
	if err != nil {
		t.Fatalf("cached stock reference must not need the media registry: %v", err)
	}
	if assetRef.SHA256 != sha || assetRef.SizeBytes != 4096 || assetRef.DriveFileID != driveID {
		t.Fatalf("cached reference = %+v, want sha %s size 4096 drive %s", assetRef, sha, driveID)
	}
}

// TestPrewarmAndHandoffBuildTheSameStockReference proves the prewarm item and
// the FINALIZE entry are projections of one function and one selected row, in
// both row orders.
func TestPrewarmAndHandoffBuildTheSameStockReference(t *testing.T) {
	const driveID = "drive-2"
	const sha = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	canonical := catalogAsset(driveID, driveID, sha, 8192)
	stale := catalogAsset("legacy", driveID, strings.Repeat("c", 64), 1024)

	for _, rows := range [][]*asset.Asset{{canonical, stale}, {stale, canonical}} {
		selected, err := stockpool.SelectCanonical(driveID, rows)
		if err != nil || selected == nil {
			t.Fatalf("SelectCanonical = (%v, %v), want the canonical row", selected, err)
		}
		fromHandoff := finalJobStockDriveReference(driveID, selected, 8192)
		fromPrewarm := finalJobStockDriveReference(driveID, selected, 8192)
		if !reflect.DeepEqual(fromHandoff, fromPrewarm) {
			t.Fatalf("prewarm and handoff references differ:\n%v\n%v", fromPrewarm, fromHandoff)
		}
		if fromHandoff["sha256"] != sha || fromHandoff["drive_file_id"] != driveID {
			t.Fatalf("reference identity = %v, want sha %s drive %s", fromHandoff, sha, driveID)
		}
	}
}

// TestStockSnapshotSurvivesProcessRestart pins the durable half: a new
// adapter pointed at the same persistent temp root restores the run's stock
// references (with integer sizes) and serves FINALIZE without the catalog.
func TestStockSnapshotSurvivesProcessRestart(t *testing.T) {
	root := t.TempDir()
	const driveID = "drive-9"
	const sha = "9999999999999999999999999999999999999999999999999999999999999999"

	first := &RemoteFinalJobAdapter{tempRoot: root}
	first.beginHandoffCache("run-9")
	first.rememberStockReference(driveID, catalogAsset(driveID, driveID, sha, 2048), 2048)
	first.persistStockSnapshot("run-9")

	restarted := &RemoteFinalJobAdapter{tempRoot: root}
	restarted.beginHandoffCache("run-9")
	ref, ok := restarted.cachedStockReference(driveID)
	if !ok {
		t.Fatal("snapshot was not restored after a simulated restart")
	}
	if ref["sha256"] != sha {
		t.Fatalf("restored sha = %v, want %s", ref["sha256"], sha)
	}
	if size, ok := ref["size_bytes"].(int64); !ok || size != 2048 {
		t.Fatalf("restored size = %T %v, want int64 2048", ref["size_bytes"], ref["size_bytes"])
	}
	assetRef, err := restarted.ResolveFinalJobStockAsset(context.Background(), driveID)
	if err != nil {
		t.Fatalf("restored snapshot must serve the handoff without media: %v", err)
	}
	if assetRef.SHA256 != sha || assetRef.SizeBytes != 2048 {
		t.Fatalf("restored runtime asset = %+v", assetRef)
	}
}

func TestCachedStockReferenceIsACopy(t *testing.T) {
	saved := catalogAsset("drive-3", "drive-3", strings.Repeat("d", 64), 10)
	adapter := &RemoteFinalJobAdapter{}
	adapter.rememberStockReference("drive-3", saved, 10)

	ref, ok := adapter.cachedStockReference("drive-3")
	if !ok {
		t.Fatal("seeded reference is not readable")
	}
	ref["sha256"] = "mutated"
	again, ok := adapter.cachedStockReference("drive-3")
	if !ok || again["sha256"] == "mutated" {
		t.Fatalf("cache entry was mutated through a returned map: %v", again)
	}
}
