package overlays

import "testing"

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
	if len(automatic) != len(certified)-1 {
		t.Fatalf("automatic pool = %d motions, certified = %d: exactly one quarantine is expected", len(automatic), len(certified))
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
