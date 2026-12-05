package model

import (
	"encoding/json"
	"fmt"
	"strings"
)

// A progressive micro-summary names a scene member, not an overlay item.
// PipelineGen renders one clip per plan item, so a sidecar with no item never
// reaches a clip. The host item below is the missing render unit: it owns the
// summary window (and therefore the artifact the final-job manifest accounts
// for) but carries no visual payload. RenderingGen expands the sidecar into
// the phrase layers and skips the host itself, so the host never draws twice.
const (
	// KindSummary is the composition-host kind. It is not an editorial overlay
	// and never appears in the planner's own output.
	KindSummary = "summary"
	// TemplateSummary is the host template. It is resolved by RenderingGen's
	// summary expansion, not by the normal template registry.
	TemplateSummary = "SUMMARY"
)

// editorialSummaryDocument is the subset of editorial_composition.v1 the host
// materializer needs. The full document is validated at the composition
// boundary; this decoder deliberately ignores the fields it does not use so a
// future additive field cannot make the host disappear.
type editorialSummaryDocument struct {
	SceneID string `json:"scene_id"`
	Members []struct {
		MemberID   string `json:"member_id"`
		Kind       string `json:"kind"`
		StartUS    int64  `json:"start_us"`
		DurationUS int64  `json:"duration_us"`
		Reveal     string `json:"reveal"`
	} `json:"members"`
}

// MaterializeEditorialSummaryItems appends one host item for every progressive
// summary sidecar that does not already name an item. It is idempotent: a
// composition whose member id already exists in the plan is left untouched, so
// calling it twice (for example after a localized-plan copy) cannot duplicate
// the clip.
//
// The host timing is the member's own window, which is the exact window the
// progressive reveal occupies. The composition window stays broader: the child
// plan is rebased by the render queue before RenderingGen sees it.
func MaterializeEditorialSummaryItems(plan *OverlayPlan) error {
	if plan == nil || !plan.EditorialCompositionsEnabled {
		return nil
	}
	existing := make(map[string]struct{}, len(plan.Items))
	for _, item := range plan.Items {
		existing[strings.TrimSpace(item.ID)] = struct{}{}
	}
	for index, raw := range plan.EditorialCompositions {
		var document editorialSummaryDocument
		if err := json.Unmarshal(raw, &document); err != nil {
			return fmt.Errorf("overlay plan: editorial composition %d: %w", index, err)
		}
		for _, member := range document.Members {
			if !strings.EqualFold(strings.TrimSpace(member.Kind), KindSummary) {
				continue
			}
			id := strings.TrimSpace(member.MemberID)
			if id == "" {
				return fmt.Errorf("overlay plan: editorial composition %d summary member has no id", index)
			}
			if member.StartUS < 0 || member.DurationUS <= 0 {
				return fmt.Errorf("overlay plan: editorial composition %d summary member %q has invalid timing", index, id)
			}
			if _, ok := existing[id]; ok {
				continue
			}
			plan.Items = append(plan.Items, OverlayItem{
				ID: id, SceneID: document.SceneID, Kind: KindSummary, TemplateID: TemplateSummary,
				StartUS: member.StartUS, DurationUS: member.DurationUS,
				StartMs: member.StartUS / 1000,
				EndMs:   (member.StartUS + member.DurationUS + 999) / 1000,
				Params:  map[string]any{"summary_host": true},
			})
			existing[id] = struct{}{}
		}
	}
	return nil
}
