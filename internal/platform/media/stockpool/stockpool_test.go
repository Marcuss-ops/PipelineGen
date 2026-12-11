package stockpool

import (
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func canonicalFactsMetadata() map[string]string {
	return assemblyready.VideoFacts{
		Codec: "h264", Profile: "high", Level: 40, HasBFrames: 0,
		Width: 1920, Height: 1080, PixelFormat: "yuv420p",
		FPSNum: 24, FPSDen: 1, SARNum: 1, SARDen: 1,
		TimeBaseNum: 1, TimeBaseDen: kernelmedia.CanonicalVideoTimescale,
		ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709",
		FieldOrder: "progressive", ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames: 48, GOPAligned: true, FirstFrameKeyframe: true, ClosedGOP: true,
		FirstPacketPTSTime: 0, FirstPacketPTSKnown: true,
	}.Metadata()
}

func stockAsset(id, driveID, sha string, ready bool) *asset.Asset {
	metadata := map[string]any{
		"drive_file_id": driveID,
		"content_hash":  sha,
		"size_bytes":    "1234",
	}
	if ready {
		for key, value := range canonicalFactsMetadata() {
			metadata[key] = value
		}
	}
	return &asset.Asset{
		ID:             id,
		LifecycleState: asset.StateActive,
		Duration:       5 * time.Second,
		Metadata:       metadata,
	}
}

func TestSelectCanonicalByDriveIDPrefersCanonicalRow(t *testing.T) {
	const driveID = "drive-1"
	const canonicalSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const staleSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// Canonical row FIRST, stale row LAST: the old last-row-wins map would
	// return the stale SHA.
	rows := []*asset.Asset{
		stockAsset(driveID, driveID, canonicalSHA, true),
		stockAsset("asset-stale", driveID, staleSHA, true),
	}
	resolved := SelectCanonicalByDriveID(rows)
	got, ok := resolved[driveID]
	if !ok || got.Conflict || got.Asset == nil {
		t.Fatalf("resolution = %+v, want a canonical row", got)
	}
	if got.Asset.ID != driveID {
		t.Fatalf("selected asset id = %q, want the canonical ingest row %q", got.Asset.ID, driveID)
	}
	if got.Asset.ContentHash() != canonicalSHA {
		t.Fatalf("selected sha = %q, want %q", got.Asset.ContentHash(), canonicalSHA)
	}
}

func TestSelectCanonicalByDriveIDRefusesConflictingCertifiedRows(t *testing.T) {
	const driveID = "drive-2"
	rows := []*asset.Asset{
		stockAsset("asset-a", driveID, strings.Repeat("a", 64), true),
		stockAsset("asset-b", driveID, strings.Repeat("b", 64), true),
	}
	got := SelectCanonicalByDriveID(rows)[driveID]
	if !got.Conflict || got.Asset != nil {
		t.Fatalf("resolution = %+v, want Conflict with no chosen asset", got)
	}
}

func TestVerdictRejectsUnmeasuredRow(t *testing.T) {
	row := stockAsset("asset-1", "drive-3", strings.Repeat("c", 64), false)
	if reason := Verdict(row); !strings.Contains(reason, "profilo video non misurato") {
		t.Fatalf("verdict = %q, want the re-index remedy", reason)
	}
}
