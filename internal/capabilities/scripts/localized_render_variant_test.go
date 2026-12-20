package scriptgeneration

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestFinalJobRequiredExtradataSHA256LocksStockEpisodes(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	if got := finalJobRequiredExtradataSHA256(contract.GenerateRequest{FinalJob: true}); got != "" {
		t.Fatalf("all-rendered final job required %q, want no pre-render lock", got)
	}
	if got := finalJobRequiredExtradataSHA256(contract.GenerateRequest{
		FinalJob:      true,
		StockBindings: []scriptpkg.StockBindingInput{{AssetID: "stock-1"}},
	}); got != canonical {
		t.Fatalf("stock final job required %q, want canonical %q", got, canonical)
	}
	if got := finalJobRequiredExtradataSHA256(contract.GenerateRequest{
		FinalJob:  true,
		MediaMode: scriptpkg.MediaModeStockOnly,
	}); got != canonical {
		t.Fatalf("stock_only final job required %q, want canonical %q", got, canonical)
	}
	if got := finalJobRequiredExtradataSHA256(contract.GenerateRequest{
		FinalJob:      false,
		StockBindings: []scriptpkg.StockBindingInput{{AssetID: "stock-1"}},
	}); got != "" {
		t.Fatalf("local run required %q, want no final-job lock", got)
	}
}

func TestLocalizedRenderCheckpointFingerprintIncludesRequiredExtradata(t *testing.T) {
	base := LocalizedRenderInput{
		RunID: "run-1", SceneID: "scene-1", ClipID: "clip-1",
		Language: "es", Text: "hola", SourceLanguage: "en", SourceText: "hello",
		ClipAssetID: "asset-1", ClipSHA256: strings.Repeat("a", 64), ClipDurationMS: 5000,
		FinalJob: true,
	}
	canonical := base
	canonical.RequiredExtradataSHA256 = kernelmedia.CanonicalVideoExtradataSHA256
	native := base
	native.RequiredExtradataSHA256 = kernelmedia.NVENCVideoExtradataSHA256
	if localizedRenderCheckpointFingerprint(canonical) == localizedRenderCheckpointFingerprint(native) {
		t.Fatal("checkpoint fingerprint did not separate required avcC variants")
	}
	if localizedRenderCheckpointFingerprint(base) == localizedRenderCheckpointFingerprint(canonical) {
		t.Fatal("a required avcC did not change the checkpoint fingerprint")
	}
}

func TestLocalizedRenderResumeVariantMiss(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	native := kernelmedia.NVENCVideoExtradataSHA256
	in := LocalizedRenderInput{
		FinalJob:                true,
		RequiredExtradataSHA256: canonical,
		MaxDurationMS:           2000,
	}
	ready := contract.LocalizedRenderResult{
		ProfileID:          kernelmedia.OverlayVideoOnlyProfileID,
		CopyEligible:       true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		FrameCount:         48,
		DurationMS:         2000,
		DurationUS:         2_000_000,
		ExtradataSHA256:    canonical,
	}
	if reason := localizedRenderResumeVariantMiss(in, ready); reason != "" {
		t.Fatalf("matching resume rejected: %s", reason)
	}
	cases := []struct {
		name   string
		mutate func(*contract.LocalizedRenderResult)
		want   string
	}{
		{"wrong avcC", func(r *contract.LocalizedRenderResult) { r.ExtradataSHA256 = native }, "variant_mismatch"},
		{"legacy no certificate", func(r *contract.LocalizedRenderResult) {
			r.ExtradataSHA256 = ""
			r.CopyEligible = false
			r.ClosedGOP = false
			r.FirstFrameKeyframe = false
			r.FrameCount = 0
		}, "missing_certificate"},
		{"wrong profile", func(r *contract.LocalizedRenderResult) { r.ProfileID = "SOME_OTHER_PROFILE" }, "variant_profile_mismatch"},
		{"short window", func(r *contract.LocalizedRenderResult) { r.DurationMS = 1000 }, "variant_short_window"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := ready
			tc.mutate(&result)
			if got := localizedRenderResumeVariantMiss(in, result); got != tc.want {
				t.Fatalf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPrepareLocalizedRenderInputDropsIncompatibleStagedResume(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	in := LocalizedRenderInput{
		RunID: "run-1", SceneID: "scene-1", ClipID: "clip-1", Language: "es",
		Text: "hola", SourceLanguage: "en", SourceText: "hello",
		ClipAssetID: "asset-1", ClipSHA256: strings.Repeat("a", 64), ClipDurationMS: 5000,
		FinalJob:                true,
		RequiredExtradataSHA256: canonical,
		MaxDurationMS:           2000,
		ResumeFrom: &contract.LocalizedRenderResult{
			SceneID: "scene-1", ClipID: "clip-1", Language: "es",
			PlacementIndex: 0, SourceInUS: 0, SourceOutUS: 2_000_000,
			ProfileID: kernelmedia.OverlayVideoOnlyProfileID, CopyEligible: true,
			FirstFrameKeyframe: true, ClosedGOP: true, FrameCount: 48,
			DurationMS: 2000, ExtradataSHA256: kernelmedia.NVENCVideoExtradataSHA256,
		},
	}
	in.ResumeFrom.CheckpointFingerprint = localizedRenderCheckpointFingerprint(in)
	r := &Runner{}
	prepared, err := r.prepareLocalizedRenderInput(context.Background(), in, true)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if prepared.ResumeFrom != nil {
		t.Fatal("an incompatible staged resume was not dropped for regeneration")
	}
	in.ResumeFrom.ExtradataSHA256 = canonical
	in.ResumeFrom.ProfileID = kernelmedia.OverlayVideoOnlyProfileID
	prepared, err = r.prepareLocalizedRenderInput(context.Background(), in, true)
	if err != nil {
		t.Fatalf("prepare matching: %v", err)
	}
	if prepared.ResumeFrom == nil {
		t.Fatal("a compatible staged resume was dropped")
	}
	stale := *in.ResumeFrom
	stale.CheckpointFingerprint = strings.Repeat("f", 64)
	in.ResumeFrom = &stale
	prepared, err = r.prepareLocalizedRenderInput(context.Background(), in, true)
	if err != nil {
		t.Fatalf("prepare stale fingerprint: %v", err)
	}
	if prepared.ResumeFrom != nil {
		t.Fatal("a staged render with a different fingerprint was reused")
	}
}
