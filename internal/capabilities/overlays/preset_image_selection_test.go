package overlays

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/animreg"
)

// image_neon_trace ends in VK_ERROR_DEVICE_LOST at frame 2 on the Vulkan
// daemon, which fails the whole render job. Until the GPU path is certified it
// must not be reachable by a generated plan, but an explicit ChannelProfile
// override has to keep working (same contract as the date-motion exclusions).
func TestImageNeonTraceIsQuarantinedFromAutomaticImagePools(t *testing.T) {
	const id = "image_neon_trace"

	if !AnimationRendererSupported(id) {
		t.Fatalf("%s must stay renderer-supported: quarantine is automatic-only, not a retirement", id)
	}
	if !AnimationSelectable(id, "image.recipe") {
		t.Fatalf("%s must stay explicitly selectable for channel overrides and saved plans", id)
	}
	if AnimationAutomaticallySelectable(id) {
		t.Fatalf("%s is quarantined and must not be automatically selectable", id)
	}

	certified := CertifiedSingleImageMotions()
	if !containsMotionID(certified, id) {
		t.Fatalf("certified inventory lost %s; explicit overrides would be rejected by channel profile validation", id)
	}

	automatic := AutomaticSingleImageMotions()
	if containsMotionID(automatic, id) {
		t.Fatalf("automatic pool still contains the quarantined motion %s", id)
	}
	// The only motions the automatic pool may lose are the Vulkan quarantines
	// declared in animreg. Pinning the count alone (or hardcoding "one") hides
	// both a new quarantine and an inventory entry that vanished for another
	// reason, so the expectation is derived from the quarantine table.
	wantAutomatic := 0
	for _, motionID := range certified {
		if _, quarantined := animreg.VulkanMotionQuarantine[motionID]; !quarantined {
			wantAutomatic++
		}
	}
	if len(automatic) != wantAutomatic {
		t.Fatalf("automatic pool = %d motions, want %d (certified %d minus %d Vulkan quarantines)",
			len(automatic), wantAutomatic, len(certified), len(certified)-wantAutomatic)
	}
	for motionID := range animreg.VulkanMotionQuarantine {
		if containsMotionID(certified, motionID) && containsMotionID(automatic, motionID) {
			t.Fatalf("%s is Vulkan-quarantined but still reachable by an automatic plan", motionID)
		}
	}
}

func containsMotionID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
