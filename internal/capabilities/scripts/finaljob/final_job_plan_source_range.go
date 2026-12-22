package finaljob

import (
	"fmt"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"go.uber.org/zap"
)

// final_job_plan_source_windows.go — source-window quantization and video
// coverage of the final_job V2 plan: the frame math that binds a segment to the
// bytes it names and proves the track still covers the audio timeline.

// AlignFinalJobSegmentSourceWindows performs metadata-only frame quantization
// for prepared/non-stock assets. Stock ranges are immutable inputs selected by
// the stockpipeline; the compiled plan has already split/repeated them into
// frame-exact placements for the Master to packet-copy.
func AlignFinalJobSegmentSourceWindows(plan *FinalJobCompiledPlan, sourceLockedStockIDs ...map[string]struct{}) error {
	if plan == nil || len(plan.VideoTracks) == 0 {
		return nil
	}
	stockIDs := map[string]struct{}{}
	if len(sourceLockedStockIDs) > 0 && sourceLockedStockIDs[0] != nil {
		stockIDs = sourceLockedStockIDs[0]
	}
	assets := make(map[string]FinalJobPlanAsset, len(plan.Assets))
	for _, asset := range plan.Assets {
		assets[asset.AssetID] = asset
	}
	fpsNum, fpsDen := int64(plan.Output.FPSNum), int64(plan.Output.FPSDen)
	if fpsNum <= 0 || fpsDen <= 0 {
		output := FinalJobPlanOutputBlock()
		fpsNum, fpsDen = int64(output.FPSNum), int64(output.FPSDen)
	}
	for trackIndex := range plan.VideoTracks {
		for segmentIndex := range plan.VideoTracks[trackIndex].Segments {
			segment := &plan.VideoTracks[trackIndex].Segments[segmentIndex]
			if segment.FrameCount <= 0 {
				continue
			}
			if segment.StockPoolSlot {
				continue
			}
			asset, ok := assets[segment.AssetID]
			if !ok {
				return fmt.Errorf("segment %q has no plan asset %q", segment.SegmentID, segment.AssetID)
			}
			if _, sourceLocked := stockIDs[segment.AssetID]; sourceLocked {
				expectedUS := kerneljob.FrameDurationUSAtFPS(segment.FrameCount, fpsNum, fpsDen)
				if segment.SourceDurationUS != expectedUS {
					return fmt.Errorf("stock segment %q source_duration_us=%d does not match frame_count=%d at %d/%d fps (expected %d)", segment.SegmentID, segment.SourceDurationUS, segment.FrameCount, fpsNum, fpsDen, expectedUS)
				}
				if segment.SourceInUS < 0 || segment.SourceInUS+segment.SourceDurationUS > asset.DurationUS {
					return fmt.Errorf("stock segment %q frame-exact source window %d+%d exceeds asset %q duration %d", segment.SegmentID, segment.SourceInUS, segment.SourceDurationUS, asset.AssetID, asset.DurationUS)
				}
				continue
			}
			totalFrames, assetExtentUS := finalJobAssetGridExtentUS(asset, fpsNum, fpsDen)
			if totalFrames <= 0 {
				return fmt.Errorf("segment %q asset %q has no frame-addressable duration", segment.SegmentID, asset.AssetID)
			}
			shortfall := segment.FrameCount - totalFrames
			startFrame := FinalJobFrameAtUS(segment.SourceInUS, fpsNum, fpsDen)
			if shortfall > 1 || (shortfall == 1 && startFrame != 0) {
				return fmt.Errorf("%w: segment %q asks for %d frames from asset %q, which carries %d (source_in_us=%d source_duration_us=%d asset_duration_us=%d fps=%d/%d)", ErrFinalJobFrameGridMismatch, segment.SegmentID, segment.FrameCount, asset.AssetID, totalFrames, segment.SourceInUS, segment.SourceDurationUS, asset.DurationUS, fpsNum, fpsDen)
			}
			if shortfall == 1 {
				// The source carries one frame fewer than the scene asked for
				// (r9: 75,010ms of container rounded to 1,800 frames while the
				// scene wanted 1,801). Runtime preparation is copy-only: no lane
				// can clone the missing frame, so keeping the old output count
				// asked the copy gate for a frame past the source and killed the
				// handoff after the whole voiceover (window_past_source, ticket
				// 12). Clamp the placement to the certified frames and pull every
				// later placement back by the same frame: the track stays
				// contiguous and the audio master is at most one frame longer
				// than the video, which the muxer already holds.
				segment.FrameCount = totalFrames
				segment.SourceInUS = 0
				segment.SourceDurationUS = assetExtentUS
				for later := segmentIndex + 1; later < len(plan.VideoTracks[trackIndex].Segments); later++ {
					plan.VideoTracks[trackIndex].Segments[later].TimelineStartFrame--
				}
				zap.L().Warn("final_job source window clamped to the certified frames",
					zap.String("segment", segment.SegmentID),
					zap.String("asset", asset.AssetID),
					zap.Int64("certified_frames", totalFrames),
					zap.Int64("shifted_frames", 1))
				continue
			}
			maxStart := max(int64(0), totalFrames-segment.FrameCount)
			startFrame = min(max(startFrame, int64(0)), maxStart)
			segment.SourceInUS = FinalJobFrameStartUS(startFrame, fpsNum, fpsDen)
			segment.SourceDurationUS = FinalJobFrameStartUS(startFrame+segment.FrameCount, fpsNum, fpsDen) - segment.SourceInUS
			if overrun := segment.SourceInUS + segment.SourceDurationUS - assetExtentUS; overrun > 0 {
				// A whole-frame window can exceed a container's reported duration
				// by a few microseconds because duration is rounded on a different
				// timebase (for example 55 frames at 24 fps end at 2,291,667us,
				// while the MP4 reports 2,291,666us). Keep the certified frame count
				// when the source starts within its extent and clamp only that tiny
				// timestamp discrepancy; the remote worker still validates the
				// source bytes before rendering.
				frameToleranceUS := FinalJobFrameStartUS(1, fpsNum, fpsDen)
				if segment.SourceInUS <= assetExtentUS && overrun <= frameToleranceUS {
					segment.SourceDurationUS = assetExtentUS - segment.SourceInUS
					continue
				}
				if overrun > FinalJobFrameStartUS(shortfall, fpsNum, fpsDen) {
					return fmt.Errorf("segment %q aligned source window exceeds asset %q: source_in_us=%d source_duration_us=%d asset_duration_us=%d frame_count=%d asset_frame_count=%d shortfall_frames=%d", segment.SegmentID, asset.AssetID, segment.SourceInUS, segment.SourceDurationUS, assetExtentUS, segment.FrameCount, totalFrames, shortfall)
				}
			}
		}
	}
	return nil
}

