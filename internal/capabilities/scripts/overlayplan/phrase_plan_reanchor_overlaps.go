package overlayplan

import (
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func isPhraseChain(item capmodel.OverlayItem) bool {
	return strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindPhraseChain) ||
		strings.EqualFold(strings.TrimSpace(item.TemplateID), capmodel.TemplatePhraseChain) ||
		strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindMixedChain) ||
		strings.EqualFold(strings.TrimSpace(item.TemplateID), capmodel.TemplateMixedChain)
}

func isPhraseItem(item capmodel.OverlayItem) bool {
	return strings.EqualFold(strings.TrimSpace(item.Kind), "text_phrase") ||
		strings.EqualFold(strings.TrimSpace(item.TemplateID), "IMPORTANT_PHRASE")
}

func isNumericFactItem(item capmodel.OverlayItem) bool {
	switch strings.ToUpper(strings.TrimSpace(item.TemplateID)) {
	case "TIMELINE_DATE_CARD", "METRIC_STAT_CARD":
		return true
	}
	return strings.EqualFold(strings.TrimSpace(item.Kind), "number")
}

// isLayeredVisualItem reports full-canvas or asset-backed visuals. Maps and
// images deliberately share the canvas with phrase captions, so the text-card
// collision pass must not treat those overlaps as conflicts.
func isLayeredVisualItem(item capmodel.OverlayItem) bool {
	switch strings.TrimSpace(item.Kind) {
	case "map", "image", string(capmodel.KindEntityImage), string(capmodel.KindImagePopup), string(capmodel.KindProduct), string(capmodel.KindLogo):
		return true
	}
	return false
}

