package animreg

import "testing"

func TestQuarantinedMotionsAreNotAutomaticallySelectable(t *testing.T) {
	registry := Canonical()
	for _, motion := range []string{
		"image_border_draw_in", "image_fade_reveal", "image_corner_bloom", "image_neon_trace",
		"text_3d_camera_push", "text_3d_double_axis_reveal", "text_3d_orbit_lock",
		"text_3d_perspective_drop", "text_3d_pitch_lift", "text_3d_roll_depth",
		"text_3d_tilt_rise", "text_3d_word_cascade", "text_3d_yaw_flip_in",
		"text_3d_yaw_sweep", "typewriter3d_iso_slide_long",
	} {
		if reason, unsupported := VulkanUnsupported(motion); !unsupported {
			t.Fatalf("%s is quarantined but reported supported (reason=%q)", motion, reason)
		}
		if registry.AutomaticallySelectable(motion) {
			t.Fatalf("%s is automatically selectable despite the Vulkan quarantine", motion)
		}
	}
}

func TestFilterVulkanSupportedKeepsOrderAndReasons(t *testing.T) {
	kept, excluded := FilterVulkanSupported([]string{"image_focus_push", "image_corner_bloom", "typewriter3d_iso_slide_long", "apple_phrase_v2"})
	if len(kept) != 2 || kept[0] != "image_focus_push" || kept[1] != "apple_phrase_v2" {
		t.Fatalf("kept = %v", kept)
	}
	if excluded["image_corner_bloom"] == "" || excluded["typewriter3d_iso_slide_long"] == "" {
		t.Fatalf("missing exclusion reason: %v", excluded)
	}
}

func TestBrushStrokeMotionsAreQuarantinedFromVulkanAutomaticSelection(t *testing.T) {
	for _, motion := range []string{"brush_signature_sweep", "brush_chalk_reveal"} {
		if reason, unsupported := VulkanUnsupported(motion); !unsupported || reason != "shape_repeater_0" {
			t.Fatalf("%s quarantine = (%q, %t), want (shape_repeater_0, true)", motion, reason, unsupported)
		}
		if canonicalAnimationRegistry.AutomaticallySelectable(motion) {
			t.Fatalf("%s remains automatically selectable on Vulkan", motion)
		}
	}
}
