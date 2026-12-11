package scriptpreflight

import (
	"context"
	"strings"
	"testing"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

type stockRowsStub struct {
	rows []*asset.Asset
}

func (s stockRowsStub) ResolveByDriveFileID(context.Context, string) ([]*asset.Asset, error) {
	return s.rows, nil
}

func (s stockRowsStub) ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error) {
	return nil, nil
}

func (s stockRowsStub) ResolveByDriveFileIDs(context.Context, []string) ([]*asset.Asset, error) {
	return s.rows, nil
}

func stockRow(id, driveID, sha string) *asset.Asset {
	row := &asset.Asset{ID: id, Name: id}
	row.SetDriveFileID(driveID)
	row.SetContentHash(sha)
	return row
}

// The single-reference preflight used the first SQL row; with the stale row
// first it certified SHA B while the handoff would publish the canonical SHA A.
func TestScriptStockPreflightGatePicksCanonicalRowRegardlessOfOrder(t *testing.T) {
	const driveID = "drive-1"
	const canonicalSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	stale := stockRow("legacy", driveID, strings.Repeat("b", 64))
	canonical := stockRow(driveID, driveID, canonicalSHA)

	gate := scriptStockPreflightGate{registry: stockRowsStub{rows: []*asset.Asset{stale, canonical}}}
	fact, found, err := gate.PreflightStockFacts(context.Background(), scriptapi.StockPreflightRef{
		Kind: scriptapi.StockReferenceKindDriveFile, ID: driveID,
	})
	if err != nil || !found {
		t.Fatalf("PreflightStockFacts = found %v err %v", found, err)
	}
	if fact.ContentSHA256Len != 64 {
		t.Fatalf("fact = %+v, want the canonical 64-hex identity", fact)
	}
}

func TestScriptStockPreflightGateFailsClosedOnAmbiguousIdentity(t *testing.T) {
	first := stockRow("legacy-a", "drive-2", strings.Repeat("c", 64))
	second := stockRow("legacy-b", "drive-2", strings.Repeat("d", 64))
	gate := scriptStockPreflightGate{registry: stockRowsStub{rows: []*asset.Asset{first, second}}}

	_, _, err := gate.PreflightStockFacts(context.Background(), scriptapi.StockPreflightRef{
		Kind: scriptapi.StockReferenceKindDriveFile, ID: "drive-2",
	})
	if err == nil || !strings.Contains(err.Error(), "conflicting catalog identities") {
		t.Fatalf("ambiguous identity err = %v, want a fail-closed conflict", err)
	}
}

func TestScriptStockFoldersGateReportsAmbiguousPoolIdentity(t *testing.T) {
	const driveID = "drive-3"
	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{{ID: driveID, Name: "clip.mp4", MimeType: "video/mp4"}}},
		registry: stockRowsStub{rows: []*asset.Asset{
			stockRow("legacy-a", driveID, strings.Repeat("e", 64)),
			stockRow("legacy-b", driveID, strings.Repeat("f", 64)),
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v err %v", found, err)
	}
	if fact.Certified != 0 || len(fact.NotAssemblyReady) != 1 {
		t.Fatalf("pool fact = %+v, want one actionable ambiguity", fact)
	}
	if got := fact.NotAssemblyReady[0]; !strings.Contains(got, "identità Drive ambigua") || !strings.Contains(got, "media_assets") {
		t.Fatalf("ambiguity reason = %q, want the reconciliation remedy", got)
	}
}
