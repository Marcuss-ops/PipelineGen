package script

// Stock size resolution order (2026-12-11, ticket belen-stefano-postmortem/12).
//
// The in-place Drive upload fix in d177b02c1 made the saved size suspect, and
// the first repair asked Drive for EVERY asset: 113 serial round-trips added
// ~40 s to every handoff. The catalogue is authoritative again because ingest
// now writes size and SHA together; Drive is the last resort, not the default.
//
// Order:
//  1. the saved registry row (media_assets.metadata_json.size_bytes);
//  2. asset_locations.file_size_bytes, written locally by ingest;
//  3. Google Drive metadata, only when both local facts are absent.
//
// A row explicitly marked stale skips step 1. "Unknown" is never treated as
// zero: a missing size is an error, not a silent fallback.

import (
	"context"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

// stockSizeSource names which fact answered the size question. It is emitted
// in the handoff receipt so a regression to serial Drive calls is visible
// without reading the code.
type stockSizeSource string

const (
	stockSizeFromCatalog  stockSizeSource = "catalog"
	stockSizeFromLocation stockSizeSource = "location"
	stockSizeFromDrive    stockSizeSource = "drive"
)

// stockSizeResolution is the answer plus the provenance needed by the
// handoff counters.
type stockSizeResolution struct {
	Size   int64
	Source stockSizeSource
	// DriveCalled is true when the provider had to be consulted.
	DriveCalled bool
}

// stockSizeStale reports whether the saved row explicitly marks its size as
// stale (for example because the Drive file was replaced in place before the
// reconciler rewrote the row).
func stockSizeStale(saved *asset.Asset) bool {
	if saved == nil {
		return false
	}
	raw := strings.TrimSpace(saved.GetMetadataString("provider.size_stale"))
	return strings.EqualFold(raw, "true") || raw == "1"
}

// resolveStockSize applies the catalogue-first order. locationSize and
// driveSize are injected so the decision is testable without a database or a
// network; the caller passes the real readers.
func resolveStockSize(
	ctx context.Context,
	saved *asset.Asset,
	locationSize func(context.Context) (int64, error),
	driveSize func(context.Context) (int64, error),
) (stockSizeResolution, error) {
	if saved == nil {
		return stockSizeResolution{}, fmt.Errorf("stock size: saved registry row is missing")
	}
	if !stockSizeStale(saved) {
		if size := saved.SizeBytes(); size > 0 {
			return stockSizeResolution{Size: size, Source: stockSizeFromCatalog}, nil
		}
	}
	if locationSize != nil {
		size, err := locationSize(ctx)
		if err == nil && size > 0 {
			return stockSizeResolution{Size: size, Source: stockSizeFromLocation}, nil
		}
	}
	if driveSize == nil {
		return stockSizeResolution{}, fmt.Errorf("stock size: no local size and no Drive reader configured")
	}
	size, err := driveSize(ctx)
	resolution := stockSizeResolution{Source: stockSizeFromDrive, DriveCalled: true}
	if err != nil {
		return resolution, err
	}
	if size <= 0 {
		return resolution, fmt.Errorf("stock size: Drive returned a non-positive size")
	}
	resolution.Size = size
	return resolution, nil
}

func (a *RemoteFinalJobAdapter) resetStockSizeCounters() {
	if a == nil {
		return
	}
	a.stockSizeCatalog.Store(0)
	a.stockSizeFallback.Store(0)
	a.stockSizeDriveCalls.Store(0)
}

// stockSizeMetrics is the one-line provenance printed with the handoff. It is
// deliberately always present: a zero value is the healthy answer, not noise.
func (a *RemoteFinalJobAdapter) stockSizeMetrics() string {
	if a == nil {
		return "stock_size_catalog=0 stock_size_fallback=0 stock_size_drive_calls=0"
	}
	return fmt.Sprintf("stock_size_catalog=%d stock_size_fallback=%d stock_size_drive_calls=%d",
		a.stockSizeCatalog.Load(), a.stockSizeFallback.Load(), a.stockSizeDriveCalls.Load())
}

// driveSizeReader adapts the Drive Reader port to the injected closure.
func driveSizeReader(reader drive.Reader, id string) func(context.Context) (int64, error) {
	return func(ctx context.Context) (int64, error) {
		meta, err := reader.GetFileMeta(ctx, id)
		if err != nil {
			return 0, fmt.Errorf("read stock Drive metadata %q: %w", id, err)
		}
		if meta == nil {
			return 0, fmt.Errorf("read stock Drive metadata %q: empty response", id)
		}
		return meta.Size, nil
	}
}
