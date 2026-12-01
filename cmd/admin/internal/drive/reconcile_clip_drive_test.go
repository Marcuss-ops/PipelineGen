package drive

import (
	"encoding/json"
	"testing"
)

func TestClipDrivePatchesAcceptsExternalManifestAssetIDs(t *testing.T) {
	var manifest clipDriveManifest
	if err := json.Unmarshal([]byte(`{"assets":[{"asset_id":"7BVZlFKYz3k_main_03_part02","drive_file_id":"drive-file","drive_link":"https://drive.google.com/custom"}]}`), &manifest); err != nil {
		t.Fatal(err)
	}
	patches, _, err := clipDrivePatches(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(patches) != 1 || patches[0].AssetID != "7BVZlFKYz3k_main_03_part02" || patches[0].DriveFileID != "drive-file" || patches[0].DriveLink != "https://drive.google.com/custom" {
		t.Fatalf("patches = %+v", patches)
	}
}
