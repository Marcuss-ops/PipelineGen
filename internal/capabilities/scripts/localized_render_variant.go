package scriptgeneration

// localized_render_variant.go governs the byte variant of a recovered render
// (ticket 18). The durable checkpoint and the staged envelope record inputs
// (including required_extradata_sha256); a resume from a row whose certificate
// does not match the current episode variant must regenerate that single
// render instead of publishing incompatible bytes into the timeline.

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// localizedRenderVariantActive reports whether the input pins facts a recovered
// result must certify: a final-job assembly input or an explicit required avcC.
func localizedRenderVariantActive(in LocalizedRenderInput) bool {
	return in.FinalJob || strings.TrimSpace(in.RequiredExtradataSHA256) != ""
}

// localizedRenderResumeVariantMiss returns "" when the recovered result
// certifies the current input's byte variant, or the reason it must not be
// reused. A legacy row missing its certificate cannot be proven compatible and
// is therefore regenerated (fail-closed).
func localizedRenderResumeVariantMiss(in LocalizedRenderInput, result contract.LocalizedRenderResult) string {
	if !localizedRenderVariantActive(in) {
		return ""
	}
	required := strings.ToLower(strings.TrimSpace(in.RequiredExtradataSHA256))
	extradata := strings.ToLower(strings.TrimSpace(result.ExtradataSHA256))
	if extradata == "" || result.FrameCount <= 0 || result.DurationMS <= 0 ||
		!result.CopyEligible || !result.ClosedGOP || !result.FirstFrameKeyframe {
		return "missing_certificate"
	}
	if required != "" && extradata != required {
		return "variant_mismatch"
	}
	if result.ProfileID != kernelmedia.OverlayVideoOnlyProfileID {
		return "variant_profile_mismatch"
	}
	if in.MaxDurationMS > 0 && result.DurationMS < in.MaxDurationMS {
		return "variant_short_window"
	}
	return ""
}