// clampFinalJobRuntimeSourceWindows reconciles the plan with the durations in
// the runtime asset refs. The plan is first aligned against manifest metadata,
// then AlignFinalJobCompiledPlanAssetIDs replaces that metadata with the
// producer's authoritative durations. Container duration can be one rounding
// tick shorter than the frame-grid end (98 frames at 24 fps end at 4,083,333us
// while the artifact reports 4,083,332us), so re-align the source window after
// the rebinding instead of letting the strict binding validator reject the
// whole handoff. Only a sub-frame overrun is tolerated; anything larger is a
// real half-open-window violation and stays fail-closed.
func clampFinalJobRuntimeSourceWindows(plan *FinalJobCompiledPlan) error {
	if plan == nil {
		return nil
	}
	assets := make(map[string]FinalJobPlanAsset, len(plan.Assets))
	for _, asset := range plan.Assets {
		assets[asset.AssetID] = asset
	}
	fpsNum, fpsDen := int64(plan.Output.FPSNum), int64(plan.Output.FPSDen)
	if fpsNum <= 0 || fpsDen <= 0 {
		output := FinalJobPlanOutputBlock()
		fpsNum, fpsDen = int64(output.FPSNum), int64(output.FPSDen)
	}
	frameToleranceUS := FinalJobFrameStartUS(1, fpsNum, fpsDen)
	for trackIndex := range plan.VideoTracks {
		for segmentIndex := range plan.VideoTracks[trackIndex].Segments {
			segment := &plan.VideoTracks[trackIndex].Segments[segmentIndex]
			asset, ok := assets[segment.AssetID]
			if !ok || asset.DurationUS <= 0 || segment.SourceDurationUS <= 0 {
				continue
			}
			_, extentUS := finalJobAssetGridExtentUS(asset, fpsNum, fpsDen)
			overrun := segment.SourceInUS + segment.SourceDurationUS - extentUS
			if overrun <= 0 {
				continue
			}
			// Only reconcile a window that is exactly a frame-grid span. An
			// arbitrary offset or duration is not container rounding; leave it
			// for the binding validator to reject.
			startFrame := FinalJobFrameAtUS(segment.SourceInUS, fpsNum, fpsDen)
			endFrame := FinalJobFrameAtUS(segment.SourceInUS+segment.SourceDurationUS, fpsNum, fpsDen)
			if segment.SourceInUS != FinalJobFrameStartUS(startFrame, fpsNum, fpsDen) ||
				segment.SourceInUS+segment.SourceDurationUS != FinalJobFrameStartUS(endFrame, fpsNum, fpsDen) ||
				endFrame-startFrame != segment.FrameCount {
				continue
			}
			if segment.SourceInUS > extentUS || overrun > frameToleranceUS {
				return fmt.Errorf("video_tracks[%d].segments[%d] asset %q: source_range_out_of_bounds after runtime binding (source_in_us=%d source_duration_us=%d asset_duration_us=%d)", trackIndex, segmentIndex, asset.AssetID, segment.SourceInUS, segment.SourceDurationUS, extentUS)
			}
			segment.SourceDurationUS = extentUS - segment.SourceInUS
		}
	}
	return nil
}

