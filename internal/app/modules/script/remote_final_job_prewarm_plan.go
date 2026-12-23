package script

import (
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

// collectMediaPlanClipIDs returns every explicit clip asset referenced by the
// caller's media plan, in deterministic order and deduplicated. The prewarm
// used to skip these and only warm the speculative stock pool (TP-13).
func collectMediaPlanClipIDs(req scriptgen.GenerateRequest) []string {
	plan := req.MediaPlan
	seen := make(map[string]bool)
	ids := make([]string, 0, 32)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if plan.Intro != nil {
		for _, clip := range plan.Intro.Clips {
			add(clip.AssetID)
		}
		for _, id := range plan.Intro.CandidateAssetIDs {
			add(id)
		}
	}
	for _, post := range plan.PostSegments {
		for _, clip := range post.Clips {
			add(clip.AssetID)
		}
		for _, id := range post.CandidateAssetIDs {
			add(id)
		}
	}
	for _, assignment := range plan.Assignments {
		if strings.TrimSpace(assignment.Asset.ClipID) != "" {
			add(assignment.Asset.ClipID)
		}
		add(assignment.Asset.AssetID)
	}
	for _, source := range plan.Sources {
		add(source.AssetID)
	}
	return ids
}
