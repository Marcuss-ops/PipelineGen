package scriptgeneration

// final_job_video_identity.go owns the episode-level video identity decision
// (ticket 16 + 19). The packet-copy final job writes only the first fragment's
// decoder configuration, so every fragment of one episode must share ONE avcC.
// The decision is taken BEFORE any overlay render: a final-job episode that
// binds Master-owned stock cannot inspect those stock bytes, and stock and
// Clips Process publish them in the canonical libx264 lane, so the whole
// episode is locked to the canonical avcC. An all-rendered episode declares no
// requirement and lets the worker negotiate its certified lane from the bytes.

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// finalJobRequiredExtradataSHA256 returns the avcC every localized render of
// this run must carry, or "" when the episode does not pin one before render.
func finalJobRequiredExtradataSHA256(req contract.GenerateRequest) string {
	if !req.FinalJob {
		return ""
	}
	if len(req.StockBindings) > 0 || req.MediaMode == scriptpkg.MediaModeStockOnly {
		return kernelmedia.CanonicalVideoExtradataSHA256
	}
	return ""
}
