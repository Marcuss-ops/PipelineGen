package animreg

import "testing"

func TestQuarantinedMotionsAreNotAutomaticallySelectable(t *testing.T) {
	registry := Canonical()
	for _, motion := range []string{"image_border_draw_in", "image_corner_bloom", "image_neon_trace"} {
		if VulkanSupported(motion) {
			t.Fatalf("%s is quarantined but reported supported", motion)
		}
		if registry.AutomaticallySelectable(motion) {
			t.Fatalf("%s is automatically selectable despite the Vulkan quarantine", motion)
		}
	}
}

func TestFilterVulkanSupportedKeepsOrderAndReasons(t *testing.T) {
	kept, excluded := FilterVulkanSupported([]string{"image_focus_push", "image_corner_bloom", "apple_phrase_v2"})
	if len(kept) != 2 || kept[0] != "image_focus_push" || kept[1] != "apple_phrase_v2" {
		t.Fatalf("kept = %v", kept)
	}
	if excluded["image_corner_bloom"] == "" {
		t.Fatalf("missing exclusion reason: %v", excluded)
	}
}