func FinalJobFrameAtUS(us, fpsNum, fpsDen int64) int64 {
	numerator := us * fpsNum
	denominator := int64(1_000_000) * fpsDen
	return (numerator + denominator/2) / denominator
}

func FinalJobFrameStartUS(frame, fpsNum, fpsDen int64) int64 {
	return kernelmedia.FrameIndexToUSAtFPS(frame, fpsNum, fpsDen)
}

// finalJobAssetGridExtentUS certifies one asset on the output frame grid:
// frames is the frame count the plan may rely on, extentUS is the matching
// source extent. The catalog duration can be a few milliseconds longer than
// the last frame it actually carries (75,010ms for 1,800 frames at 24 fps); a
// window that trusted it would ask the copy gate for a frame the bytes do not
// contain. A declared frame count is authoritative; without one the duration
// is rounded to the nearest frame and kept only when the frame exists within
// one tick of the reported extent.
func finalJobAssetGridExtentUS(asset FinalJobPlanAsset, fpsNum, fpsDen int64) (frames, extentUS int64) {
	frames = asset.FrameCount
	if frames <= 0 && asset.DurationUS > 0 {
		frames = FinalJobFrameAtUS(asset.DurationUS, fpsNum, fpsDen)
		if frames > 0 && FinalJobFrameStartUS(frames, fpsNum, fpsDen) > asset.DurationUS+FinalJobFrameStartUS(1, fpsNum, fpsDen) {
			frames--
		}
	}
	extentUS = asset.DurationUS
	if frames > 0 {
		if gridEnd := FinalJobFrameStartUS(frames, fpsNum, fpsDen); gridEnd > 0 && gridEnd < extentUS {
			extentUS = gridEnd
		}
	}
	return frames, extentUS
}

// finalJobFramesCoveringUS returns how many output frames are needed to cover
// durationUS. The ceil subtracts one microsecond first: a frame start rounded
// UP to the microsecond grid (1441 frames = 60,041,667us) must not demand a
// 1442nd frame, while a genuinely partial frame (19,709,000us) still needs the
// 474th. This is the complement of FrameResolver.FrameAlignedDurationUS, which
// rounds the master up to a frame boundary.
func finalJobFramesCoveringUS(durationUS, fpsNum, fpsDen int64) int64 {
	if durationUS <= 0 || fpsNum <= 0 || fpsDen <= 0 {
		return 0
	}
	adjusted := durationUS - 1
	denominator := int64(1_000_000) * fpsDen
	return (adjusted*fpsNum + denominator - 1) / denominator
}

