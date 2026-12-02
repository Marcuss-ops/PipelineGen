package script

import (
	"context"
	"log"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
)

// releaseFinalJobOneShotObjects deletes the object-store copies of assets the
// Master has consumed for good once the final job is SUCCEEDED. The final audio
// master (37–46 MB) is the canonical one-shot asset: the Master muxes it and
// nothing re-reads it. Shared inputs (source clips, overlay renders reused by
// other languages) are deliberately NOT deleted here — the TTL/LRU sweeper owns
// their lifecycle.
//
// Best-effort by contract: this runs after a successful job, and a cleanup call
// must never turn SUCCEEDED into FAILED.
func releaseFinalJobOneShotObjects(ctx context.Context, result *scriptgen.GenerateResult) {
	if result == nil || result.FinalAudio == nil {
		return
	}
	if !finaljob.FinalJobObjectStoreConfigured() {
		return
	}
	sha := strings.ToLower(strings.TrimSpace(result.FinalAudio.FinalAudioSHA256))
	if len(sha) != 64 {
		return
	}
	if err := finaljob.DeleteFinalJobObject(ctx, sha); err != nil {
		log.Printf("final_job: release final audio object %s: %v", sha, err)
	}
}
