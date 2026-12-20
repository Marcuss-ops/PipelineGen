package script

import (
	"context"
	"encoding/json"
	"fmt"
	kgdigest "github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// collectPreflightFrameGate compiles all declared video windows against the
// catalog's measured certificates. Missing measurements are explicit Gate1
// violations; duration is never converted into a guessed frame count.
func (h *HandlerGenerate) collectPreflightFrameGate(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, reqs []scriptpkg.ClipRequirement, report *preflightReport) {
	if h == nil || h.preflightAssets == nil || len(reqs) == 0 {
		return
	}
	raw, _ := json.Marshal(env)
	plan := framegate.Plan{Revision: "preflight:" + kgdigest.SHA256Bytes(raw)}
	certs := make(map[string]framegate.MediaCertificate)
	for _, req := range reqs {
		fact, found, err := h.preflightAssets.PreflightAssetFacts(ctx, req.ClipID)
		if err != nil || !found || !strings.EqualFold(strings.TrimSpace(fact.MediaType), "video") {
			continue
		}
		certs[req.ClipID] = framegate.MediaCertificate{AssetID: req.ClipID, SHA256: fact.ContentSHA256,
			FPS: framegate.FPS{Num: fact.FPSNum, Den: fact.FPSDen}, FrameCount: fact.FrameCount,
			DurationMS: fact.StreamDurationMS}
		windows := req.Windows
		if len(windows) == 0 {
			scenes := req.Scenes
			if len(scenes) == 0 {
				scenes = []string{req.ClipID}
			}
			for _, scene := range scenes {
				windows = append(windows, scriptpkg.ClipRequirementWindow{SceneID: scene, StartMS: req.StartMS, DurationMS: req.DurationMS})
			}
		}
		for _, window := range windows {
			p := framegate.Placement{SceneID: window.SceneID, ClipID: req.ClipID, SourceInMS: window.StartMS}
			if window.DurationMS > 0 {
				p.SourceOutMS = window.StartMS + window.DurationMS
				p.DurationMS = window.DurationMS
				p.Resolved = true
			} else {
				p.TTSDependent = true
			}
			plan.Placements = append(plan.Placements, p)
		}
	}
	if len(plan.Placements) == 0 {
		return
	}
	verdict := framegate.Gate1(plan, certs)
	report.FrameGate = &verdict
	for _, v := range verdict.Violations {
		report.Errors = append(report.Errors, fmt.Sprintf("framegate %s: %s", v.Code, v.Error()))
	}
}
