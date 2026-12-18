package localization

import (
	"fmt"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// render_variant.go owns the byte-variant contract of a localized render
// (ticket 16 + 18). A LocalizedClipPlan fingerprints the scene identity
// (source, window, style, ASS); the required avcC and copy certificate identify
// WHICH byte variant of that scene an episode may use. The renderer validates
// fresh results before accepting them and the reuse seam validates cached rows
// before serving them, so an incompatible artifact can never enter a timeline.

// expectedVideoProfileID is the renderer profile a plan's bytes must certify.
// Empty means the plan does not pin a renderer-side profile id (legacy local
// lane); only the avcC requirement and the copy certificate apply then.
func expectedVideoProfileID(plan LocalizedClipPlan) string {
	if plan.VideoOnly {
		return kernelmedia.OverlayVideoOnlyProfileID
	}
	return ""
}

// requiredFrameCount is the minimum frame count a byte variant must contain for
// the plan's render window at the certified assembly cadence.
func requiredFrameCount(plan LocalizedClipPlan) int64 {
	if plan.DurationMS <= 0 {
		return 0
	}
	fps := kernelmedia.DefaultAssemblyMediaContract().FPS
	if fps.Num <= 0 || fps.Den <= 0 {
		return 0
	}
	num := plan.DurationMS * int64(fps.Num)
	den := int64(1000) * int64(fps.Den)
	if num <= 0 || den <= 0 {
		return 0
	}
	return (num + den - 1) / den
}

func normalizeRequiredExtradata(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) != 64 {
		return ""
	}
	return value
}

// variantRequirementActive reports whether the plan pins facts beyond the
// scene identity: a required avcC or the video-only assembly profile.
func variantRequirementActive(plan LocalizedClipPlan) bool {
	return normalizeRequiredExtradata(plan.RequiredExtradataSHA256) != "" || plan.VideoOnly
}

// renderFactsSatisfyVariant checks the renderer's fresh certificate against the
// plan's required byte variant. Fail-closed: the message names the required and
// measured identities so the operator can route the render to the right lane.
func renderFactsSatisfyVariant(plan LocalizedClipPlan, facts RenderFacts) error {
	required := normalizeRequiredExtradata(plan.RequiredExtradataSHA256)
	if !variantRequirementActive(plan) {
		return nil
	}
	if expected := expectedVideoProfileID(plan); expected != "" &&
		!strings.EqualFold(strings.TrimSpace(facts.ProfileID), expected) {
		return fmt.Errorf("localized render variant mismatch: profile_id %q, want %q", facts.ProfileID, expected)
	}
	extradata := normalizeRequiredExtradata(facts.ExtradataSHA256)
	if required != "" && extradata != required {
		return fmt.Errorf("localized render variant mismatch: avcC %q, want required %q", facts.ExtradataSHA256, required)
	}
	if extradata == "" {
		return fmt.Errorf("localized render variant missing certificate: extradata_sha256 is empty")
	}
	if !facts.CopyEligible || !facts.ClosedGOP || !facts.FirstFrameKeyframe {
		return fmt.Errorf("localized render variant not copy-eligible: copy=%t closed_gop=%t first_keyframe=%t",
			facts.CopyEligible, facts.ClosedGOP, facts.FirstFrameKeyframe)
	}
	if facts.FrameCount <= 0 {
		return fmt.Errorf("localized render variant has no certified frame count")
	}
	if want := requiredFrameCount(plan); want > 0 && facts.FrameCount < want {
		return fmt.Errorf("localized render variant covers %d frames, want at least %d", facts.FrameCount, want)
	}
	return nil
}

// cachedVariantMissReason returns "" when a reuse row certifies the plan's byte
// variant, otherwise the metric reason it must be treated as a MISS. A legacy
// row without a certificate is never promoted blindly: the renderer regenerates
// that single variant when it cannot prove the bytes (ticket 18).
func cachedVariantMissReason(plan LocalizedClipPlan, cached *ReusedRenderArtifact) string {
	if cached == nil || !variantRequirementActive(plan) {
		return ""
	}
	if expected := expectedVideoProfileID(plan); expected != "" &&
		!strings.EqualFold(strings.TrimSpace(cached.ProfileID), expected) {
		return "variant_profile_mismatch"
	}
	extradata := normalizeRequiredExtradata(cached.ExtradataSHA256)
	if extradata == "" || cached.FrameCount <= 0 || !cached.CopyEligible || !cached.ClosedGOP || !cached.FirstFrameKeyframe {
		return "missing_certificate"
	}
	if required := normalizeRequiredExtradata(plan.RequiredExtradataSHA256); required != "" && extradata != required {
		return "variant_mismatch"
	}
	if want := requiredFrameCount(plan); want > 0 && cached.FrameCount < want {
		return "variant_short_window"
	}
	return ""
}
