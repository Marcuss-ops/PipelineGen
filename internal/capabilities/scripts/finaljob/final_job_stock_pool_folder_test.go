package finaljob

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// A folder-only binding is a pool by construction (ticket 12). The final job
// must route it through the compiled stock pool, not through the concrete
// asset path that requires an asset_id/drive_link.
func TestFinalJobStockPoolFolderInfersFolderOnlyBinding(t *testing.T) {
	req := contract.GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		StockBindings: []scriptpkg.StockBindingInput{{
			SegmentID: "epilogo-01", FolderID: "folder-1",
		}},
	}
	got, err := finalJobStockPoolFolder(req)
	if err != nil {
		t.Fatalf("folder-only pool: %v", err)
	}
	if got != "folder-1" {
		t.Fatalf("pool folder = %q, want folder-1", got)
	}
}

// A concrete asset that carries a folder as provenance is not a pool.
func TestFinalJobStockPoolFolderRejectsConcreteAsset(t *testing.T) {
	req := contract.GenerateRequest{
		MediaMode: scriptpkg.MediaModeMixed,
		StockBindings: []scriptpkg.StockBindingInput{{
			SegmentID: "epilogo-01", AssetID: "asset-1", FolderID: "folder-1",
		}},
	}
	got, err := finalJobStockPoolFolder(req)
	if err != nil {
		t.Fatalf("concrete stock binding: %v", err)
	}
	if got != "" {
		t.Fatalf("concrete binding selected pool folder %q", got)
	}
}
