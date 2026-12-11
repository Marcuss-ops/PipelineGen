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
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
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

// certifiedStockAsset builds a row exactly as index-drive-clip writes it: a
// measured, canonical video profile plus the delivery facts the handoff needs.
func certifiedStockAsset(driveID string) *asset.Asset {
	saved := &asset.Asset{
		ID:             "asset-" + driveID,
		Name:           driveID + ".mp4",
		Duration:       5 * time.Second,
		LifecycleState: asset.StateActive,
	}
	saved.SetDriveFileID(driveID)
	saved.SetContentHash(strings.Repeat("a", 64))
	facts := assemblyready.VideoFacts{
		Codec:       "h264",
		Profile:     "high",
		Level:       40,
		HasBFrames:  0,
		Width:       1920,
		Height:      1080,
		PixelFormat: "yuv420p",
		FPSNum:      24,
		FPSDen:      1,
		// Pixel-geometry, timing and VUI facts are part of the certified
		// identity: a row without them is UNKNOWN, not canonical.
		SARNum:             1,
		SARDen:             1,
		TimeBaseNum:        1,
		TimeBaseDen:        kernelmedia.CanonicalVideoTimescale,
		ColorRange:         kernelmedia.CanonicalVideoColorRange,
		ColorSpace:         kernelmedia.CanonicalVideoColorSpace,
		ColorTransfer:      kernelmedia.CanonicalVideoColorTransfer,
		ColorPrimaries:     kernelmedia.CanonicalVideoColorPrimaries,
		FieldOrder:         "progressive",
		ExtradataSHA256:    kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames:          48,
		GOPAligned:         true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		// The start timestamp is part of the certified identity: a row whose
		// probe never measured it is not assembly-ready.
		FirstPacketPTSKnown: true,
	}
	for key, value := range facts.Metadata() {
		saved.SetMetadataString(key, value)
	}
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
	foreignAVCC := certifiedStockAsset("bad-codec")
	foreignAVCC.SetMetadataString(assemblyready.MetaVideoExtradataSHA256, "0556bdf2"+strings.Repeat("0", 56))
	// The fixed-GOP NVENC record is the second certified lane: the pool gate
	// must count it as certified, not as a codec defect.
	nvenc := certifiedStockAsset("nvenc")
	nvenc.SetMetadataString(assemblyready.MetaVideoExtradataSHA256, kernelmedia.NVENCVideoExtradataSHA256)
	notActive := certifiedStockAsset("staging")
	notActive.LifecycleState = asset.StateProcessing
	noDuration := certifiedStockAsset("no-duration")
	noDuration.Duration = 0
	canonical := certifiedStockAsset("canonical")

	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{
			{ID: "no-hash", Name: "a.mp4", MimeType: "video/mp4"},
			{ID: "bad-codec", Name: "b.mp4", MimeType: "video/mp4"},
			{ID: "staging", Name: "c.mp4", MimeType: "video/mp4"},
			{ID: "no-duration", Name: "d.mp4", MimeType: "video/mp4"},
			{ID: "canonical", Name: "e.mp4", MimeType: "video/mp4"},
			{ID: "nvenc", Name: "f.mp4", MimeType: "video/mp4"},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"no-hash": noHash, "bad-codec": foreignAVCC, "staging": notActive,
			"no-duration": noDuration, "canonical": canonical, "nvenc": nvenc,
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	// A row that exists but cannot be certified is NOT "unindexed": the
	// operator must see the actual defect, not a missing-row verdict.
	if fact.Certified != 2 || len(fact.Unindexed) != 0 || len(fact.NotAssemblyReady) != 4 {
		t.Fatalf("pool fact = %+v, want 2 certified (canonical + NVENC) and 4 non-assembly-ready", fact)
	}
	joined := strings.Join(fact.NotAssemblyReady, " | ")
	for _, want := range []string{"sha256 del contenuto non registrato", "extradata=0556bdf20000…", "asset non attivo", "durata non registrata"} {
		if !strings.Contains(joined, want) {
			t.Errorf("verdict %q missing %q", joined, want)
		}
	}
}

// Ticket 20: the exact library that killed run r3. Every row exists, so the
// pre-2026-12-06 gate (which only asked "is there a row with a hash?") said ok;
// the worker then refused the first file in PUBLISHING_DOCUMENTS with
// level=41, b_frames=2, non-canonical avcC. The gate must now name all three.
func TestScriptStockFoldersGateRejectsNonAssemblyReadyProfile(t *testing.T) {
	level41 := certifiedStockAsset("level-41")
	level41.SetMetadataString(assemblyready.MetaVideoLevel, "4.1")
	bFrames := certifiedStockAsset("b-frames")
	bFrames.SetMetadataString(assemblyready.MetaVideoBFrames, "2")
	wrongAvcc := certifiedStockAsset("wrong-avcc")
	wrongAvcc.SetMetadataString(assemblyready.MetaVideoExtradataSHA256, "0556bdf2"+strings.Repeat("0", 56))
	legacy := certifiedStockAsset("legacy-row")
	legacy.SetMetadataString(assemblyready.MetaVideoProbe, "") // indexed before the audit

	gate := scriptStockFoldersGate{
		lister: poolListerStub{files: []drive.DriveFileInfo{
			{ID: "level-41", Name: "a.mp4", MimeType: "video/mp4"},
			{ID: "b-frames", Name: "b.mp4", MimeType: "video/mp4"},
			{ID: "wrong-avcc", Name: "c.mp4", MimeType: "video/mp4"},
			{ID: "legacy-row", Name: "d.mp4", MimeType: "video/mp4"},
		}},
		registry: poolRegistryStub{saved: map[string]*asset.Asset{
			"level-41": level41, "b-frames": bFrames, "wrong-avcc": wrongAvcc, "legacy-row": legacy,
		}},
	}
	fact, found, err := gate.PreflightStockPool(context.Background(), "folder-1")
	if err != nil || !found {
		t.Fatalf("PreflightStockPool = found %v, err %v", found, err)
	}
	if fact.Certified != 0 || len(fact.NotAssemblyReady) != 4 {
		t.Fatalf("pool fact = %+v, want 4 non-assembly-ready and 0 certified", fact)
	}
	joined := strings.Join(fact.NotAssemblyReady, " | ")
	for _, want := range []string{
		"level=4.1 (atteso 4.0)",
		"b_frames=2 (atteso 0)",
		"extradata=0556bdf20000…",
		"profilo video non misurato",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("verdict %q missing %q", joined, want)
		}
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
