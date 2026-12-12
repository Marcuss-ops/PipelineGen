package scriptgeneration

import (
	"encoding/json"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestDriveRootOnlySuppressesAutomaticSubfolder(t *testing.T) {
	const raw = `{"version":3,"items":[{"title":"Belén","language":"it","source":{"type":"text","topic":"storia"},"output":{"render":{"enabled":true,"drive_folder_id":"root-folder","drive_root_only":true}}}]}`
	var envelope scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatal(err)
	}
	req, err := BuildGenerateRequest(&envelope, "belen-root-only")
	if err != nil {
		t.Fatal(err)
	}
	if !req.Render.DriveRootOnly || req.Render.DriveSubfolderName != "" {
		t.Fatalf("render folder settings = root_only:%t subfolder:%q", req.Render.DriveRootOnly, req.Render.DriveSubfolderName)
	}
	applyDefaultSceneRenderSubfolder(&req)
	if req.Render.DriveSubfolderName != "" {
		t.Fatalf("runner added automatic subfolder %q", req.Render.DriveSubfolderName)
	}
}
