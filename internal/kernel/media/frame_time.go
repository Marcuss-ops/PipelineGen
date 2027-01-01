package media

import "math"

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

// FrameCoverageMS returns the minimum number of frames covering [0, ms)
// and the corresponding wire duration. RenderingGen takes integer ms and
// rounds to the nearest frame. Round the frame end up once so even a worker
// truncating fractional frames produces the requested count. Never feed the
// wire value back into the editorial timeline or the coverage calculation.
func FrameCoverageMS(ms int64, fps FrameRate) (frames, wireMS int64, ok bool) {
	n, d := int64(fps.Num), int64(fps.Den)
	if ms <= 0 || n <= 0 || d <= 0 || d > math.MaxInt64/1000 || !fps.Valid() || ms > math.MaxInt64/n {
		return 0, 0, false
	}
	scale := 1000 * d
	product := ms * n
	frames = product / scale
	if product%scale != 0 {
		frames++
	}
	if frames > math.MaxInt64/scale {
		return 0, 0, false
	}
	ticks := frames * scale
	wireMS = ticks / n
	if ticks%n != 0 {
		wireMS++
	}
	return frames, wireMS, true
}
