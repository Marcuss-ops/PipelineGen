package overlays

import (
	"encoding/binary"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// ImagePresetCandidates returns the certified `preset.image` vocabulary the
// seeded entity-image sampler selects from. It travels in the v2 request so the
// Rust planner can promote a card with the same entrance preset the Go sampler
// used to choose, without hardcoding a Chronon-owned id.
func ImagePresetCandidates() []string {
	return append([]string(nil), imagePresetCandidates...)
}

// CertifiedSingleImageMotions returns the complete certified single-image
// catalog, including the recipe families whose recipe lowers on one image.
// Multi-image stacks stay in the group lane and are not part of this pool.
//
// This is the inventory, not the automatic pool: it is also the allowlist for
// explicit ChannelProfile overrides, so a motion quarantined from automatic
// selection must still appear here.
func CertifiedSingleImageMotions() []string {
	return uniqueMotionPool(append(append([]string(nil), renderSafeImageMotions...), imageRecipeMotionCandidates...))
}

// AutomaticSingleImageMotions is the subset of the certified inventory that a
// planner may choose from by itself. Motions retired from the automatic picker
// (see animreg.retiredAutomaticMotions) are removed here and not from
// CertifiedSingleImageMotions, so an explicit override still renders while no
// generated plan picks a motion that is not render-safe on the live compositor.
func AutomaticSingleImageMotions() []string {
	certified := CertifiedSingleImageMotions()
	out := make([]string, 0, len(certified))
	for _, id := range certified {
		if AnimationAutomaticallySelectable(id) {
			out = append(out, id)
		}
	}
	return out
}

// ImageMotionOffsetForSeed returns a stable pool rotation for one immutable
// plan identity. Each newly assigned plan ID varies the rotation; replaying the
// same plan identity produces the same offset, as required for retries.
func ImageMotionOffsetForSeed(seed string) int {
	span := max(len(generatedEntityImageMotionCandidates), len(generatedEntityCaptionMotionCandidates), len(centeredImageMotionCandidates))
	if span == 0 {
		return 0
	}
	sum := digest.SHA256Sum([]byte("image-motion-offset\x00" + seed))
	return int(binary.BigEndian.Uint64(sum[:8]) % uint64(span))
}

// CertifiedEntityImageMotions returns the complete certified image-motion
// pool used by GENERATED entity-image overlays. Callers
// receive a copy.
func CertifiedEntityImageMotions() []string {
	return append([]string(nil), generatedEntityImageMotionCandidates...)
}

// CertifiedEntityCaptionMotions returns the complete certified caption-motion
// pool used by GENERATED entity-image overlays when a caption is attached.
// Callers receive a copy.
func CertifiedEntityCaptionMotions() []string {
	return append([]string(nil), generatedEntityCaptionMotionCandidates...)
}
