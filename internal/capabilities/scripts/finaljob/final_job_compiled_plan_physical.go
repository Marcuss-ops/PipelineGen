package finaljob

import (
	"fmt"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// finalJobPhysicalExtent is the WHOLE-FILE extent of one source. It is the
// fact that separates "the cut ends here" from "the file ends here": the
// selected window lives in the base segment, this lives in the asset, and the
// composer may extend a one-frame tail only inside it (r4aa).
type finalJobPhysicalExtent struct {
	DurationUS int64
	FrameCount int64
}

// FrameDurationUS is the exact source span of one output frame.
func (e finalJobPhysicalExtent) FrameDurationUS(fpsNum, fpsDen int64) int64 {
	return kerneljob.FrameDurationUSAtFPS(1, fpsNum, fpsDen)
}

// EndUS is the last admissible source end of the file: the certified frame
// count when it exists, otherwise the reported duration.
func (e finalJobPhysicalExtent) EndUS(fpsNum, fpsDen int64) int64 {
	end := e.DurationUS
	if e.FrameCount > 0 {
		if frameEnd := kerneljob.FrameDurationUSAtFPS(e.FrameCount, fpsNum, fpsDen); frameEnd > end {
			end = frameEnd
		}
	}
	return end
}

// finalJobPhysicalAssetsFromRegistry describes every scene's source by its
// physical extent. Stock scenes are skipped: their window is a binding the
// Master packet-copies, never something the Producer extends.
func finalJobPhysicalAssetsFromRegistry(scenes []FinalJobRemoteScene, assets *finalJobPlanAssets) (map[string]finalJobPhysicalExtent, error) {
	physical := make(map[string]finalJobPhysicalExtent, len(scenes))
	if assets != nil {
		for _, asset := range assets.items {
			physical[asset.AssetID] = finalJobPhysicalExtent{DurationUS: asset.DurationUS, FrameCount: asset.FrameCount}
		}
	}
	for _, scene := range scenes {
		if scene.StockPoolSlot || scene.Stock == nil {
			continue
		}
		asset := scene.Stock
		assetID := FinalJobStringValue(asset["asset_id"])
		if assetID == "" {
			continue
		}
		durationUS := finalJobInt64(asset["duration_us"])
		if durationUS <= 0 {
			durationUS = finalJobInt64(asset["duration_ms"]) * 1000
		}
		frameCount := finalJobInt64(asset["frame_count"])
		if durationUS <= 0 && frameCount <= 0 {
			continue
		}
		prior, ok := physical[assetID]
		if !ok {
			physical[assetID] = finalJobPhysicalExtent{DurationUS: durationUS, FrameCount: frameCount}
			continue
		}
		if err := finalJobPhysicalFactsAgree(
			finalJobAssetPhysicalFacts{DurationUS: prior.DurationUS, FrameCount: prior.FrameCount, AssetKey: "plan_asset_registry"},
			finalJobAssetPhysicalFacts{DurationUS: durationUS, FrameCount: frameCount, AssetKey: "scene:" + scene.SceneID},
		); err != nil {
			return nil, fmt.Errorf("%w: asset %q %v: prior{duration_us=%d frame_count=%d origin=plan_asset_registry} current{duration_us=%d frame_count=%d origin=%s}",
				ErrFinalJobAssetIntegrity, assetID, err, prior.DurationUS, prior.FrameCount, durationUS, frameCount, "scene:"+scene.SceneID)
		}
	}
	return physical, nil
}
