package scriptpreflight

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/operator"
	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

type preflightInventoryStub struct {
	inspection *operator.AssetInspection
}

func (s preflightInventoryStub) List(context.Context, operator.AssetInventoryQuery) (operator.AssetInventoryPage, error) {
	return operator.AssetInventoryPage{}, nil
}

func (s preflightInventoryStub) Get(context.Context, string) (*operator.AssetInspection, error) {
	return s.inspection, nil
}

func (s preflightInventoryStub) Facets(context.Context) (*operator.AssetInventoryFacets, error) {
	return &operator.AssetInventoryFacets{}, nil
}

func TestScriptAssetPreflightGateDerivesDriveLinkFromFileID(t *testing.T) {
	gate := scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-1", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 14000, HasDriveFile: true},
		Metadata:           map[string]any{"drive_file_id": "drive-file-123"},
	}}}
	fact, found, err := gate.PreflightAssetFacts(context.Background(), "clip-1")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if want := "https://drive.google.com/file/d/drive-file-123/view"; fact.DriveLink != want {
		t.Fatalf("DriveLink = %q, want %q", fact.DriveLink, want)
	}
}

func TestScriptAssetPreflightGateProjectsCertifiedFrameFacts(t *testing.T) {
	sha := strings.Repeat("a", 64)
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-frame", MediaType: "video", ContentHash: sha, LifecycleState: "ACTIVE", AssetState: "READY"},
		Metadata:           map[string]any{"video_probe": "ffprobe", "video_frame_count": "360", "video_fps": "30000/1001", "video_stream_duration_ms": "12012"},
	}
	gate := scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}
	fact, found, err := gate.PreflightAssetFacts(context.Background(), "clip-frame")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts found=%v err=%v", found, err)
	}
	if fact.FrameCount != 360 || fact.FPSNum != 30000 || fact.FPSDen != 1001 || fact.ContentSHA256 != sha {
		t.Fatalf("projected certificate facts = %+v", fact)
	}
	cert, found, err := gate.FrameCertificate(context.Background(), "clip-frame")
	if err != nil || !found || cert.FrameCount != 360 || cert.FPS != (framegate.FPS{Num: 30000, Den: 1001}) || cert.SHA256 != sha {
		t.Fatalf("FrameCertificate = %+v found=%v err=%v", cert, found, err)
	}
}

func TestScriptAssetPreflightGateProjectsCanonicalLocationsBeforeLegacyMetadata(t *testing.T) {
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-1", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 14_000, HasLocalFile: true, HasDriveFile: true},
		Locations: []*asset.Location{
			{LocationKind: asset.LocationKindLocal, URI: "file://data/media/clips/canonical.mp4", IsPrimary: true},
			{LocationKind: asset.LocationKindDrive, URI: "drive://drive-id", AccessURL: "https://drive.google.com/file/d/canonical/view", ExternalID: "drive-id"},
		},
	}
	fact, found, err := (&scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}).PreflightAssetFacts(context.Background(), "clip-1")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if fact.LocalPath != "data/media/clips/canonical.mp4" || fact.DriveLink != "https://drive.google.com/file/d/canonical/view" {
		t.Fatalf("canonical location projection = local %q drive %q", fact.LocalPath, fact.DriveLink)
	}
}

func TestScriptAssetPreflightGateDerivesDriveLinkFromCanonicalColumn(t *testing.T) {
	// Gratteri r7 false positive: the drive location row exists but carries no
	// web_view_link/external_id, and metadata has no drive_file_id. The
	// canonical media_assets.drive_file_id must still produce a link.
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-1", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 14_000, HasDriveFile: true},
		DriveFileID:        "drive-column-123",
		Locations:          []*asset.Location{{LocationKind: asset.LocationKindDrive, URI: "", ExternalID: ""}},
	}
	fact, found, err := (&scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}).PreflightAssetFacts(context.Background(), "clip-1")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if want := "https://drive.google.com/file/d/drive-column-123/view"; fact.DriveLink != want {
		t.Fatalf("DriveLink = %q, want the canonical-column URL %q", fact.DriveLink, want)
	}
}

