package media

// frame_time.go owns the ONE frame↔microsecond conversion for the assembly
// grid. The same formula existed in three places (final-job source range,
// final-job prepare and the wiring placement) with the FPS as a literal in one
// of them; a drift there silently shifts a segment by a frame.

// FrameIndexToUSAtFPS converts a frame index to microseconds on the given
// rational grid, rounding to the nearest microsecond. A non-positive grid is
// reported as 0 rather than dividing by zero.
func FrameIndexToUSAtFPS(frame, fpsNum, fpsDen int64) int64 {
	if fpsNum <= 0 || fpsDen <= 0 {
		return 0
	}
	return (frame*1_000_000*fpsDen + fpsNum/2) / fpsNum
}

// FrameDurationUSAtFPS converts a frame COUNT to microseconds on the given
// rational grid. A non-positive count has no duration.
func FrameDurationUSAtFPS(frameCount, fpsNum, fpsDen int64) int64 {
	if frameCount <= 0 {
		return 0
	}
	return FrameIndexToUSAtFPS(frameCount, fpsNum, fpsDen)
}

// FrameDurationUS is FrameDurationUSAtFPS on the canonical assembly grid.
func FrameDurationUS(frameCount int64) int64 {
	return FrameDurationUSAtFPS(frameCount, CanonicalFPSNum, CanonicalFPSDen)
}

// FrameAlignedDurationUSFloor certifies a measured duration on the output frame
// grid: it keeps only the whole frames that fit inside durationUS and returns
// their exact span. A container reports its last frame with rounding, so a
// 75,010,000us clip at 24 fps holds 1,800 frames (75,000,000us), not 1,800.24:
// the remaining 10ms are a timestamp residue, not a frame. A duration already
// on the grid is returned unchanged.
func FrameAlignedDurationUSFloor(durationUS, fpsNum, fpsDen int64) int64 {
	if durationUS <= 0 || fpsNum <= 0 || fpsDen <= 0 {
		return 0
	}
	frames := durationUS * fpsNum / (1_000_000 * fpsDen)
	return FrameDurationUSAtFPS(frames, fpsNum, fpsDen)
}

// FrameAlignedDurationMSFloor is FrameAlignedDurationUSFloor for a millisecond
// measurement (the catalog's duration_ms), returning milliseconds. It is the
// value the preflight reports as the certified duration of an off-grid clip.
func FrameAlignedDurationMSFloor(durationMS, fpsNum, fpsDen int64) int64 {
	if durationMS <= 0 {
		return 0
	}
	return FrameAlignedDurationUSFloor(durationMS*1_000, fpsNum, fpsDen) / 1_000
}
