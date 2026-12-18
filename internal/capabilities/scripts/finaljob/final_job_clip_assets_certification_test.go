package finaljob

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// The renderer's certificate is what lets a scene-sized clip.render output skip
// download and probe: without it the final-job prepare lane can only discover
// the avcC and frame window by reading the bytes.
func TestFinalJobRenderedCertificationProjectsCopyReadyV3(t *testing.T) {
	extradata := kernelmedia.CanonicalVideoExtradataSHA256
	rendered := contract.LocalizedRenderResult{
		ProfileID:          kernelmedia.OverlayVideoOnlyProfileID,
		CopyEligible:       true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		FrameCount:         48,
		DurationUS:         kernelmedia.FrameDurationUS(48),
		ExtradataSHA256:    extradata,
	}
	asset := finalJobRenderedCertification(map[string]any{"asset_id": "a"}, rendered)
	if got := asset["extradata_sha256"]; got != extradata {
		t.Fatalf("extradata = %v, want %s", got, extradata)
	}
	if got := asset["frame_count"]; got != int64(48) {
		t.Fatalf("frame_count = %v, want 48", got)
	}
	if got := asset["duration_us"]; got != kernelmedia.FrameDurationUS(48) {
		t.Fatalf("duration_us = %v, want %d", got, kernelmedia.FrameDurationUS(48))
	}
	if got := asset["profile_id"]; got != kernelmedia.OverlayVideoOnlyProfileID {
		t.Fatalf("profile_id = %v, want %s", got, kernelmedia.OverlayVideoOnlyProfileID)
	}
	if asset["copy_eligible"] != true || asset["closed_gop"] != true || asset["first_frame_keyframe"] != true {
		t.Fatalf("copy-readiness flags were not projected: %v", asset)
	}
	if got := asset["source_in_us"]; got != int64(0) {
		t.Fatalf("source_in_us = %v, want 0", got)
	}
}

// Fail-closed: an artifact the renderer did not certify as copy-ready, or one
// of another lane, must leave the asset untouched so the normal prepare lane
// (which probes the bytes) decides.
func TestFinalJobRenderedCertificationRefusesUncertifiedArtifacts(t *testing.T) {
	ready := contract.LocalizedRenderResult{
		ProfileID: kernelmedia.OverlayVideoOnlyProfileID, CopyEligible: true,
		FirstFrameKeyframe: true, ClosedGOP: true, FrameCount: 48,
		DurationUS: kernelmedia.FrameDurationUS(48), ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
	}
	cases := map[string]func(*contract.LocalizedRenderResult){
		"not copy eligible": func(r *contract.LocalizedRenderResult) { r.CopyEligible = false },
		"open gop":          func(r *contract.LocalizedRenderResult) { r.ClosedGOP = false },
		"other profile":     func(r *contract.LocalizedRenderResult) { r.ProfileID = kernelmedia.AssemblyMediaContractID },
		"no frame count":    func(r *contract.LocalizedRenderResult) { r.FrameCount = 0 },
		"no extradata":      func(r *contract.LocalizedRenderResult) { r.ExtradataSHA256 = "" },
		"uncertified avcC":  func(r *contract.LocalizedRenderResult) { r.ExtradataSHA256 = strings.Repeat("a", 64) },
	}
	for name, mutate := range cases {
		rendered := ready
		mutate(&rendered)
		asset := finalJobRenderedCertification(map[string]any{"asset_id": "a"}, rendered)
		if _, ok := asset["extradata_sha256"]; ok {
			t.Fatalf("%s: certification must not be projected", name)
		}
		if _, ok := asset["copy_eligible"]; ok {
			t.Fatalf("%s: copy_eligible must not be projected", name)
		}
	}
}
