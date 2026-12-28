package renderqueue

import (
	"strings"
	"testing"
)

func TestValidateOverlayPlanWireRejectsUnsupportedTransitionWithNodeAndKey(t *testing.T) {
	spec := []byte(`{"schema_version":"renderinggen.overlay-plan.v1","width":1280,"height":720,"fps_num":30,"fps_den":1,"items":[{"id":"c01","kind":"important_phrase","style":{"transition_in":{"preset":"fade","duration_ms":250}}}]}`)
	err := ValidateOverlayPlanWire(spec)
	if err == nil {
		t.Fatal("unsupported transition_in accepted")
	}
	for _, want := range []string{"transition_in", "preset", "$.items[0].style.transition_in"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
	valid := []byte(`{"schema_version":"renderinggen.overlay-plan.v1","width":1280,"height":720,"fps_num":30,"fps_den":1,"items":[{"id":"c01","kind":"clip_transition","params":{"transition_type":"flash"}}]}`)
	if err := ValidateOverlayPlanWire(valid); err != nil {
		t.Fatalf("valid clip transition rejected: %v", err)
	}
	badVersion := []byte(`{"schema_version":"other","items":[]}`)
	if err := ValidateOverlayPlanWire(badVersion); err == nil {
		t.Fatal("unsupported schema accepted")
	}
}
