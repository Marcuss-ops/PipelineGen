package overlayplan

import (
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

const (
	// timelineDateCardTemplate and metricStatCardTemplate are the two typed
	// numeric card templates the reanchored overlap pass reasons about.
	timelineDateCardTemplate = "TIMELINE_DATE_CARD"
	metricStatCardTemplate   = "METRIC_STAT_CARD"
	// phraseReadableWindowUS is the shortest hold worth keeping for either a
	// phrase or a numeric card; shorter date/metric flashes are not readable.
	phraseReadableWindowUS = numericCardMinimumHoldUS
	// reanchoredTokenCutset is the punctuation trimmed off a card token
	// before the duplicate-number comparison ("June 28," matches "28").
	reanchoredTokenCutset = ".,;:!?()[]{}\"'“”‘’"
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
	case timelineDateCardTemplate, metricStatCardTemplate:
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

// windowsOverlap reports whether two items occupy the same spoken interval.
func windowsOverlap(a, b capmodel.OverlayItem) bool {
	return a.StartUSValue() < b.EndUSValue() && b.StartUSValue() < a.EndUSValue()
}

// cardTokens lowercases a card's text into its punctuation-trimmed tokens.
func cardTokens(text string) map[string]struct{} {
	tokens := make(map[string]struct{})
	for _, token := range strings.Fields(strings.ToLower(text)) {
		tokens[strings.Trim(token, reanchoredTokenCutset)] = struct{}{}
	}
	return tokens
}

// singleToken returns the only punctuation-trimmed token of a card's text.
func singleToken(text string) (string, bool) {
	tokens := strings.Fields(strings.ToLower(text))
	if len(tokens) != 1 {
		return "", false
	}
	return strings.Trim(tokens[0], reanchoredTokenCutset), true
}

// resolveReanchoredPhraseOverlaps repairs visual collisions introduced when
// phrase windows are moved from the planner's provisional schedule onto the
// certified speech-word boundaries. Rust already resolves provisional item
// windows; this second pass is needed because certified reanchoring happens in
// Go after the Rust overlap phase.
//
// It is a sequence of named passes — no duplicated-window dropping, numeric
// serialization, tail trimming, then priority admission — so each rule can be
// read (and tested) on its own.
func resolveReanchoredPhraseOverlaps(plan *capmodel.OverlayPlan) {
	resolveReanchoredPhraseOverlapsWithinBounds(plan, nil)
}

func resolveReanchoredPhraseOverlapsWithinBounds(plan *capmodel.OverlayPlan, sceneEnds map[string]int64) {
	if plan == nil || len(plan.Items) == 0 {
		return
	}
	// Deduplicate facts while the original semantic windows are still intact.
	// Serializing a cumulative chain first can move its leaves apart and hide
	// the overlap that proves a date is already present in a phrase/card.
	items := dropDuplicatedNumericFacts(plan.Items)
	serializeExactWindowMixedChainSegments(items, plan.FPSNum, plan.FPSDen)
	plan.Items = items
	// Word-boundary reanchoring runs after the initial numeric safety pass and
	// can move adjacent date cards onto the same millisecond. Re-serialize the
	// final date windows here, after those moves, before the seal sees them.
	serializeDateCards(plan)
	items = plan.Items
	serializeMetricsAfterDates(items)
	items = clipNumericCardsToScene(items, sceneEnds)
	trimNumericTailsAtPhraseEntrances(items)
	kept := acceptReanchoredOverlapsByPriority(items)
	if len(kept) == len(items) {
		plan.Items = items
		return
	}
	plan.Items = kept
	plan.Intake.RecordStage("reanchored_overlap", len(items), len(kept))
}

// serializeExactWindowMixedChainSegments preserves every leaf when the Rust
// planner emits multiple phrase or mixed-chain segments on the exact same
// window. A shared anchor is not a sequence: cumulative snapshot renderers
// need a settled frame before the next segment starts. Keep planner order and
// divide the original window evenly on the frame grid; phrase leaves still
// receive the normal readable-hold validation.
func serializeExactWindowMixedChainSegments(items []capmodel.OverlayItem, fpsNum, fpsDen int) {
	guardUS := int64(1_000) // millisecond seal resolution when FPS is unspecified
	if fpsNum > 0 && fpsDen > 0 {
		guardUS = (1_000_000*int64(fpsDen) + int64(fpsNum) - 1) / int64(fpsNum)
	}
	for itemIndex := range items {
		item := &items[itemIndex]
		if !isPhraseChain(*item) {
			continue
		}
		segments, ok := item.Segments()
		if !ok || len(segments) < 2 {
			continue
		}
		changed := false
		for start := 0; start < len(segments); {
			end := start + 1
			first := segments[start]
			for end < len(segments) && segments[end].StartUS == first.StartUS && segments[end].DurationUS == first.DurationUS {
				end++
			}
			count := end - start
			available := first.DurationUS - int64(count-1)*guardUS
			if count > 1 && available > 0 && available/int64(count) >= minimumPhraseHoldUS {
				cursor := first.StartUS
				baseSpan := available / int64(count)
				extraUS := available % int64(count)
				for index := start; index < end; index++ {
					span := baseSpan
					if int64(index-start) < extraUS {
						span++
					}
					segments[index].StartUS = cursor
					segments[index].DurationUS = span
					cursor += span + guardUS
				}
				changed = true
			}
			start = end
		}
		if changed {
			item.SetChainSegments(segments)
			item.RenderKey = ""
		}
	}
}

// clipNumericCardsToScene keeps a safety-extended date or metric inside its
// owning scene. If the scene cannot offer the 1.8s readable floor, omit that
// card; a card that bleeds into the next scene can suppress otherwise valid
// overlays there and confuse the narration.
func clipNumericCardsToScene(items []capmodel.OverlayItem, sceneEnds map[string]int64) []capmodel.OverlayItem {
	if len(sceneEnds) == 0 || len(items) == 0 {
		return items
	}
	kept := make([]capmodel.OverlayItem, 0, len(items))
	for _, item := range items {
		if !isNumericFactItem(item) {
			kept = append(kept, item)
			continue
		}
		endBound := sceneEnds[strings.TrimSpace(item.SceneID)]
		start, end := item.StartUSValue(), item.EndUSValue()
		if endBound <= 0 || end <= endBound {
			kept = append(kept, item)
			continue
		}
		if start >= endBound || endBound-start < numericCardMinimumHoldUS {
			continue
		}
		setPhraseWindow(&item, start, endBound-start)
		kept = append(kept, item)
	}
	return kept
}

// dropDuplicatedNumericFacts drops a metric card that repeats a number already
// visible in an overlapping date card (for example "28" under "June 28"): it
// adds no information.
func dropDuplicatedNumericFacts(items []capmodel.OverlayItem) []capmodel.OverlayItem {
	for itemIndex := range items {
		item := &items[itemIndex]
		segments, ok := item.Segments()
		if !ok || len(segments) < 2 {
			continue
		}
		drop := make([]bool, len(segments))
		for dateIndex, date := range segments {
			if !isNumericDateSegment(date) {
				continue
			}
			dateTokens := cardTokens(date.Text)
			for otherIndex, other := range segments {
				if otherIndex == dateIndex || drop[dateIndex] || !chainSegmentsOverlap(date, other) {
					continue
				}
				if isPhraseSegment(other) && containsCardTokens(cardTokens(other.Text), dateTokens) {
					drop[dateIndex] = true
					continue
				}
				if isNumericDateSegment(other) {
					otherTokens := cardTokens(other.Text)
					if len(otherTokens) > len(dateTokens) || (len(otherTokens) == len(dateTokens) && otherIndex < dateIndex) {
						if containsCardTokens(otherTokens, dateTokens) {
							drop[dateIndex] = true
						}
					}
				}
			}
			for metricIndex, metric := range segments {
				if metricIndex == dateIndex || drop[metricIndex] || !isNumericMetricSegment(metric) {
					continue
				}
				if !chainSegmentsOverlap(date, metric) {
					continue
				}
				if token, ok := singleToken(metric.Text); ok {
					if _, contained := dateTokens[token]; contained {
						drop[metricIndex] = true
					}
				}
			}
		}
		filteredSegments := make([]capmodel.ChainSegment, 0, len(segments))
		for index, segment := range segments {
			if !drop[index] {
				filteredSegments = append(filteredSegments, segment)
			}
		}
		if len(filteredSegments) == len(segments) {
			continue
		}
		if len(filteredSegments) >= 2 {
			item.SetChainSegments(filteredSegments)
			continue
		}
		if len(filteredSegments) == 1 {
			*item = standaloneChainSegment(*item, filteredSegments[0])
		}
	}
	drop := make([]bool, len(items))
	for dateIndex, date := range items {
		if date.TemplateID != timelineDateCardTemplate {
			continue
		}
		dateTokens := cardTokens(date.Text)
		for metricIndex, metric := range items {
			if metricIndex == dateIndex || metric.TemplateID != metricStatCardTemplate || metric.SceneID != date.SceneID {
				continue
			}
			if !windowsOverlap(date, metric) {
				continue
			}
			if token, ok := singleToken(metric.Text); ok {
				if _, contained := dateTokens[token]; contained {
					drop[metricIndex] = true
				}
			}
		}
	}
	filtered := make([]capmodel.OverlayItem, 0, len(items))
	for index, item := range items {
		if !drop[index] {
			filtered = append(filtered, item)
		}
	}
	return dropDateCardsContainedByVisibleText(filtered)
}

// dropDateCardsContainedByVisibleText removes a date card when an overlapping
// phrase already displays every token from that date, or when a richer date
// card already contains the same date. It prevents a standalone “2022” card
// from being layered over “autunno del 2022” and removes a bare year card
// when the same interval already has “dicembre 2026”.
func dropDateCardsContainedByVisibleText(items []capmodel.OverlayItem) []capmodel.OverlayItem {
	if len(items) < 2 {
		return items
	}
	drop := make([]bool, len(items))
	for dateIndex, date := range items {
		if !strings.EqualFold(strings.TrimSpace(date.TemplateID), timelineDateCardTemplate) {
			continue
		}
		tokens := cardTokens(date.Text)
		if len(tokens) == 0 {
			continue
		}
		for otherIndex, other := range items {
			if otherIndex == dateIndex || drop[dateIndex] || date.SceneID != other.SceneID || !windowsOverlap(date, other) {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(other.TemplateID), timelineDateCardTemplate) {
				otherTokens := cardTokens(other.Text)
				if len(otherTokens) < len(tokens) || (len(otherTokens) == len(tokens) && otherIndex > dateIndex) || !containsCardTokens(otherTokens, tokens) {
					continue
				}
				drop[dateIndex] = true
				continue
			}
			if isPhraseItem(other) && containsCardTokens(cardTokens(other.Text), tokens) {
				drop[dateIndex] = true
				continue
			}
			segments, ok := other.Segments()
			if !ok {
				continue
			}
			for _, segment := range segments {
				if !isPhraseSegment(segment) || segment.StartUS >= date.EndUSValue() || date.StartUSValue() >= segment.StartUS+segment.DurationUS {
					continue
				}
				if containsCardTokens(cardTokens(segment.Text), tokens) {
					drop[dateIndex] = true
					break
				}
			}
		}
	}
	filtered := make([]capmodel.OverlayItem, 0, len(items))
	for index, item := range items {
		if !drop[index] {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func containsCardTokens(container, contained map[string]struct{}) bool {
	if len(container) == 0 || len(contained) == 0 {
		return false
	}
	for token := range contained {
		if _, ok := container[token]; !ok {
			return false
		}
	}
	return true
}

func standaloneChainSegment(parent capmodel.OverlayItem, segment capmodel.ChainSegment) capmodel.OverlayItem {
	parent.Kind = segment.Kind
	parent.TemplateID = segment.TemplateID
	parent.PresetID = segment.PresetID
	parent.MotionID = segment.MotionID
	parent.MotionParams = segment.MotionParams
	parent.Text = segment.Text
	parent.StartUS = segment.StartUS
	parent.DurationUS = segment.DurationUS
	parent.StartMs = segment.StartUS / 1000
	parent.EndMs = (segment.StartUS + segment.DurationUS + 999) / 1000
	parent.Style = segment.Style
	parent.Params = segment.Params
	parent.ChainSegments = nil
	parent.RenderKey = ""
	return parent
}

func isNumericDateSegment(segment capmodel.ChainSegment) bool {
	return strings.EqualFold(strings.TrimSpace(segment.TemplateID), timelineDateCardTemplate)
}

func isNumericMetricSegment(segment capmodel.ChainSegment) bool {
	return strings.EqualFold(strings.TrimSpace(segment.TemplateID), metricStatCardTemplate)
}

func chainSegmentsOverlap(a, b capmodel.ChainSegment) bool {
	return a.StartUS < b.StartUS+b.DurationUS && b.StartUS < a.StartUS+a.DurationUS
}

// serializeMetricsAfterDates serializes an overlapping metric card after its
// date card. A timeline date carries a long editorial hold and must not be
// shortened by a later metric; the authored order and duration are preserved
// and the reconciled windows are then admitted by the normal collision rules.
func serializeMetricsAfterDates(items []capmodel.OverlayItem) {
	for _, date := range items {
		if date.TemplateID != timelineDateCardTemplate {
			continue
		}
		cursor := date.EndUSValue()
		for metricIndex := range items {
			metric := items[metricIndex]
			if metric.TemplateID != metricStatCardTemplate || metric.SceneID != date.SceneID {
				continue
			}
			if !windowsOverlap(date, metric) {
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
}

// trimNumericTailsAtPhraseEntrances keeps a numeric fact at its authored
// timing when its tail merely touches a phrase's certified speech window: the
// tail is trimmed to the next phrase start when the remaining hold stays
// readable. Otherwise the normal priority admission keeps the numeric fact and
// drops the colliding phrase.
func trimNumericTailsAtPhraseEntrances(items []capmodel.OverlayItem) {
	for i := range items {
		if !isNumericFactItem(items[i]) {
			continue
		}
		start, end := items[i].StartUSValue(), items[i].EndUSValue()
		for j := range items {
			end = trimNumericTailAtPhrase(items, i, j, start, end)
		}
	}
}

// trimNumericTailAtPhrase applies one numeric/phrase pair of the tail pass and
// returns the fact's (possibly trimmed) end. The end carries across pairs
// because a second phrase may start exactly where the trimmed tail ends.
func trimNumericTailAtPhrase(items []capmodel.OverlayItem, i, j int, start, end int64) int64 {
	if i == j || !isPhraseItem(items[j]) || (items[i].SceneID != "" && items[j].SceneID != items[i].SceneID) {
		return end
	}
	phraseStart, phraseEnd := items[j].StartUSValue(), items[j].EndUSValue()
	if start < phraseStart && phraseStart < end && phraseEnd > start {
		if trimmed := phraseStart - start; trimmed >= phraseReadableWindowUS {
			setPhraseWindow(&items[i], start, trimmed)
			end = phraseStart
		}
	}
	if phraseStart < start && start < phraseEnd && phraseEnd > end {
		if trimmed := start - phraseStart; trimmed >= phraseReadableWindowUS {
			setPhraseWindow(&items[j], phraseStart, trimmed)
		}
	}
	return end
}

// acceptReanchoredOverlapsByPriority admits cards in priority order and drops
// every card that still collides with an already admitted one.
func acceptReanchoredOverlapsByPriority(items []capmodel.OverlayItem) []capmodel.OverlayItem {
	indices := make([]int, len(items))
	for i := range indices {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		return reanchoredOverlapSortLess(items[indices[i]], items[indices[j]])
	})
	keep := make(map[int]bool, len(items))
	accepted := make([]int, 0, len(items))
	for _, index := range indices {
		if reanchoredOverlapConflicts(items, index, accepted) {
			continue
		}
		keep[index] = true
		accepted = append(accepted, index)
	}
	if len(keep) == len(items) {
		return items
	}
	filtered := make([]capmodel.OverlayItem, 0, len(keep))
	for i, item := range items {
		if keep[i] {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// reanchoredOverlapConflicts reports whether the candidate card still collides
// with an already admitted one. A layered visual never conflicts, two long
// numeric holds are preserved by trimming, and two cards of which neither is a
// phrase are admitted together.
func reanchoredOverlapConflicts(items []capmodel.OverlayItem, index int, accepted []int) bool {
	item := items[index]
	for _, priorIndex := range accepted {
		prior := items[priorIndex]
		if isLayeredVisualItem(item) || isLayeredVisualItem(prior) {
			continue
		}
		if !windowsOverlap(item, prior) {
			continue
		}
		if trimLongNumericOverlap(&item, &items[priorIndex]) {
			continue
		}
		if !isPhraseItem(item) && !isPhraseItem(prior) {
			continue
		}
		return true
	}
	return false
}

// trimLongNumericOverlap preserves two independently grounded numeric cards
// that cover the same spoken interval when the later card still keeps the
// minimum readable hold. It reports whether the pair was handled: the caller
// then skips the phrase-conflict test for this prior card. The candidate is
// passed as a copy so a trimmed window still applies to the remaining pairs of
// the same admission, exactly as the inline pass did.
func trimLongNumericOverlap(item, prior *capmodel.OverlayItem) bool {
	if !isNumericFactItem(*item) || !isNumericFactItem(*prior) {
		return false
	}
	if item.StartUSValue() >= prior.StartUSValue() {
		if trimmed := item.StartUSValue() - prior.StartUSValue(); trimmed >= phraseReadableWindowUS {
			setPhraseWindow(prior, prior.StartUSValue(), trimmed)
			return true
		}
		return false
	}
	if trimmed := prior.StartUSValue() - item.StartUSValue(); trimmed >= phraseReadableWindowUS {
		setPhraseWindow(item, item.StartUSValue(), trimmed)
		return true
	}
	return false
}

// reanchoredOverlapPriority ranks overlapping cards: a numeric fact outranks
// every text card, then the authored editorial role, then the longer hold.
func reanchoredOverlapPriority(item capmodel.OverlayItem) (rank int, score float64, durationUS int64, id string) {
	durationUS = item.EndUSValue() - item.StartUSValue()
	if isNumericFactItem(item) {
		return 500, 0, durationUS, item.ID
	}
	role, _ := item.Params["editorial_role"].(string)
	rank = 200
	switch strings.TrimSpace(role) {
	case "scene_title":
		rank = 400
	case "chapter_bullet":
		rank = 350
	case "scene_bullet":
		rank = 300
	}
	score, _ = item.Params["priority"].(float64)
	return rank, score, durationUS, item.ID
}

// reanchoredOverlapSortLess orders cards by descending priority, then by
// descending score and hold, then by authored start, then by ID.
func reanchoredOverlapSortLess(a, b capmodel.OverlayItem) bool {
	ar, as, ad, aid := reanchoredOverlapPriority(a)
	br, bs, bd, bid := reanchoredOverlapPriority(b)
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
}
