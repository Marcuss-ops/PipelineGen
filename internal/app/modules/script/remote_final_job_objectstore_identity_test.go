package script

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

func catalogAsset(id, driveFileID, sha string, size int) *asset.Asset {
	a := &asset.Asset{ID: id, Name: id}
	a.SetDriveFileID(driveFileID)
	a.SetContentHash(sha)
	a.SetMetadataInt("size_bytes", size)
	return a
}

func TestSelectDriveAssetIdentityPrefersCanonicalRow(t *testing.T) {
	canonicalSHA := strings.Repeat("a", 64)
	staleSHA := strings.Repeat("b", 64)
	canonical := catalogAsset("drive-1", "drive-1", canonicalSHA, 10)
	stale := catalogAsset("internal-legacy", "drive-1", staleSHA, 20)

	got, err := selectDriveAssetIdentity("drive-1", []*asset.Asset{canonical, stale})
	if err != nil {
		t.Fatalf("canonical row must win without an ambiguity error: %v", err)
	}
	if got != canonical {
		t.Fatalf("selected %q, want the canonical ingest row", got.ID)
	}
}

func TestSelectDriveAssetIdentityAcceptsAgreeingLegacyRows(t *testing.T) {
	sha := strings.Repeat("c", 64)
	first := catalogAsset("legacy-a", "drive-1", sha, 42)
	second := catalogAsset("legacy-b", "drive-1", sha, 42)

	got, err := selectDriveAssetIdentity("drive-1", []*asset.Asset{first, second})
	if err != nil {
		t.Fatalf("identical content identities are not an ambiguity: %v", err)
	}
	if got != first {
		t.Fatalf("selected %q, want the first (newest) row", got.ID)
	}
}

func TestSelectDriveAssetIdentityRefusesConflictingLegacyRows(t *testing.T) {
	firstSHA := strings.Repeat("d", 64)
	secondSHA := strings.Repeat("e", 64)
	first := catalogAsset("legacy-a", "drive-1", firstSHA, 10)
	second := catalogAsset("legacy-b", "drive-1", secondSHA, 20)

	_, err := selectDriveAssetIdentity("drive-1", []*asset.Asset{first, second})
	if err == nil {
		t.Fatal("two different live identities for one Drive locator must fail closed")
	}
	for _, want := range []string{"conflicting catalog identities", firstSHA, secondSHA, "size 10", "size 20"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not name %q", err.Error(), want)
		}
	}
}

func TestSelectDriveAssetIdentityEmpty(t *testing.T) {
	got, err := selectDriveAssetIdentity("drive-1", nil)
	if err != nil || got != nil {
		t.Fatalf("empty resolution = (%v, %v), want (nil, nil)", got, err)
	}
}