func TestScriptAssetPreflightGateDriveLocationProjectsDownloadURL(t *testing.T) {
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-1", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 14_000, HasDriveFile: true},
		Locations:          []*asset.Location{{LocationKind: asset.LocationKindDrive, DownloadURL: "https://drive.example/download/clip-1"}},
	}
	fact, found, err := (&scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}).PreflightAssetFacts(context.Background(), "clip-1")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if want := "https://drive.example/download/clip-1"; fact.DriveLink != want {
		t.Fatalf("DriveLink = %q, want the download URL %q", fact.DriveLink, want)
	}
}

func TestScriptAssetPreflightGateDriveLocationUsesAccessURLWithoutMetadata(t *testing.T) {
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{ID: "clip-1", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 14_000, HasDriveFile: true},
		Locations:          []*asset.Location{{LocationKind: asset.LocationKindDrive, AccessURL: "https://drive.google.com/file/d/drive-only/view"}},
	}
	fact, found, err := (&scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}).PreflightAssetFacts(context.Background(), "clip-1")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if fact.DriveLink != "https://drive.google.com/file/d/drive-only/view" || fact.LocalPath != "" {
		t.Fatalf("drive-only projection = %+v", fact)
	}
}

func TestScriptAssetPreflightGateFallsBackToDriveWhenLocalCacheWasRemoved(t *testing.T) {
	inspection := &operator.AssetInspection{
		AssetInventoryItem: operator.AssetInventoryItem{
			ID: "clip-removed-local", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 14_000, HasDriveFile: true,
		},
		Locations: []*asset.Location{
			{LocationKind: asset.LocationKindLocal, URI: filepath.Join(t.TempDir(), "removed.mp4")},
			{LocationKind: asset.LocationKindDrive, AccessURL: "https://drive.google.com/file/d/drive-copy/view"},
		},
		Metadata: map[string]any{
			"video_probe": "ffprobe", "video_frame_count": "336", "video_fps": "24/1", "video_stream_duration_ms": "14000",
		},
	}
	fact, found, err := (&scriptAssetPreflightGate{reader: preflightInventoryStub{inspection: inspection}}).PreflightAssetFacts(context.Background(), "clip-removed-local")
	if err != nil || !found {
		t.Fatalf("PreflightAssetFacts = found %v, err %v", found, err)
	}
	if fact.DriveLink != "https://drive.google.com/file/d/drive-copy/view" || fact.LocalFileSHA256 != "" {
		t.Fatalf("Drive fallback projection = %+v", fact)
	}
}

type stockRegistryStub struct{ saved *asset.Asset }

func (s stockRegistryStub) ResolveByDriveFileID(context.Context, string) ([]*asset.Asset, error) {
	return []*asset.Asset{s.saved}, nil
}

func (s stockRegistryStub) ResolveByMediaAssetID(context.Context, string) (*asset.Asset, error) {
	return s.saved, nil
}

func TestScriptStockPreflightGateReadsVideoExtradataMetadata(t *testing.T) {
	saved := &asset.Asset{ID: "asset-1", Name: "clip.mp4", Metadata: map[string]any{
		"drive_file_id":          "drive-file-1",
		"video_extradata_sha256": "canonical-avcc",
		"extradata_sha256":       "legacy-avcc",
	}}
	fact, found, err := (scriptStockPreflightGate{registry: stockRegistryStub{saved: saved}}).PreflightStockFacts(
		context.Background(), scriptapi.StockPreflightRef{Kind: scriptapi.StockReferenceKindDriveFile, ID: "drive-file-1"})
	if err != nil || !found {
		t.Fatalf("PreflightStockFacts = found %v, err %v", found, err)
	}
	if fact.ExtradataSHA256 != "canonical-avcc" {
		t.Fatalf("ExtradataSHA256 = %q, want primary video_extradata_sha256 value", fact.ExtradataSHA256)
	}
}
