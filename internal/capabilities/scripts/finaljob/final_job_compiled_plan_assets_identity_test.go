package finaljob

import (
	"errors"
	"strings"
	"testing"

	finaljobdto "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// A repeated asset id with the same bytes may appear in several scenes: only
// the longest declared source span is retained, and the reference is accepted.
func TestPlanAssetsRepeatIdentityExtendsDuration(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID:   "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SHA256:    "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SizeBytes: 1024, Kind: "video", DurationUS: 5_000_000,
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	second := base
	second.DurationUS = 9_000_000
	if err := assets.add(second); err != nil {
		t.Fatalf("repeat add: %v", err)
	}
	if got := assets.items[0].DurationUS; got != 9_000_000 {
		t.Fatalf("duration = %d, want the longest span 9000000", got)
	}
}

// V28-02: two references of the same asset identity with different physical
// certificates must be rejected in BOTH orders, with both provenances named,
// and the stored tuple must stay the coherent one of the first reference.
func TestPlanAssetsConflictingPhysicalCertificateIsOrderIndependent(t *testing.T) {
	id := "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480"
	seven := FinalJobPlanAsset{
		AssetID: id, SHA256: id, SizeBytes: 1024, Kind: "video",
		DurationUS: 7_000_000, FrameCount: 168, AssetKey: "scene:seven",
	}
	fourteen := FinalJobPlanAsset{
		AssetID: id, SHA256: id, SizeBytes: 1024, Kind: "video",
		DurationUS: 14_000_000, FrameCount: 336, AssetKey: "scene:fourteen",
	}
	for _, tc := range []struct {
		name  string
		first FinalJobPlanAsset
		next  FinalJobPlanAsset
	}{
		{"seven then fourteen", seven, fourteen},
		{"fourteen then seven", fourteen, seven},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assets := &finalJobPlanAssets{}
			if err := assets.add(tc.first); err != nil {
				t.Fatalf("first add: %v", err)
			}
			err := assets.add(tc.next)
			if err == nil {
				t.Fatal("conflicting physical certificate was accepted")
			}
			if !errors.Is(err, ErrFinalJobAssetIntegrity) {
				t.Fatalf("error %v does not wrap ErrFinalJobAssetIntegrity", err)
			}
			for _, want := range []string{
				"conflicting physical metadata frame_count",
				"key=\"scene:seven\"", "key=\"scene:fourteen\"",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not contain %q", err, want)
				}
			}
			got := assets.items[0]
			if got.DurationUS != tc.first.DurationUS || got.FrameCount != tc.first.FrameCount {
				t.Fatalf("stored tuple = %dus/%d frames, want unchanged %dus/%d frames",
					got.DurationUS, got.FrameCount, tc.first.DurationUS, tc.first.FrameCount)
			}
		})
	}
}

// V28-02: a same-id reference with a different digest still fails, and the
// error is an integrity conflict naming both identities.
func TestPlanAssetsConflictingDigestRejectedSameID(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID: "asset-1", SHA256: strings.Repeat("a", 64), SizeBytes: 1024, Kind: "video",
		DurationUS: 7_000_000, FrameCount: 168, AssetKey: "scene:a",
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	conflict := base
	conflict.SHA256 = strings.Repeat("b", 64)
	conflict.AssetKey = "scene:b"
	err := assets.add(conflict)
	if err == nil || !errors.Is(err, ErrFinalJobAssetIntegrity) {
		t.Fatalf("error = %v, want ErrFinalJobAssetIntegrity", err)
	}
	if !strings.Contains(err.Error(), "conflicting identity") || !strings.Contains(err.Error(), "key=scene:a") || !strings.Contains(err.Error(), "key=scene:b") {
		t.Fatalf("error %q does not name both conflicting identities", err)
	}
}

// V28-02: when the first reference carries no frame certificate, the complete
// later certificate replaces the tuple as a unit and never mixes fields.
func TestPlanAssetsReplacesIncompleteCertificateAsUnit(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID: "asset-1", SHA256: strings.Repeat("a", 64), SizeBytes: 1024, Kind: "video",
		DurationUS: 5_000_000, AssetKey: "scene:legacy",
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	certified := base
	certified.DurationUS = 9_000_000
	certified.FrameCount = 216
	certified.AssetKey = "scene:certified"
	if err := assets.add(certified); err != nil {
		t.Fatalf("complete certificate must replace incomplete one: %v", err)
	}
	got := assets.items[0]
	if got.DurationUS != 9_000_000 || got.FrameCount != 216 {
		t.Fatalf("tuple = %dus/%d frames, want the complete certificate 9000000us/216", got.DurationUS, got.FrameCount)
	}
}

