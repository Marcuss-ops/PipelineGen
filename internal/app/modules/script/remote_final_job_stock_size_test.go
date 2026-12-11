package script

import (
	"context"
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

func stockAssetWithSize(size int64) *asset.Asset {
	saved := &asset.Asset{}
	if size > 0 {
		saved.SetMetadataInt("size_bytes", int(size))
	}
	return saved
}

// Ticket belen-stefano-postmortem/12: an asset whose catalogue row carries a
// verified size must never reach Drive. The previous unconditional
// GetFileMeta made this the 113-call, 40-second path.
func TestResolveStockSizeUsesCatalogWithoutCallingDrive(t *testing.T) {
	driveCalls := 0
	resolution, err := resolveStockSize(context.Background(), stockAssetWithSize(1_870_981),
		func(context.Context) (int64, error) {
			t.Fatal("location must not be read when the catalogue has a size")
			return 0, nil
		},
		func(context.Context) (int64, error) { driveCalls++; return 0, nil },
	)
	if err != nil {
		t.Fatalf("resolveStockSize: %v", err)
	}
	if resolution.Size != 1_870_981 || resolution.Source != stockSizeFromCatalog {
		t.Fatalf("resolution = %+v, want catalog size 1,870,981", resolution)
	}
	if driveCalls != 0 {
		t.Fatalf("Drive was called %d times for a catalogued asset, want 0", driveCalls)
	}
}

func TestResolveStockSizeFallsBackToLocationBeforeDrive(t *testing.T) {
	driveCalls := 0
	resolution, err := resolveStockSize(context.Background(), stockAssetWithSize(0),
		func(context.Context) (int64, error) { return 808_583, nil },
		func(context.Context) (int64, error) { driveCalls++; return 0, nil },
	)
	if err != nil {
		t.Fatalf("resolveStockSize: %v", err)
	}
	if resolution.Size != 808_583 || resolution.Source != stockSizeFromLocation {
		t.Fatalf("resolution = %+v, want location size 808,583", resolution)
	}
	if driveCalls != 0 {
		t.Fatalf("Drive was called %d times when asset_locations had the size, want 0", driveCalls)
	}
}

func TestResolveStockSizeCallsDriveOnlyWhenBothLocalFactsAreMissing(t *testing.T) {
	resolution, err := resolveStockSize(context.Background(), stockAssetWithSize(0),
		func(context.Context) (int64, error) { return 0, nil },
		func(context.Context) (int64, error) { return 3152434, nil },
	)
	if err != nil {
		t.Fatalf("resolveStockSize: %v", err)
	}
	if resolution.Size != 3152434 || resolution.Source != stockSizeFromDrive || !resolution.DriveCalled {
		t.Fatalf("resolution = %+v, want a counted Drive fallback of 3,152,434", resolution)
	}
}

// A row marked stale is the only reason to skip its saved size: an in-place
// Drive rewrite may have changed the bytes before the reconciler caught up.
func TestResolveStockSizeHonoursStaleMarker(t *testing.T) {
	saved := stockAssetWithSize(1_870_981)
	saved.SetMetadataString("provider.size_stale", "true")
	resolution, err := resolveStockSize(context.Background(), saved,
		func(context.Context) (int64, error) { return 808_583, nil },
		func(context.Context) (int64, error) { t.Fatal("location answered before Drive"); return 0, nil },
	)
	if err != nil {
		t.Fatalf("resolveStockSize: %v", err)
	}
	if resolution.Size != 808_583 || resolution.Source != stockSizeFromLocation {
		t.Fatalf("resolution = %+v, want the reconciled location size for a stale row", resolution)
	}
}

// Unknown is not zero: when every reader fails the handoff must stop with the
// asset id instead of publishing a reference with an invented size.
func TestResolveStockSizeFailsClosedWhenEveryFactIsMissing(t *testing.T) {
	_, err := resolveStockSize(context.Background(), stockAssetWithSize(0),
		func(context.Context) (int64, error) { return 0, errors.New("no location row") },
		func(context.Context) (int64, error) { return 0, errors.New("drive 404") },
	)
	if err == nil {
		t.Fatal("resolveStockSize accepted an asset with no measurable size")
	}
}
