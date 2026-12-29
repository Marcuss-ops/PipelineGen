package animreg

// Vulkan motion certification.
//
// The deployed Vulkan backend lowers some motion graphs to legacy nodes it has
// no native dispatch for (`shape_repeater_0`, `ellipse`). The renderer used to
// discover this at frame 0, after TTS and after the warm GPU session had been
// opened: `UnsupportedCapability` killed the job and burned the session. This
// table is the producer-side certification, kept next to the animation
// registry that owns the motions, so the preflight and the automatic picker
// read one source instead of racing each other with ad-hoc lists.
//
// The real CI certification (`scripts/ci/certify-vulkan-motions.sh`) is the
// producer of this table; until that runner exists in this workspace, the
// table lists the motions already observed failing and treats the rest as
// previously certified. A motion added here is explicit-only until the node is
// implemented or a declared, measured CPU fallback is accepted.

// VulkanMotionQuarantine maps a motion id to the node that makes it fail on
// the deployed Vulkan backend.
var VulkanMotionQuarantine = map[string]string{
	"image_border_draw_in":        "shape_repeater_0",
	"image_fade_reveal":           "shape node shape_type=1 (runtime R83 cold render)",
	"brush_signature_sweep":       "shape_repeater_0",
	"brush_chalk_reveal":          "shape_repeater_0",
	"image_corner_bloom":          "ellipse",
	"image_neon_trace":            "VK_ERROR_DEVICE_LOST at frame 2",
	"entity_yaw_caption":          "legacy entity caption node (non-native on Vulkan)",
	"entity_parallax_caption":     "legacy entity caption node (non-native on Vulkan)",
	"entity_name_underline":       "legacy entity caption node (non-native on Vulkan)",
	"entity_name_pill":            "legacy entity caption node (non-native on Vulkan)",
	"entity_border_then_caption":  "legacy entity caption node (non-native on Vulkan)",
	"entity_glow_focus":           "legacy entity caption node (non-native on Vulkan)",
	"entity_focus_frame":          "legacy entity caption node (non-native on Vulkan)",
	"text_depth_in":               "legacy text node (non-native on Vulkan)",
	"text_3d_camera_push":         "projected RoundedRect node rejected by Vulkan native-only lane (runtime R62, shape_type=2)",
	"text_3d_double_axis_reveal":  "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_orbit_lock":          "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_perspective_drop":    "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_pitch_lift":          "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_roll_depth":          "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_tilt_rise":           "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_word_cascade":        "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_yaw_flip_in":         "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"text_3d_yaw_sweep":           "projected RoundedRect node rejected by Vulkan native-only lane (runtime R64, shape_type=2)",
	"typewriter3d_iso_slide_long": "projected shape node rejected by Vulkan native-only lane (runtime R75, shape_type=1)",
	"text_fade_up":                "legacy text node (non-native on Vulkan)",
	"text_word_stagger":           "legacy text node (non-native on Vulkan)",
	"text_yaw_in":                 "legacy text node (non-native on Vulkan)",
	"trump_entity_text_01":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_02":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_03":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_05":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_06":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_07":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_08":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_11":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_13":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_14":        "legacy entity text node (non-native on Vulkan)",
	"trump_entity_text_15":        "legacy entity text node (non-native on Vulkan)",
}

// VulkanUnsupported reports whether id is quarantined and why.
func VulkanUnsupported(id string) (reason string, unsupported bool) {
	reason, unsupported = VulkanMotionQuarantine[id]
	return reason, unsupported
}

// FilterVulkanSupported removes quarantined motions from a pool and returns
// the reason for each exclusion. Order is preserved; duplicates are kept (the
// caller owns pool semantics).
func FilterVulkanSupported(ids []string) (kept []string, excluded map[string]string) {
	excluded = make(map[string]string)
	for _, id := range ids {
		if reason, unsupported := VulkanUnsupported(id); unsupported {
			excluded[id] = reason
			continue
		}
		kept = append(kept, id)
	}
	return kept, excluded
}