// V28-02 closure: one physical 336-frame/14s source supports two valid
// 168-frame/7s placement windows without collapsing the certificate.
func TestPlanAssetsAllows336FrameSourceWithTwo168FrameWindows(t *testing.T) {
	sha := strings.Repeat("c", 64)
	plan := FinalJobCompiledPlan{
		Output:     FinalJobPlanOutputBlock(),
		DurationUS: 14_000_000,
		Assets: []FinalJobPlanAsset{{
			AssetID: "clip-336", SHA256: sha, SizeBytes: 4096, Kind: "video",
			DurationUS: 14_000_000, FrameCount: 336,
		}},
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "s0", AssetID: "clip-336", SHA256: sha, TimelineStartFrame: 0, FrameCount: 168, SourceInUS: 0, SourceDurationUS: 7_000_000},
			{SegmentID: "s1", AssetID: "clip-336", SHA256: sha, TimelineStartFrame: 168, FrameCount: 168, SourceInUS: 7_000_000, SourceDurationUS: 7_000_000},
		}}},
	}
	if err := AlignFinalJobSegmentSourceWindows(&plan); err != nil {
		t.Fatalf("two 168-frame windows of a 336-frame source must align: %v", err)
	}
	if err := ValidateFinalJobPlanBindingRules(plan); err != nil {
		t.Fatalf("two 168-frame windows of a 336-frame source must validate: %v", err)
	}
	if len(plan.VideoTracks[0].Segments) != 2 || plan.VideoTracks[0].Segments[0].FrameCount != 168 || plan.VideoTracks[0].Segments[1].FrameCount != 168 {
		t.Fatalf("windows = %+v, want two 168-frame placements", plan.VideoTracks[0].Segments)
	}
	if plan.Assets[0].FrameCount != 336 {
		t.Fatalf("asset frame count = %d, want 336", plan.Assets[0].FrameCount)
	}
}

// V28-02 closure: a 168-frame file cannot satisfy a 336-frame request.
func TestPlanRejects336FrameRequestFrom168FrameAsset(t *testing.T) {
	sha := strings.Repeat("d", 64)
	plan := FinalJobCompiledPlan{
		Output:     FinalJobPlanOutputBlock(),
		DurationUS: 14_000_000,
		Assets: []FinalJobPlanAsset{{
			AssetID: "clip-168", SHA256: sha, SizeBytes: 2048, Kind: "video",
			DurationUS: 7_000_000, FrameCount: 168,
		}},
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "s0", AssetID: "clip-168", SHA256: sha, TimelineStartFrame: 0, FrameCount: 336, SourceInUS: 0, SourceDurationUS: 14_000_000},
		}}},
	}
	err := AlignFinalJobSegmentSourceWindows(&plan)
	if err == nil {
		t.Fatal("a 336-frame request was accepted from a 168-frame asset")
	}
	if !errors.Is(err, ErrFinalJobFrameGridMismatch) {
		t.Fatalf("error %v does not carry ErrFinalJobFrameGridMismatch", err)
	}
	if !strings.Contains(err.Error(), "asks for 336 frames") || !strings.Contains(err.Error(), "carries 168") {
		t.Fatalf("error lost the frame-grid coordinates: %v", err)
	}
}

// JF-04 offline replay of the exact 2026-12-21 V28 failure. The asset's
// certificate (14s but 168 frames at 24fps) incoherent; the current guard
// rejects the 336-frame placement locally, before any Master handoff.
func TestJF04ReplaysV28Segment0211(t *testing.T) {
	const sha = "5ffef3ae70d136bef041fc2525a82d8929d336fc1fd4245c27957ea2aa537367"
	plan := FinalJobCompiledPlan{
		Output:     FinalJobPlanOutputBlock(),
		DurationUS: 14_000_000,
		Assets: []FinalJobPlanAsset{{
			AssetID: "clip-0211", SHA256: sha, SizeBytes: 2048, Kind: "video",
			DurationUS: 14_000_000, FrameCount: 168,
		}},
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "segment-0211", AssetID: "clip-0211", SHA256: sha,
				TimelineStartFrame: 0, FrameCount: 336, SourceInUS: 0, SourceDurationUS: 14_000_000},
		}}},
	}
	err := AlignFinalJobSegmentSourceWindows(&plan)
	if err == nil {
		t.Fatal("the V28 incoherent certificate is no longer rejected")
	}
	if !errors.Is(err, ErrFinalJobFrameGridMismatch) {
		t.Fatalf("error %v does not carry the stable frame-grid code", err)
	}
	for _, token := range []string{"segment-0211", "asks for 336 frames", "carries 168", "source_duration_us=14000000", "fps=24/1"} {
		if !strings.Contains(err.Error(), token) {
			t.Fatalf("error %q lost token %q", err, token)
		}
	}
}

