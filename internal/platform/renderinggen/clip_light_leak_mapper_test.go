package renderinggen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
)

// TestMapClipPlanToOverlayPlan_EmitsAssetlessClipTailLeak pins the clip-tail
// light leak wire item: an asset-less light_leak item whose window ends on the
// clip's last frame and whose motion is the one the payload selected.
func TestMapClipPlanToOverlayPlan_EmitsAssetlessClipTailLeak(t *testing.T) {
	sourceBytes := []byte("light leak mapper source")
	plan := cliprender.ClipRenderPlanV1{
		Version:    cliprender.PlanVersion,
		RunID:      "clip-leak-1",
		DurationMS: 10_000,
		Source: cliprender.PlanSource{
			AssetID: "source-asset-leak",
			Path:    "/tmp/source.mp4",
			SHA256:  fmt.Sprintf("%x", sha256.Sum256(sourceBytes)),
		},
		Output: cliprender.PlanOutput{
			ContractID: "VELOX_ASSEMBLY_READY_V1", Container: "mp4", VideoCodec: "h264",
			PixelFormat: "yuv420p", Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		},
		Audio:      cliprender.PlanAudio{Mode: cliprender.AudioModeCopyIfCompatible, Codec: "aac", SampleRate: 48000, Channels: 2},
		OutputPath: "/tmp/out.mp4",
		LightLeak:  &cliprender.PlanLightLeak{MotionID: "lightleak_film_burn", StartMS: 9_100, EndMS: 10_000},
	}
	if err := plan.Seal(); err != nil {
		t.Fatalf("seal: %v", err)
	}
	raw, err := MapClipPlanToOverlayPlan(plan)
	if err != nil {
		t.Fatalf("map: %v", err)
	}
	var doc struct {
		DurationMS int64         `json:"duration_ms"`
		Items      []overlayItem `json:"items"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if doc.DurationMS != 10_000 {
		t.Fatalf("duration_ms = %d", doc.DurationMS)
	}
	if len(doc.Items) != 1 {
		t.Fatalf("items = %d, want the light leak item", len(doc.Items))
	}
	item := doc.Items[0]
	if item.Kind != SemanticKindLightLeak || item.TemplateID != SemanticTemplateLightLeak {
		t.Fatalf("kind/template = %q/%q", item.Kind, item.TemplateID)
	}
	if item.MotionID != "lightleak_film_burn" {
		t.Fatalf("motion = %q", item.MotionID)
	}
	if item.StartMS != 9_100 || item.EndMS != 10_000 {
		t.Fatalf("window = [%d,%d), want [9100,10000)", item.StartMS, item.EndMS)
	}
	if len(item.Assets) != 0 {
		t.Fatalf("asset_refs = %+v, want none for an asset-less leak", item.Assets)
	}
}
