package script

import (
	"context"
	"strings"
	"sync/atomic"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// finalJobCapabilityProbe is the same check the runner calls before it starts
// a final_job run (SetFinalJobCapabilityPreflight). Installing it here lets
// POST /api/script/preflight answer the question before the Master creates an
// attempt, instead of after TTS and overlays.
//
// It is a package-level setter because the remote adapter is built by the
// generation wiring, while the HTTP handler is built by the flow wiring; a
// constructor dependency would thread the adapter through both.
var finalJobCapabilityProbe atomic.Pointer[func(context.Context, scriptgen.GenerateRequest) error]

// SetFinalJobCapabilityProbe installs the process-wide capability probe. A nil
// function clears it (tests, and deployments that intentionally do not run
// final jobs).
func SetFinalJobCapabilityProbe(probe func(context.Context, scriptgen.GenerateRequest) error) {
	if probe == nil {
		finalJobCapabilityProbe.Store(nil)
		return
	}
	finalJobCapabilityProbe.Store(&probe)
}

// collectFinalJobCapabilities refuses a final_job payload whose execution
// policy the wired handoff cannot satisfy. It runs only when the handoff is
// wired; the unwired case is FINAL_JOB_HANDOFF_NOT_WIRED.
func collectFinalJobCapabilities(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	probe := finalJobCapabilityProbe.Load()
	if probe == nil {
		report.Warnings = append(report.Warnings,
			"FINAL_JOB_CAPABILITY_UNVERIFIED: this process has no remote capability probe wired; execution policy was not checked before submit")
		return
	}
	req, err := scriptgen.BuildGenerateRequest(env, "preflight-capability")
	if err != nil {
		// Ingress validation already rejected a body that cannot become a
		// request; never turn that into a second, differently worded 400.
		return
	}
	if err := (*probe)(ctx, req); err != nil {
		message := strings.TrimSpace(err.Error())
		if message == "" {
			message = "remote renderer reported no capable lane"
		}
		report.Errors = append(report.Errors,
			"FINAL_JOB_CAPABILITY_UNAVAILABLE: "+message+" — fix the execution policy (renderer/GPU/queue) before submit; the run would fail before producing a plan")
	}
}