// FinalJobCompleteVideoFrameCoverage closes the output timeline through the
// final audio frame. Audio duration remains the plan SSOT. When the trailing
// source still has frames, extend its window. When it is exhausted, absorb the
// last frame in an earlier stock-pool placement: those placements have no
// source binding and the Master loops the selected clip, while the remote
// plan validator requires an exact frame count. A run with no stock-pool
// placement at all (media_mode=clip_only, stock_enabled=disabled) certifies
// the same frame on its own trailing prepared clip, whose fragment the local
// preparer pads by exactly that one cloned frame; more than one missing frame
// stays fail-closed.
func FinalJobCompleteVideoFrameCoverage(segments []FinalJobPlanSegment, assets []FinalJobPlanAsset, durationUS, fpsNum, fpsDen int64) ([]FinalJobPlanSegment, error) {
	return finalJobCompleteVideoFrameCoverageWithStockAssets(segments, assets, durationUS, fpsNum, fpsDen, nil)
}

// finalJobSourceLockedAssetIDs names the assets whose source window is a
// binding and not a cut: a "stock" scene is picked by the stockpipeline and the
// Master packet-copies the whole file. Clip and overlay scenes also travel in
// the `stock` media slot of the remote contract, so the slot alone cannot
// decide this — the scene kind does.
func finalJobSourceLockedAssetIDs(scenes []FinalJobRemoteScene) map[string]struct{} {
	locked := make(map[string]struct{}, len(scenes))
	for _, scene := range scenes {
		if !strings.EqualFold(scene.Kind, "stock") {
			continue
		}
		if id := FinalJobStringValue(scene.Stock["asset_id"]); id != "" {
			locked[id] = struct{}{}
		}
	}
	return locked
}

