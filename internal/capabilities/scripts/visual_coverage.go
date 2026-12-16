package scriptgeneration

// visual_coverage.go owns the post-TTS guard that a narration scene cannot
// request more video frames than its fixed clip binding contains (postmortem
// ticket 04). Preflight catches the deterministic word-budget case early; this
// guard uses the exact synthesized duration and runs before the scene's render
// is enqueued.

import (
	"fmt"
	"math"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
)

// visualCoverageToleranceMS is the single-frame final-frame hold the muxer is
// allowed to absorb (24 fps = 41.67 ms, rounded up to 42 ms). Two missing
// frames or more remain a hard error, matching FinalJobValidateVideoCoverage.
const visualCoverageToleranceMS int64 = 42

// ttsDurationMS converts a synthesized duration in seconds to the ceiling in
// milliseconds, so 62.001 s never rounds down into a passing 62.000 s window.
func ttsDurationMS(seconds float64) int64 {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0
	}
	return int64(math.Ceil(seconds * 1000))
}

// validateNarrationVisualCoverage rejects a scene whose exact TTS duration
// exceeds the fixed visual source window by more than one frame. Scenes whose
// visual is supplied by stock (or stock-marked clips / fixed media) are exempt.
func validateNarrationVisualCoverage(scene contract.Scene, audioDurationMS int64) error {
	if audioDurationMS <= 0 || scene.Stock != nil || scene.ExecutionMode.IsFixedMedia() {
		return nil
	}
	units := renderunits.RenderUnitsForScene(scene)
	if len(units) == 0 {
		return nil
	}
	var availableMS int64
	for _, unit := range units {
		if _, _, durationMS := renderunits.LocalizedRenderUnitWindow(unit); durationMS > 0 {
			availableMS += durationMS
		}
	}
	if availableMS <= 0 || audioDurationMS <= availableMS+visualCoverageToleranceMS {
		return nil
	}
	clipID := ""
	if clip := renderunits.PrimaryVisualClip(scene); clip != nil {
		clipID = clip.ID
	}
	return fmt.Errorf(
		"TTS_DURATION_EXCEEDS_CLIP_SOURCE: scene %q clip %q narration is %dms but bound source window covers only %dms (single-frame tolerance %dms); bind a certified stock_pool/stock_binding, add more clips, or split the scene",
		scene.ID, clipID, audioDurationMS, availableMS, visualCoverageToleranceMS)
}
