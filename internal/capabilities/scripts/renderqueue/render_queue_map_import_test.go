package renderqueue

import (
	"bytes"
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func TestValidateDynamicMapImportWireAcceptsImportContract(t *testing.T) {
	plan := capmodel.OverlayPlan{
		PlanID: "plan-1", VideoID: "video-1", Width: 1280, Height: 720,
		FPSNum: 30, FPSDen: 1,
		Items: []capmodel.OverlayItem{{ID: "map-1", Map: &capmodel.MapOverlay{}}},
	}
	raw, err := marshalDynamicMapImport(plan, strings.Repeat("a", 64), 1024, 30, 1_000_000, []byte(`{"schema":"chronon.dynamic-map-telemetry.v1"}`))
	if err != nil {
		t.Fatalf("marshal import: %v", err)
	}
	if err := validateDynamicMapImportWire(raw); err != nil {
		t.Fatalf("valid overlay.import wire rejected: %v", err)
	}
}

func TestValidateDynamicMapImportWireRejectsOverlayPlanAndUnknownFields(t *testing.T) {
	if err := validateDynamicMapImportWire([]byte(`{"schema_version":"renderinggen.overlay-plan.v1"}`)); err == nil {
		t.Fatal("semantic overlay plan must not be accepted as an overlay.import payload")
	}
	valid := []byte(`{"schema_version":"renderinggen.overlay-import.v1","producer":"pipelinegen-map-v2","plan_id":"p","video_id":"v","item_ids":["m"],"source_sha256":"` + strings.Repeat("a", 64) + `","source_size_bytes":1,"width":1280,"height":720,"fps_num":30,"fps_den":1,"duration_us":1000000,"frame_count":30,"producer_telemetry":{},"unexpected":true}`)
	if err := validateDynamicMapImportWire(valid); err == nil {
		t.Fatal("unknown overlay.import field must be rejected")
	}
	if err := validateDynamicMapImportWire(bytes.TrimSpace([]byte("  "))); err == nil {
		t.Fatal("empty overlay.import wire must be rejected")
	}
}
