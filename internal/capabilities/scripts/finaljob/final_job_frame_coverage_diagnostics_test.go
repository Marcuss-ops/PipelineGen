package finaljob

import (
	"strings"
	"testing"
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
			if tc.wantErr && err != nil && !strings.Contains(err.Error(), "frames" ) {
				t.Fatalf("coverage error lacks frame diagnostics: %v", err)
			}
		})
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
