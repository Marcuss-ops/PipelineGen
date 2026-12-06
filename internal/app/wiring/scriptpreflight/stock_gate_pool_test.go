package scriptpreflight

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

// tickets 50/54: the pool gate joins the Drive folder listing to the catalog
// before submit, so a blind Master shuffle can never select a file that has no
// certified media_assets row.

type poolListerStub struct {
	files []drive.DriveFileInfo
	err   error
}

func (s poolListerStub) ListFiles(context.Context, string) ([]drive.DriveFileInfo, error) {
	return s.files, s.err
}

type poolRegistryStub struct {
	saved map[string]*asset.Asset
}

func (s poolRegistryStub) ResolveByDriveFileID(context.Context, string) ([]*asset.Asset, error) {
	return nil, nil
}

func (s poolRegistryStub) ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error) {
	return nil, nil
}

func (s poolRegistryStub) ResolveByDriveFileIDs(_ context.Context, ids []string) ([]*asset.Asset, error) {
	out := make([]*asset.Asset, 0, len(ids))
	for _, id := range ids {
		if saved := s.saved[id]; saved != nil {
			out = append(out, saved)
		}
	}
	return out, nil
}

func certifiedStockAsset(driveID string) *asset.Asset {
	saved := &asset.Asset{
		ID:             "asset-" + driveID,
		Name:           driveID + ".mp4",
		Duration:       5 * time.Second,
		LifecycleState: asset.StateActive,
	}
	saved.SetDriveFileID(driveID)
	saved.SetContentHash(strings.Repeat("a", 64))
	return saved
}

func TestScriptStockFoldersGateCertifiesEveryVideoFile(t *testing.T) {
	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{
			{ID: "drive-1", Name: "one.mp4", MimeType: "video/mp4"},
			{ID: "drive-2", Name: "two.mov"},
			{ID: "subfolder", Name: "archive", MimeType: "application/vnd.google-apps.folder"},
			{ID: "notes", Name: "notes.txt", MimeType: "text/plain"},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"drive-1": certifiedStockAsset("drive-1"),
			"drive-2": certifiedStockAsset("drive-2"),
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	if fact.DriveFiles != 2 || fact.Certified != 2 || len(fact.Unindexed) != 0 {
		t.Fatalf("pool fact = %+v, want 2/2 certified", fact)
	}
}

func TestScriptStockFoldersGateNamesEveryUnindexedVideoFile(t *testing.T) {
	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{
			{ID: "drive-1", Name: "one.mp4", MimeType: "video/mp4"},
			{ID: "raw-archive", Name: "yUlPGkr8NiE_main_02_part01.mp4", MimeType: "video/mp4"},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"drive-1": certifiedStockAsset("drive-1"),
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	if fact.DriveFiles != 2 || fact.Certified != 1 || len(fact.Unindexed) != 1 {
		t.Fatalf("pool fact = %+v, want 1 certified and 1 unindexed", fact)
	}
	if got := fact.Unindexed[0]; !strings.Contains(got, "raw-archive") || !strings.Contains(got, "yUlPGkr8NiE") {
		t.Fatalf("unindexed entry = %q, want name and Drive id", got)
	}
}

func TestScriptStockFoldersGateRejectsUncertifiedCatalogRows(t *testing.T) {
	noHash := certifiedStockAsset("no-hash")
	noHash.SetContentHash("")
	nonCanonical := certifiedStockAsset("bad-codec")
	nonCanonical.SetMetadataString("video_extradata_sha256", "fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d")
	notActive := certifiedStockAsset("staging")
	notActive.LifecycleState = asset.StateProcessing
	noDuration := certifiedStockAsset("no-duration")
	noDuration.Duration = 0
	canonical := certifiedStockAsset("canonical")
	canonical.SetMetadataString("video_extradata_sha256", kernelmedia.CanonicalVideoExtradataSHA256)

	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{
			{ID: "no-hash", Name: "a.mp4", MimeType: "video/mp4"},
			{ID: "bad-codec", Name: "b.mp4", MimeType: "video/mp4"},
			{ID: "staging", Name: "c.mp4", MimeType: "video/mp4"},
			{ID: "no-duration", Name: "d.mp4", MimeType: "video/mp4"},
			{ID: "canonical", Name: "e.mp4", MimeType: "video/mp4"},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"no-hash": noHash, "bad-codec": nonCanonical, "staging": notActive,
			"no-duration": noDuration, "canonical": canonical,
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	if fact.Certified != 1 || len(fact.Unindexed) != 4 {
		t.Fatalf("pool fact = %+v, want only the canonical row certified", fact)
	}
}

func TestScriptStockFoldersGateDegradesWithoutDriveOrBatchRegistry(t *testing.T) {
	if _, found, _ := (scriptStockFoldersGate{registry: poolRegistryStub{}}).PreflightStockPool(context.Background(), "folder-1"); found {
		t.Fatal("gate without a Drive lister reported a verdict")
	}
	if _, found, _ := (scriptStockFoldersGate{lister: poolListerStub{}}).PreflightStockPool(context.Background(), "folder-1"); found {
		t.Fatal("gate without a registry reported a verdict")
	}
	// A registry that only offers the single-file lookup must degrade, not fail.
	gate := scriptStockFoldersGate{lister: poolListerStub{files: []drive.DriveFileInfo{{ID: "x", MimeType: "video/mp4"}}}, registry: stockRegistryStub{}}
	if _, found, err := gate.PreflightStockPool(context.Background(), "folder-1"); found || err != nil {
		t.Fatalf("single-file registry = found %v, err %v; want unverified", found, err)
	}
}

// Ticket 03: a pool can reach subfolders, so the gate validates the whole
// subtree. A nested unindexed file must be named exactly like a root-level one.
type poolRecursiveListerStub struct {
	trees map[string][]drive.DriveFileInfo
	err   error
}

func (s poolRecursiveListerStub) ListFiles(context.Context, string) ([]drive.DriveFileInfo, error) {
	return nil, errors.New("single-level listing must not be used when recursion is available")
}

func (s poolRecursiveListerStub) ListFilesRecursive(_ context.Context, parentID string) ([]drive.DriveFileInfo, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.trees[parentID], nil
}

func TestScriptStockFoldersGateWalksSubfolders(t *testing.T) {
	gate := scriptStockFoldersGate{
		// The recursive listing flattens the subtree: both the root file and
		// the nested one arrive here, which is what the Master can expand.
		lister: poolRecursiveListerStub{trees: map[string][]drive.DriveFileInfo{
			"folder-1": {
				{ID: "drive-1", Name: "one.mp4", MimeType: "video/mp4"},
				{ID: "drive-2", Name: "archivio.mp4", MimeType: "video/mp4"},
			},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"drive-1": certifiedStockAsset("drive-1"),
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	if fact.DriveFiles != 2 || fact.Certified != 1 || len(fact.Unindexed) != 1 {
		t.Fatalf("pool fact = %+v, want the nested file validated too", fact)
	}
	if got := fact.Unindexed[0]; !strings.Contains(got, "drive-2") || !strings.Contains(got, "archivio.mp4") {
		t.Fatalf("unindexed entry = %q, want name and Drive id", got)
	}
}

func TestScriptStockFoldersGateReportsDriveFailure(t *testing.T) {
	gate := scriptStockFoldersGate{
		lister:   poolListerStub{err: errors.New("drive timeout")},
		registry: poolRegistryStub{},
	}
	if _, found, err := gate.PreflightStockPool(context.Background(), "folder-1"); found || err == nil || !strings.Contains(err.Error(), "drive timeout") {
		t.Fatalf("drive failure = found %v, err %v", found, err)
	}
}
