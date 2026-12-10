package media

import "testing"

// TestFrameAlignedDurationFloorCertifiesWholeFrames pins ticket 12: a container
// duration that carries a sub-frame residue must be certified on the output
// grid, never rounded up into a frame the bytes do not contain.
func TestFrameAlignedDurationFloorCertifiesWholeFrames(t *testing.T) {
	for _, tc := range []struct {
		name       string
		durationUS int64
		fpsNum     int64
		fpsDen     int64
		wantUS     int64
	}{
		{name: "75.010s at 24fps is 1,800 frames", durationUS: 75_010_000, fpsNum: 24, fpsDen: 1, wantUS: 75_000_000},
		{name: "already on the grid", durationUS: 75_000_000, fpsNum: 24, fpsDen: 1, wantUS: 75_000_000},
		{name: "30fps keeps its own grid", durationUS: 5_000_000, fpsNum: 30, fpsDen: 1, wantUS: 5_000_000},
		{name: "sub-frame duration has no whole frame", durationUS: 41_000, fpsNum: 24, fpsDen: 1, wantUS: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FrameAlignedDurationUSFloor(tc.durationUS, tc.fpsNum, tc.fpsDen); got != tc.wantUS {
				t.Fatalf("FrameAlignedDurationUSFloor(%d, %d/%d) = %d, want %d", tc.durationUS, tc.fpsNum, tc.fpsDen, got, tc.wantUS)
			}
		})
	}
	if got := FrameAlignedDurationMSFloor(75_010, 24, 1); got != 75_000 {
		t.Fatalf("FrameAlignedDurationMSFloor(75010) = %d, want 75000", got)
	}
}
