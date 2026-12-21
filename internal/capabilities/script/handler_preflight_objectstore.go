package script

import (
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// collectFinalVideoObjectStoreGate is the SG-31/SG-47B fail-closed gate: a
// final_video request (final_job=true) whose Producer has no Object Store
// configured would, without this check, (a) publish every intermediate
// localized render to Drive instead of delivering only the final MP4, and
// (b) reject genuinely rendered clips at handoff time because certified-clip
// acceptance then demands a DriveFileID. Both failures surface only after
// LLM/TTS/render money is spent; a final_video preflight must refuse the
// payload here instead. Non-final payloads (scene assets, script-only) are
// unaffected: Drive publication remains their explicit contract.
func collectFinalVideoObjectStoreGate(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	if finaljob.FinalJobObjectStoreConfigured() {
		return
	}
	report.Errors = append(report.Errors, fmt.Sprintf(
		"OBJECTSTORE_NOT_CONFIGURED: final_video delivery (final_job=true) requires OBJECTSTORE_PUBLIC_URL on the Producer; without it intermediate renders are published to Drive and certified clips are rejected for a missing DriveFileID — configure the Object Store before submitting"))
}
