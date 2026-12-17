package finaljob

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func coveragePlanFor(fpsNum, fpsDen int, neededFrames, residual int64) FinalJobCompiledPlan {
	output := FinalJobPlanOutputBlock()
	output.FPSNum = fpsNum
	output.FPSDen = fpsDen
	// Frame-aligned duration for neededFrames on the requested clock.
	durationUS := neededFrames * int64(fpsDen) * 1_000_000 / int64(fpsNum)
	needed := finalJobFramesCoveringUS(durationUS, int64(fpsNum), int64(fpsDen))
	return FinalJobCompiledPlan{
		DurationUS: durationUS,
		Output:     output,
		VideoTracks: []FinalJobPlanVideoTrack{{TrackID: "main-video", Segments: []FinalJobPlanSegment{
			{SegmentID: "s0", AssetID: "asset", TimelineStartFrame: 0, FrameCount: needed - residual},
		}}},
	}
}

func TestFinalJobValidateVideoCoverageAllowsAtMostOneHoldFrame(t *testing.T) {
	cases := []struct {
		name     string
		fpsNum   int
		fpsDen   int
		needed   int64
		residual int64
		wantErr  bool
	}{
		{name: "exact_25fps", fpsNum: 25, fpsDen: 1, needed: 100, residual: 0},
		{name: "one_hold_25fps", fpsNum: 25, fpsDen: 1, needed: 100, residual: 1},
		{name: "two_missing_25fps", fpsNum: 25, fpsDen: 1, needed: 100, residual: 2, wantErr: true},
		{name: "three_missing_25fps", fpsNum: 25, fpsDen: 1, needed: 100, residual: 3, wantErr: true},
		{name: "exact_2997fps", fpsNum: 30000, fpsDen: 1001, needed: 100, residual: 0},
		{name: "one_hold_2997fps", fpsNum: 30000, fpsDen: 1001, needed: 100, residual: 1},
		{name: "two_missing_2997fps", fpsNum: 30000, fpsDen: 1001, needed: 100, residual: 2, wantErr: true},
		{name: "three_missing_2997fps", fpsNum: 30000, fpsDen: 1001, needed: 100, residual: 3, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := coveragePlanFor(tc.fpsNum, tc.fpsDen, tc.needed, tc.residual)
			err := FinalJobValidateVideoCoverage(plan)
			if tc.wantErr && err == nil {
				t.Fatalf("residual %d frame(s) accepted", tc.residual)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("residual %d frame(s) rejected: %v", tc.residual, err)
			}
			if tc.wantErr && err != nil && !strings.Contains(err.Error(), "frames") {
				t.Fatalf("coverage error lacks frame diagnostics: %v", err)
			}
		})
	}
}