// resolveReanchoredPhraseOverlaps repairs visual collisions introduced when
// phrase windows are moved from the planner's provisional schedule onto the
// certified speech-word boundaries. Rust already resolves provisional item
// windows; this second pass is needed because certified reanchoring happens in
// Go after the Rust overlap phase.
func resolveReanchoredPhraseOverlaps(plan *capmodel.OverlayPlan) {
	if plan == nil || len(plan.Items) < 2 {
		return
	}
	items := plan.Items
	// A metric card that repeats a number already visible in an overlapping
	// date card adds no information (for example "28" under "June 28").
	dropNumericDuplicate := make([]bool, len(items))
	for dateIndex, date := range items {
		if date.TemplateID != "TIMELINE_DATE_CARD" {
			continue
		}
		dateTokens := make(map[string]struct{})
		for _, token := range strings.Fields(strings.ToLower(date.Text)) {
			token = strings.Trim(token, ".,;:!?()[]{}\"'“”‘’")
			dateTokens[token] = struct{}{}
		}
		for metricIndex, metric := range items {
			if metricIndex == dateIndex || metric.TemplateID != "METRIC_STAT_CARD" || metric.SceneID != date.SceneID {
				continue
			}
			if date.StartUSValue() >= metric.EndUSValue() || metric.StartUSValue() >= date.EndUSValue() {
				continue
			}
			metricTokens := strings.Fields(strings.ToLower(metric.Text))
			if len(metricTokens) == 1 {
				metricToken := strings.Trim(metricTokens[0], ".,;:!?()[]{}\"'“”‘’")
				if _, contained := dateTokens[metricToken]; contained {
					dropNumericDuplicate[metricIndex] = true
				}
			}
		}
	}
	filteredItems := make([]capmodel.OverlayItem, 0, len(items))
	for index, item := range items {
		if !dropNumericDuplicate[index] {
			filteredItems = append(filteredItems, item)
		}
	}
	items = filteredItems
	// Timeline dates carry a long editorial hold and must not be shortened by
	// a later metric card. Serialize any overlapping metrics after the date,
	// preserving their authored order and duration. The overlap resolver below
	// can then apply its normal collision rules to the resulting windows.
	for _, date := range items {
		if date.TemplateID != "TIMELINE_DATE_CARD" {
			continue
		}
		cursor := date.EndUSValue()
		for metricIndex := range items {
			metric := items[metricIndex]
			if metric.TemplateID != "METRIC_STAT_CARD" || metric.SceneID != date.SceneID {
				continue
			}
			if date.StartUSValue() >= metric.EndUSValue() || metric.StartUSValue() >= date.EndUSValue() {
				continue
			}
			duration := metric.EndUSValue() - metric.StartUSValue()
			if duration <= 0 {
				continue
			}
			if metric.StartUSValue() < cursor {
				setPhraseWindow(&items[metricIndex], cursor, duration)
			}
			cursor = items[metricIndex].EndUSValue()
		}
	}
	// A numeric fact can keep its original timing when its tail merely touches a
	// phrase's certified speech window. Trim that tail to the next phrase start
	// if at least 600 ms remains readable; otherwise normal priority admission
	// keeps the numeric fact and drops the colliding phrase.
	for i := range items {
		if !isNumericFactItem(items[i]) {
			continue
		}
		start, end := items[i].StartUSValue(), items[i].EndUSValue()
		for j := range items {
			if i == j || !isPhraseItem(items[j]) || (items[i].SceneID != "" && items[j].SceneID != items[i].SceneID) {
				continue
			}
			phraseStart, phraseEnd := items[j].StartUSValue(), items[j].EndUSValue()
			if start < phraseStart && phraseStart < end && phraseEnd > start {
				trimmed := phraseStart - start
				if trimmed >= 600_000 {
					setPhraseWindow(&items[i], start, trimmed)
					end = phraseStart
				}
			}
			if phraseStart < start && start < phraseEnd && phraseEnd > end {
				trimmed := start - phraseStart
				if trimmed >= 600_000 {
					setPhraseWindow(&items[j], phraseStart, trimmed)
				}
			}
		}
	}

	priority := func(item capmodel.OverlayItem) (int, float64, int64, string) {
		if isNumericFactItem(item) {
			return 500, 0, item.EndUSValue() - item.StartUSValue(), item.ID
		}
		role, _ := item.Params["editorial_role"].(string)
		rank := 200
		switch strings.TrimSpace(role) {
		case "scene_title":
			rank = 400
		case "chapter_bullet":
			rank = 350
		case "scene_bullet":
			rank = 300
		}
		score, _ := item.Params["priority"].(float64)
		return rank, score, item.EndUSValue() - item.StartUSValue(), item.ID
	}
	indices := make([]int, len(items))
	for i := range indices {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		a, b := items[indices[i]], items[indices[j]]
		ar, as, ad, aid := priority(a)
		br, bs, bd, bid := priority(b)
		if ar != br {
			return ar > br
		}
		if as != bs {
			return as > bs
		}
		if ad != bd {
			return ad > bd
		}
		if a.StartUSValue() != b.StartUSValue() {
			return a.StartUSValue() < b.StartUSValue()
		}
		return aid < bid
	})
	keep := make(map[int]bool, len(items))
	accepted := make([]int, 0, len(items))
	for _, index := range indices {
		item := items[index]
		conflict := false
		for _, priorIndex := range accepted {
			prior := items[priorIndex]
			if isLayeredVisualItem(item) || isLayeredVisualItem(prior) {
				continue
			}
			if item.StartUSValue() < prior.EndUSValue() && prior.StartUSValue() < item.EndUSValue() {
				if isNumericFactItem(item) && isNumericFactItem(prior) {
					// Numeric cards are independently grounded, but two long
					// minimum holds can cover the same spoken interval. Preserve
					// both when the earlier card keeps a readable 600 ms window.
					if item.StartUSValue() >= prior.StartUSValue() {
						trimmed := item.StartUSValue() - prior.StartUSValue()
						if trimmed >= 600_000 {
							setPhraseWindow(&items[priorIndex], prior.StartUSValue(), trimmed)
							continue
						}
					} else {
						trimmed := prior.StartUSValue() - item.StartUSValue()
						if trimmed >= 600_000 {
							setPhraseWindow(&item, item.StartUSValue(), trimmed)
							continue
						}
					}
				}
				if !isPhraseItem(item) && !isPhraseItem(prior) {
					continue
				}
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		keep[index] = true
		accepted = append(accepted, index)
	}
	if len(keep) == len(items) {
		plan.Items = items
		return
	}
	filtered := make([]capmodel.OverlayItem, 0, len(keep))
	for i, item := range items {
		if keep[i] {
			filtered = append(filtered, item)
		}
	}
	plan.Items = filtered
	plan.Intake.RecordStage("reanchored_overlap", len(items), len(filtered))
}