// V28-02: runtime reconciliation rejects a conflicting frame certificate for
// the same SHA instead of silently promoting one of the two tuples.
func TestReconcileRejectsConflictingRuntimeFrameCertificate(t *testing.T) {
	sha := strings.Repeat("e", 64)
	plan := FinalJobCompiledPlan{
		Output: FinalJobPlanOutputBlock(),
		Assets: []FinalJobPlanAsset{{
			AssetID: "clip-336", SHA256: sha, SizeBytes: 4096, Kind: "video",
			DurationUS: 14_000_000, FrameCount: 168,
		}},
	}
	ref, err := finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": "clip-336", "sha256": sha, "size_bytes": 4096, "kind": "video", "role": "clip",
		"duration_us": 14_000_000, "frame_count": 336,
	})
	if err != nil {
		t.Fatalf("RuntimeAssetFromMap: %v", err)
	}
	err = reconcileFinalJobPlanAssetDurations(&plan, []finaljobdto.RuntimeAssetV1{ref})
	if err == nil || !errors.Is(err, ErrFinalJobAssetIntegrity) {
		t.Fatalf("error = %v, want ErrFinalJobAssetIntegrity", err)
	}
	if !strings.Contains(err.Error(), "conflicts with runtime certificate") {
		t.Fatalf("error %q does not name the runtime certificate conflict", err)
	}
}

// V28-02: lowering an asset duration from the runtime bound keeps duration and
// frame count on the same frame grid instead of leaving the old frame count.
func TestReconcileShortenedDurationRecomputesFramesCoherently(t *testing.T) {
	sha := strings.Repeat("f", 64)
	plan := FinalJobCompiledPlan{
		Output: FinalJobPlanOutputBlock(),
		Assets: []FinalJobPlanAsset{{
			AssetID: "clip-336", SHA256: sha, SizeBytes: 4096, Kind: "video",
			DurationUS: 14_000_000, FrameCount: 336,
		}},
	}
	ref, err := finaljobdto.RuntimeAssetFromMap(map[string]any{
		"asset_id": "clip-336", "sha256": sha, "size_bytes": 4096, "kind": "video", "role": "clip",
		"duration_us": 7_000_000,
	})
	if err != nil {
		t.Fatalf("RuntimeAssetFromMap: %v", err)
	}
	if err := reconcileFinalJobPlanAssetDurations(&plan, []finaljobdto.RuntimeAssetV1{ref}); err != nil {
		t.Fatalf("reconcile bounded duration: %v", err)
	}
	got := plan.Assets[0]
	if got.DurationUS != 7_000_000 || got.FrameCount != 168 {
		t.Fatalf("reconciled tuple = %dus/%d frames, want coherent 7000000us/168", got.DurationUS, got.FrameCount)
	}
}

// A same-id reference with different bytes, size or kind is rejected, and the
// error names both identities so the operator can find the stale row without a
// debugger.
func TestPlanAssetsConflictNamesBothIdentities(t *testing.T) {
	assets := &finalJobPlanAssets{}
	base := FinalJobPlanAsset{
		AssetID:   "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SHA256:    "04fc1e33ba8e581b12f02585ae8ec82384893e34779711d2d1c4dda16983e480",
		SizeBytes: 1024, Kind: "video", AssetKey: "stock:scene-34", DurationUS: 5_000_000,
	}
	if err := assets.add(base); err != nil {
		t.Fatalf("first add: %v", err)
	}
	conflict := base
	conflict.SizeBytes = 2048
	conflict.AssetKey = "overlay:manifest-7"
	err := assets.add(conflict)
	if err == nil {
		t.Fatal("conflicting identity was accepted")
	}
	for _, want := range []string{
		"size_bytes=1024", "size_bytes=2048",
		"key=stock:scene-34", "key=overlay:manifest-7",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}