// TestFinalJobCompiledPlanIgnoresAACPaddingForVideoCoverage92Segments is the
// regression for ticket 06: 92 scenes with non-frame-multiple durations plus
// 52 ms of AAC container padding must keep video coverage on the canonical PCM
// timeline (delta 0/1 frame), never demanding 2-3 extra frames for padding.
func TestFinalJobCompiledPlanIgnoresAACPaddingForVideoCoverage92Segments(t *testing.T) {
	const (
		fpsNum = int64(24)
		fpsDen = int64(1)
		padUS  = int64(52_000)
	)
	const sceneCount = 92
	scenes := make([]FinalJobRemoteScene, 0, sceneCount)
	var timelineUS int64
	for i := 0; i < sceneCount; i++ {
		durationUS := int64(1_000_123) + int64(i)*3_571 // never a multiple of 41,666.67 us
		assetUS := durationUS + 1_000_000               // spare frames on every source
		scenes = append(scenes, FinalJobRemoteScene{
			SceneID:         fmt.Sprintf("scene-%04d", i),
			DurationSeconds: float64(durationUS) / 1_000_000,
			Kind:            "clip",
			Stock: map[string]any{
				"asset_id":    fmt.Sprintf("scene-asset-%04d", i),
				"sha256":      fmt.Sprintf("%064x", i+1),
				"size_bytes":  int64(1000 + i),
				"duration_us": assetUS,
			},
		})
		timelineUS += durationUS
	}
	audio := contract.FinalAudioReference{
		DurationUS:   timelineUS + padUS,
		DurationMS:   (timelineUS + padUS + 999) / 1000,
		CopyEligible: true, FinalMix: true,
		PlanSHA256: strings.Repeat("d", 64),
	}
	audioRef := map[string]any{
		"asset_id": "final-audio", "sha256": strings.Repeat("b", 64),
		"size_bytes": int64(200), "duration_ms": audio.DurationMS,
	}
	plan, stockAssetIDs, err := buildFinalJobCompiledPlan(scenes, nil, nil, audio, audioRef, timelineUS, "", nil)
	if err != nil {
		t.Fatalf("build with 52ms AAC padding: %v", err)
	}
	if plan.DurationUS != audio.DurationUS {
		t.Fatalf("plan duration = %d, want certified audio duration %d (Master V2 requires plan/audio/asset equality)", plan.DurationUS, audio.DurationUS)
	}
	if plan.FinalAudio.DurationUS != audio.DurationUS {
		t.Fatalf("final audio duration = %d, want certified audio duration %d", plan.FinalAudio.DurationUS, audio.DurationUS)
	}
	if err := finalJobSealCompiledPlan(plan, scenes, stockAssetIDs); err != nil {
		t.Fatalf("seal 92-segment plan with 52ms AAC padding: %v", err)
	}
	needed := finalJobFramesCoveringUS(audio.DurationUS, fpsNum, fpsDen)
	videoEnd := int64(0)
	for _, segment := range plan.VideoTracks[0].Segments {
		videoEnd = segment.TimelineStartFrame + segment.FrameCount
	}
	if delta := needed - videoEnd; delta < 0 || delta > 1 {
		t.Fatalf("video_end_frame=%d required_end_frame=%d delta=%d, want 0 or 1 frame", videoEnd, needed, delta)
	}
	if len(plan.VideoTracks[0].Segments) == 0 || len(scenes) != sceneCount {
		t.Fatalf("segments=%d scenes=%d, want non-empty 92-scene plan", len(plan.VideoTracks[0].Segments), len(scenes))
	}
}

func TestFinalJobCompleteVideoCoverageExhaustedSourceReportsDiagnostics(t *testing.T) {
	const (
		fpsNum   = int64(25)
		fpsDen   = int64(1)
		duration = int64(100 * 40_000) // 100 frames at 25 fps
	)
	segments := []FinalJobPlanSegment{{
		SegmentID: "s0", AssetID: "asset", TimelineStartFrame: 0, FrameCount: 98,
		SourceInUS: 0, SourceDurationUS: 98 * 40_000,
	}}
	assets := []FinalJobPlanAsset{{
		AssetID: "asset", DurationUS: 98 * 40_000, FrameCount: 98,
	}}
	_, err := FinalJobCompleteVideoFrameCoverage(segments, assets, duration, fpsNum, fpsDen)
	if err == nil {
		t.Fatal("exhausted source with 2 missing frames accepted")
	}
	for _, field := range []string{
		"required_end_frame=100", "video_end_frame=98",
		"source_in_us=0", "source_duration_us=3920000",
		"asset_duration_us=3920000", "asset_frames=98", "fps=25/1",
	} {
		if !strings.Contains(err.Error(), field) {
			t.Fatalf("diagnostic %q missing from error: %v", field, err)
		}
	}
}

// A real gap (12 missing frames = 500ms at 24fps) must stay fail-closed; the
// AAC padding allowance must never widen the 0/1-frame coverage tolerance.
func TestFinalJobValidateVideoCoverageRejectsRealTwelveFrameGap(t *testing.T) {
	const needed = int64(240)
	plan := coveragePlanFor(24, 1, needed, 12)
	if err := FinalJobValidateVideoCoverage(plan); err == nil {
		t.Fatal("a 12-frame coverage gap was accepted")
	}
}
