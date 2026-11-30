package drive

import "testing"

func TestClipDrivePatchesAcceptsExternalManifestAssetIDs(t *testing.T) {
	patches, _, err := clipDrivePatches(clipDriveManifest{Assets: []clipDriveManifestAsset{{
		AssetID: "7BVZlFKYz3k_main_03_part02", DriveFileID: "drive-file",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(patches) != 1 || patches[0].AssetID != "7BVZlFKYz3k_main_03_part02" {
		t.Fatalf("patches = %+v", patches)
	}
}