// finalJobCompleteVideoFrameCoverageWithStockAssets keeps concrete stock
// windows immutable while allowing a trailing, non-stock clip to contribute
// its immediately following source frame — or, when its source is exhausted,
// one cloned copy of its final frame — when AAC packet rounding leaves the
// final audio master one video frame longer than the authored timeline.
//
// sourceLockedAssetIDs is the set of "stock" scene assets (see
// finalJobSourceLockedAssetIDs); every other video asset is a prepared cut the
// Producer renders and pads itself.
func finalJobCompleteVideoFrameCoverageWithStockAssets(segments []FinalJobPlanSegment, assets []FinalJobPlanAsset, durationUS, fpsNum, fpsDen int64, sourceLockedAssetIDs map[string]struct{}) ([]FinalJobPlanSegment, error) {
	if len(segments) == 0 || durationUS <= 0 || fpsNum <= 0 || fpsDen <= 0 {
		return nil, fmt.Errorf("final_job V2 cannot complete video coverage without segments and a valid output clock")
	}
	// The duration is the frame-aligned audio master, already rounded onto
	// the video grid. Re-applying a plain ceil double-rounds the microsecond
	// representation (1441 frames = 60,041,667us; *24 = 1441.000008) and
	// demands a frame the timeline does not have. The 1us guard keeps the
	// genuinely partial frame (19,709,000us -> 474) covered.
	neededFrames := finalJobFramesCoveringUS(durationUS, fpsNum, fpsDen)
	assetsByID := make(map[string]FinalJobPlanAsset, len(assets))
	for _, asset := range assets {
		assetsByID[asset.AssetID] = asset
	}
	lastIndex, endFrame := -1, int64(0)
	for i := range segments {
		end := segments[i].TimelineStartFrame + segments[i].FrameCount
		if end > endFrame {
			lastIndex, endFrame = i, end
		}
	}
	// The master is rounded up to the video grid, so a whole-file source can
	// be exactly one frame short. Cap the trailing placement whose frame count
	// is certified/exact: earlier placements are deliberately looped by the
	// worker, while a container-rounded file (4.979s for 120 frames) must keep
	// the sub-frame hold it already carries. A real stock binding is a trailing
	// placement too: its raw range is immutable, but its FrameCount must not
	// ask the preparer for a frame past the bound file (the r25-r30 1441-frame
	// WINDOW_CERTIFICATION_FAILED failure).
	if lastIndex >= 0 {
		segment := &segments[lastIndex]
		if asset, ok := assetsByID[segment.AssetID]; ok {
			totalFrames := asset.FrameCount
			certified := totalFrames > 0
			if totalFrames <= 0 && asset.DurationUS > 0 {
				totalFrames = FinalJobFrameAtUS(asset.DurationUS, fpsNum, fpsDen)
				if totalFrames > 0 && FinalJobFrameStartUS(totalFrames, fpsNum, fpsDen) > asset.DurationUS {
					totalFrames--
				}
				certified = totalFrames > 0 && FinalJobFrameStartUS(totalFrames, fpsNum, fpsDen) == asset.DurationUS
			}
			sourceStartFrame := FinalJobFrameAtUS(segment.SourceInUS, fpsNum, fpsDen)
			if sourceFrames := totalFrames - sourceStartFrame; certified && sourceFrames > 0 && segment.FrameCount == sourceFrames+1 {
				segment.FrameCount = sourceFrames
				endFrame = segment.TimelineStartFrame + segment.FrameCount
			}
		}
	}
	if endFrame >= neededFrames {
		return segments, nil
	}
	if lastIndex < 0 || segments[lastIndex].TimelineStartFrame+segments[lastIndex].FrameCount != endFrame {
		return nil, fmt.Errorf("final_job V2 video has no trailing segment at frame %d", endFrame)
	}
	segment := &segments[lastIndex]
	if segment.StockPoolSlot {
		// The stock binding fixes the source range; the preparer cannot be
		// asked for a frame beyond it. A single frame past the bound file is
		// the muxer's final hold, exactly like the trailing prepared asset
		// below. More than one frame is a real timeline/audio mismatch and
		// stays fail-closed instead of silently looping/truncating.
		sourceStart := FinalJobFrameAtUS(segment.SourceInUS, fpsNum, fpsDen)
		sourceEnd := FinalJobFrameAtUS(segment.SourceInUS+segment.SourceDurationUS, fpsNum, fpsDen)
		if sourceFrames := sourceEnd - sourceStart; sourceFrames > 0 && segment.FrameCount == sourceFrames+1 {
			segment.FrameCount = sourceFrames
			endFrame = segment.TimelineStartFrame + segment.FrameCount
		}
		if neededFrames-endFrame <= 1 {
			return segments, nil
		}
		return nil, fmt.Errorf("final_job V2 trailing stock segment %q needs %d more frames than its bound source", segment.SegmentID, neededFrames-endFrame)
	}
	assetIndex := -1
	for i := range assets {
		if assets[i].AssetID == segment.AssetID {
			assetIndex = i
			break
		}
	}
	if assetIndex < 0 {
		return nil, fmt.Errorf("final_job V2 trailing segment %q has no source asset", segment.SegmentID)
	}
	asset := assets[assetIndex]
	totalFrames := asset.FrameCount
	if totalFrames <= 0 {
		totalFrames = FinalJobFrameAtUS(asset.DurationUS, fpsNum, fpsDen)
		if totalFrames > 0 && FinalJobFrameStartUS(totalFrames, fpsNum, fpsDen) > asset.DurationUS {
			totalFrames--
		}
	}
	sourceStartFrame := FinalJobFrameAtUS(segment.SourceInUS, fpsNum, fpsDen)
	missing := neededFrames - endFrame
	available := totalFrames - sourceStartFrame - segment.FrameCount
	if segment.SourceInUS+segment.SourceDurationUS < asset.DurationUS {
		// A concrete stock binding owns an immutable source window. For a
		// trailing non-stock clip, one extra frame is safe when the rendered
		// asset contains it: it covers only the AAC-rounded audio tail and does
		// not turn a short authored scene into a loop or a longer take.
		if _, stockBound := sourceLockedAssetIDs[segment.AssetID]; stockBound || missing > 1 {
			available = 0
		} else {
			available = min(available, int64(1))
		}
	}
	if available > 0 {
		extend := min(available, missing)
		segment.FrameCount += extend
		segment.SourceDurationUS = FinalJobFrameStartUS(sourceStartFrame+segment.FrameCount, fpsNum, fpsDen) - segment.SourceInUS
		if segment.SourceInUS+segment.SourceDurationUS > asset.DurationUS {
			return nil, fmt.Errorf("final_job V2 trailing segment %q frame completion exceeds source %q duration", segment.SegmentID, segment.AssetID)
		}
		missing -= extend
	}
	if missing == 0 {
		return segments, nil
	}
	if missing > 1 {
		return nil, fmt.Errorf("final_job V2 trailing segment %q needs %d more frames but source %q has no spare frames (required_end_frame=%d video_end_frame=%d source_in_us=%d source_duration_us=%d asset_duration_us=%d asset_frames=%d fps=%d/%d)", segment.SegmentID, missing, segment.AssetID, neededFrames, endFrame, segment.SourceInUS, segment.SourceDurationUS, asset.DurationUS, totalFrames, fpsNum, fpsDen)
	}
	// The trailing source is fully consumed. The local muxer can hold its last
	// frame, but the remote Master validates the timeline frame count against
	// the plan duration and rejects the one-frame hold. Absorb the frame in the
	// nearest earlier stock-pool placement: that segment has no bound source and
	// is looped by the Master, and shifting the trailing placements by one
	// frame keeps the track contiguous. Overlay windows keep their absolute
	// times, so the shift is at most one frame of A/V offset.
	for i := lastIndex - 1; i >= 0; i-- {
		if !segments[i].StockPoolSlot {
			continue
		}
		segments[i].FrameCount++
		for j := i + 1; j < len(segments); j++ {
			segments[j].TimelineStartFrame++
		}
		return segments, nil
	}
	// No earlier loopable placement exists. Runtime preparation is copy-only,
	// so no lane can clone the missing frame: keep the certified frame count
	// and let the muxer hold the final <1/24s. FinalJobValidateVideoCoverage
	// allows exactly this one-frame gap; asking the preparer for the frame
	// would end in window_past_source after the whole voiceover (ticket 12).
	//
	// A one-frame tail is the muxer's documented final-frame hold. Keep the
	// stock source range immutable and leave its track one frame short; the
	// coverage validator and remote plan contract both admit that bounded hold.
	if missing == 1 {
		return segments, nil
	}
	return nil, fmt.Errorf("final_job V2 trailing segment %q needs %d more frames but no earlier stock-pool placement can absorb them", segment.SegmentID, missing)
}

// FinalJobValidateVideoCoverage proves the sealed video track is either
// exactly as long as the frame-aligned audio timeline or exactly one frame
// short. That one frame is the hold the muxer owns: the audio master is
// rounded up to the video grid and the last source frame stays on screen for
// the final <1/24s. A larger gap would silently truncate the master, and an
// overrun would ask for frames the audio does not have; both stay fail-closed.
func FinalJobValidateVideoCoverage(plan FinalJobCompiledPlan) error {
	if plan.DurationUS <= 0 {
		return fmt.Errorf("final_job V2 video coverage requires a positive duration")
	}
	fpsNum, fpsDen := int64(plan.Output.FPSNum), int64(plan.Output.FPSDen)
	if fpsNum <= 0 || fpsDen <= 0 {
		output := FinalJobPlanOutputBlock()
		fpsNum, fpsDen = int64(output.FPSNum), int64(output.FPSDen)
	}
	neededFrames := finalJobFramesCoveringUS(plan.DurationUS, fpsNum, fpsDen)
	if neededFrames <= 0 {
		return fmt.Errorf("final_job V2 video coverage rounds to zero frames")
	}
	for trackIndex, track := range plan.VideoTracks {
		expectedStart := int64(0)
		for segmentIndex, segment := range track.Segments {
			if segment.TimelineStartFrame != expectedStart {
				return fmt.Errorf("video_tracks[%d].segments[%d]: timeline_start_frame %d does not continue frame %d", trackIndex, segmentIndex, segment.TimelineStartFrame, expectedStart)
			}
			if segment.FrameCount <= 0 {
				return fmt.Errorf("video_tracks[%d].segments[%d]: frame_count must be positive", trackIndex, segmentIndex)
			}
			expectedStart += segment.FrameCount
		}
		switch {
		case expectedStart > neededFrames:
			return fmt.Errorf("video_tracks[%d]: %d frames overrun the %d-frame audio timeline", trackIndex, expectedStart, neededFrames)
		case neededFrames-expectedStart > 1:
			return fmt.Errorf("video_tracks[%d]: %d frames leave a %d-frame gap before the %d-frame audio timeline (at most the final hold frame is allowed)", trackIndex, expectedStart, neededFrames-expectedStart, neededFrames)
		}
	}
	return nil
}
