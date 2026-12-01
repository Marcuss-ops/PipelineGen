package overlayplan

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"unicode"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

const minimumPhraseHoldUS int64 = 850_000

// materializeExplicitPhraseRequests restores only the operator-authored phrase
// surfaces that the semantic planner omitted. Their timestamps come from the
// certified word timing, and their text must already be present in the
// language-specific scene annotations. It never invents or estimates copy.
func materializeExplicitPhraseRequests(plan *capmodel.OverlayPlan, result *contract.GenerateResult, language contract.Language, limit int, sceneCaps ...int) {
	if plan == nil || result == nil {
		return
	}
	limit = capabilityoverlay.EffectivePhraseOverlayLimit(limit)
	counts := make(map[string][2]int) // all, short; long is derived
	phraseCount := 0
	for _, item := range plan.Items {
		if isPhraseItem(item) {
			counts[item.SceneID] = addPhraseCount(counts[item.SceneID], item.Text)
			phraseCount++
		}
		segments, ok := item.Segments()
		if !ok {
			continue
		}
		for _, segment := range segments {
			if isPhraseSegment(segment) {
				counts[item.SceneID] = addPhraseCount(counts[item.SceneID], segment.Text)
				phraseCount++
			}
		}
	}
	if phraseCount >= limit {
		return
	}
	timings := make(map[string]capabilityaudio.SceneSpeechTiming, len(result.SceneSpeechTimings))
	for _, timing := range result.SceneSpeechTimings {
		timings[timing.SceneID] = timing
	}
	var template *capmodel.OverlayItem
	for index := range plan.Items {
		if isPhraseItem(plan.Items[index]) {
			copy := plan.Items[index]
			template = &copy
			break
		}
	}
	for _, scene := range result.Scenes {
		if phraseCount >= limit {
			return
		}
		annotation := annotationsForLanguage(scene, language, result.SourceLanguage)
		timing, hasTiming := timings[scene.ID]
		if annotation == nil || !hasTiming || len(timing.Words) == 0 {
			continue
		}
		baseUS := int64(0)
		if len(timing.Phrases) > 0 {
			baseUS = timing.Phrases[0].TimelineStartUS
		} else {
			for _, resolved := range result.ResolvedScenes {
				if resolved.ID == scene.ID {
					baseUS = resolved.TimelineStartUS
					break
				}
			}
		}
		for _, phrase := range annotation.ImportantPhrases {
			if phraseCount >= limit {
				return
			}
			if phraseCapsFull(counts[scene.ID], sceneCaps) {
				break
			}
			text := strings.TrimSpace(phrase.Text)
			if text == "" || phrase.Score < 0.999 {
				continue
			}
			key := phraseKey(text)
			if phraseAlreadyInScene(plan.Items, scene.ID, key) {
				continue
			}
			if phraseCapsFull(counts[scene.ID], sceneCaps) {
				continue
			}
			startUS, endUS, err := locateTimedSurface(timing.Words, text, 0)
			if err != nil || endUS <= startUS {
				continue
			}
			startUS += baseUS
			endUS += baseUS
			endUS = readablePhraseEnd(plan.Items, "", scene, startUS, endUS, baseUS)
			if endUS-startUS < minimumPhraseHoldUS {
				continue
			}
			if overlapsRequiredOverlayWindow(plan.Items, scene.ID, startUS, endUS) {
				continue
			}
			item := capmodel.OverlayItem{
				ID:      "explicit-phrase-" + digest.SHA256String(scene.ID + "\x00" + key)[:16],
				SceneID: scene.ID, Kind: "text_phrase", StartUS: startUS,
				DurationUS: endUS - startUS, TemplateID: "IMPORTANT_PHRASE", PresetID: "phrase_default",
				MotionID: "typewriter_word_step_short", Text: text,
				Params: map[string]any{"editorial_candidate": "operator_requested", "priority": 1.2, "phrase_family": phraseFamily(text)},
			}
			if template != nil {
				styled := *template
				item.PresetID, item.MotionID = styled.PresetID, styled.MotionID
				item.MotionParams, item.Style = styled.MotionParams, styled.Style
				if styled.Params != nil {
					for name, value := range styled.Params {
						if name != "editorial_role" && name != "editorial_candidate" && name != "priority" {
							item.Params[name] = value
						}
					}
				}
			}
			if phraseFamily(text) == "long_phrase" {
				// A copied short-phrase template can only animate up to five
				// words. Restored long phrases must use the certified long-phrase
				// motion pool, even when the first plan phrase is short.
				if motions := capabilityoverlay.LongPhraseMotions(); len(motions) > 0 {
					item.MotionID = motions[0]
				}
			}
			item.StartMs = item.StartUS / 1000
			item.EndMs = (item.StartUS + item.DurationUS + 999) / 1000
			plan.Items = append(plan.Items, item)
			counts[scene.ID] = addPhraseCount(counts[scene.ID], text)
			phraseCount++
		}
	}
}

func phraseFamily(text string) string {
	if len(strings.Fields(text)) <= 5 {
		return "short_phrase"
	}
	return "long_phrase"
}
func addPhraseCount(c [2]int, text string) [2]int {
	c[0]++
	if phraseFamily(text) == "short_phrase" {
		c[1]++
	}
	return c
}
func phraseCapsFull(c [2]int, caps []int) bool {
	if len(caps) > 0 && caps[0] > 0 && c[0] >= caps[0] {
		return true
	}
	if len(caps) > 1 && caps[1] > 0 && c[1] >= caps[1] {
		return true
	}
	if len(caps) > 2 && caps[2] > 0 && c[0]-c[1] >= caps[2] {
		return true
	}
	return false
}
func phraseAlreadyInScene(items []capmodel.OverlayItem, sceneID, key string) bool {
	for _, item := range items {
		if item.SceneID == sceneID && isPhraseItem(item) && phraseKey(item.Text) == key {
			return true
		}
		segments, _ := item.Segments()
		for _, seg := range segments {
			if item.SceneID == sceneID && isPhraseSegment(seg) && phraseKey(seg.Text) == key {
				return true
			}
		}
	}
	return false
}

func enforcePhraseSceneCaps(plan *capmodel.OverlayPlan, maxAll, maxShort, maxLong int) {
	if plan == nil || maxAll <= 0 && maxShort <= 0 && maxLong <= 0 {
		return
	}
	counts := map[string][2]int{}
	kept := make([]capmodel.OverlayItem, 0, len(plan.Items))
	for _, item := range plan.Items {
		texts := []string{}
		if isPhraseItem(item) {
			texts = append(texts, item.Text)
		} else if segs, ok := item.Segments(); ok {
			for _, seg := range segs {
				if isPhraseSegment(seg) {
					texts = append(texts, seg.Text)
				}
			}
		}
		if len(texts) == 0 {
			kept = append(kept, item)
			continue
		}
		c := counts[item.SceneID]
		allowed := true
		for _, text := range texts {
			short := phraseFamily(text) == "short_phrase"
			if maxAll > 0 && c[0] >= maxAll || short && maxShort > 0 && c[1] >= maxShort || !short && maxLong > 0 && c[0]-c[1] >= maxLong {
				allowed = false
				break
			}
			c = addPhraseCount(c, text)
		}
		if allowed {
			counts[item.SceneID] = c
			kept = append(kept, item)
		}
	}
	plan.Items = kept
}

// overlapsRequiredOverlayWindow protects the post-compiler phrase recovery
// path from adding a full-frame phrase over another text surface. In
// particular, entity cards may be consumed by the audio compiler and a
// collision there fails late in COMPILING_AUDIO.
func overlapsRequiredOverlayWindow(items []capmodel.OverlayItem, sceneID string, startUS, endUS int64) bool {
	for _, item := range items {
		if item.SceneID != sceneID || item.DurationUS <= 0 {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(item.Kind))
		if kind == "entity_card" || kind == "text_phrase" || kind == "phrase_chain" || kind == "mixed_chain" {
			itemStart, itemEnd := item.StartUSValue(), item.StartUSValue()+item.DurationUS
			if startUS < itemEnd && itemStart < endUS {
				return true
			}
		}
		segments, ok := item.Segments()
		if !ok {
			continue
		}
		for _, segment := range segments {
			segmentKind := strings.ToLower(strings.TrimSpace(segment.Kind))
			if segment.DurationUS <= 0 || (segmentKind != "entity_card" && segmentKind != "text_phrase") {
				continue
			}
			segmentEnd := segment.StartUS + segment.DurationUS
			if startUS < segmentEnd && segment.StartUS < endUS {
				return true
			}
		}
	}
	return false
}

// reanchorPhrasePlanItems makes the certified scene word timing the final
// authority for phrase-card windows. The Rust planner still selects and writes
// the card copy; this projection prevents stale or scene-relative planner
// offsets from stretching a short spoken phrase across the rest of a scene.
func reanchorPhrasePlanItems(plan *capmodel.OverlayPlan, result *contract.GenerateResult) error {
	if plan == nil || result == nil || len(result.SceneSpeechTimings) == 0 {
		return nil
	}
	timings := make(map[string]capabilityaudio.SceneSpeechTiming, len(result.SceneSpeechTimings))
	for _, timing := range result.SceneSpeechTimings {
		timings[timing.SceneID] = timing
	}
	for i := range plan.Items {
		item := &plan.Items[i]
		timing, ok := timings[item.SceneID]
		if !ok {
			continue
		}
		baseUS := int64(0)
		if len(timing.Phrases) > 0 {
			baseUS = timing.Phrases[0].TimelineStartUS
		}
		if isPhraseItem(*item) {
			start, end, err := locateTimedSurface(timing.Words, item.Text, item.StartUSValue()-baseUS)
			if err != nil {
				degradePhraseAnchor(item, err)
				continue
			}
			startUS, endUS := baseUS+start, baseUS+end
			for _, scene := range result.Scenes {
				if scene.ID == item.SceneID {
					endUS = readablePhraseEnd(plan.Items, item.ID, scene, startUS, endUS, baseUS)
					break
				}
			}
			setPhraseWindow(item, startUS, endUS-startUS)
			continue
		}
		isPhraseChain := strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindPhraseChain) ||
			strings.EqualFold(strings.TrimSpace(item.TemplateID), capmodel.TemplatePhraseChain)
		isMixedChain := strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindMixedChain) ||
			strings.EqualFold(strings.TrimSpace(item.TemplateID), capmodel.TemplateMixedChain)
		if !isPhraseChain && !isMixedChain {
			continue
		}
		segments, ok := item.Segments()
		if !ok {
			continue
		}
		changed := false
		var first, last int64
		hasWindow := false
		for j := range segments {
			segment := &segments[j]
			if isPhraseSegment(*segment) {
				start, end, err := locateTimedSurface(timing.Words, segment.Text, segment.StartUS-baseUS)
				if err != nil {
					degradePhraseAnchor(item, err)
				} else {
					startUS, endUS := baseUS+start, baseUS+end
					for _, scene := range result.Scenes {
						if scene.ID == item.SceneID {
							endUS = readablePhraseEnd(plan.Items, item.ID, scene, startUS, endUS, baseUS)
							break
						}
					}
					segment.StartUS = startUS
					segment.DurationUS = endUS - startUS
					changed = true
				}
			}
			if segment.DurationUS <= 0 {
				continue
			}
			if !hasWindow || segment.StartUS < first {
				first = segment.StartUS
			}
			hasWindow = true
			if segment.StartUS+segment.DurationUS > last {
				last = segment.StartUS + segment.DurationUS
			}
		}
		if !hasWindow || last <= first {
			item.SetChainSegments(nil)
			item.DurationUS = 0
			continue
		}
		if changed {
			item.SetChainSegments(segments)
		}
		// Some Rust plans carry only millisecond parent windows while their
		// segments retain microsecond precision. If phrase anchoring degrades
		// because the regenerated transcript no longer contains a cached phrase,
		// the child windows remain authoritative; still expand the parent to
		// their exact envelope so sealing cannot reject an otherwise valid chain.
		if item.StartUSValue() != first || item.EndUSValue() != last {
			setPhraseWindow(item, first, last-first)
		}
	}
	return nil
}

// readablePhraseEnd enforces an 850 ms phrase-card hold when the rest of the
// scene has room. It never crosses the scene boundary or the next authored
// overlay start; zero available duration tells the caller to drop the phrase.
func readablePhraseEnd(items []capmodel.OverlayItem, currentID string, scene contract.Scene, startUS, endUS, sceneBaseUS int64) int64 {
	if endUS-startUS >= minimumPhraseHoldUS {
		return endUS
	}
	limitUS := sceneBaseUS + scene.DurationUS
	if scene.DurationUS <= 0 && scene.DurationMS > 0 {
		limitUS = sceneBaseUS + scene.DurationMS*1000
	}
	if limitUS <= startUS {
		return endUS
	}
	for _, item := range items {
		if item.ID == currentID || item.SceneID != scene.ID || item.DurationUS <= 0 || item.StartUSValue() <= startUS {
			continue
		}
		if next := item.StartUSValue(); next < limitUS {
			limitUS = next
		}
	}
	if startUS+minimumPhraseHoldUS <= limitUS {
		return startUS + minimumPhraseHoldUS
	}
	return startUS
}

// degradePhraseAnchor keeps the planner's own window when the certified
// voiceover timing cannot locate the surface. Failing the entire generation is
// the wrong contract: a replayed or cached plan can outlive the TTS transcript
// that anchored it (the replay regenerates voiceover with a slightly different
// normalization), and one unmatched phrase must not discard every other
// overlay. The fallback is explicit on the item and in the process log, so a
// genuinely wrong planner window is still diagnosable.
func degradePhraseAnchor(item *capmodel.OverlayItem, cause error) {
	if item == nil {
		return
	}
	if item.Params == nil {
		item.Params = make(map[string]any, 2)
	}
	item.Params["phrase_anchor"] = "planner_window"
	item.Params["phrase_anchor_reason"] = "not_anchored"
	log.Printf("overlay plan: phrase %q in scene %q kept on planner timing: %v",
		item.ID, item.SceneID, cause)
}

// dedupeReanchoredPhrasePlanItems removes identical phrase surfaces that were
// anchored to the same spoken words by the Go seal boundary. Rust deduplicates
// before sealing, but chapter bullets and extracted phrases can be projected
// onto the same certified word window after that pass.
func dedupeReanchoredPhrasePlanItems(plan *capmodel.OverlayPlan) {
	if plan == nil || len(plan.Items) < 2 {
		return
	}
	indices := make([]int, 0, len(plan.Items))
	for i := range plan.Items {
		if isPhraseItem(plan.Items[i]) {
			indices = append(indices, i)
		}
	}
	// Prefer the more intentional editorial surface when the same phrase is
	// projected twice: chapter bullet, scene bullet, then extracted phrase.
	phraseRank := func(item capmodel.OverlayItem) int {
		role, _ := item.Params["editorial_role"].(string)
		switch role {
		case "chapter_bullet":
			return 3
		case "scene_bullet":
			return 2
		default:
			return 1
		}
	}
	priority := func(item capmodel.OverlayItem) float64 {
		value, _ := item.Params["priority"].(float64)
		return value
	}
	for i := 0; i < len(indices); i++ {
		for j := i + 1; j < len(indices); j++ {
			a, b := plan.Items[indices[i]], plan.Items[indices[j]]
			if phraseRank(b) > phraseRank(a) || (phraseRank(b) == phraseRank(a) && priority(b) > priority(a)) {
				indices[i], indices[j] = indices[j], indices[i]
			}
		}
	}
	dropped := make(map[int]struct{})
	kept := make([]int, 0, len(indices))
	for _, index := range indices {
		item := plan.Items[index]
		normalized := strings.Join(phraseTokens(item.Text), " ")
		if normalized == "" {
			kept = append(kept, index)
			continue
		}
		start, end := item.StartUSValue(), item.EndUSValue()
		duplicate := false
		for chainIndex := range plan.Items {
			chain := &plan.Items[chainIndex]
			if chainIndex == index || chain.SceneID != item.SceneID || !isPhraseChain(*chain) {
				continue
			}
			segments, ok := chain.Segments()
			if !ok {
				continue
			}
			for _, segment := range segments {
				if !isPhraseSegment(segment) || strings.Join(phraseTokens(segment.Text), " ") != normalized {
					continue
				}
				if start < segment.StartUS+segment.DurationUS && segment.StartUS < end {
					duplicate = true
					break
				}
			}
			if duplicate {
				break
			}
		}
		if !duplicate {
			for _, keptIndex := range kept {
				previous := plan.Items[keptIndex]
				if previous.SceneID == item.SceneID &&
					strings.Join(phraseTokens(previous.Text), " ") == normalized &&
					start < previous.EndUSValue() && previous.StartUSValue() < end {
					duplicate = true
					break
				}
			}
		}
		if duplicate {
			dropped[index] = struct{}{}
		} else {
			kept = append(kept, index)
		}
	}
	if len(dropped) == 0 {
		return
	}
	items := make([]capmodel.OverlayItem, 0, len(plan.Items)-len(dropped))
	for i, item := range plan.Items {
		if _, ok := dropped[i]; !ok {
			items = append(items, item)
		}
	}
	plan.Items = items
}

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

func isPhraseSegment(segment capmodel.ChainSegment) bool {
	return strings.EqualFold(strings.TrimSpace(segment.Kind), "text_phrase") ||
		strings.EqualFold(strings.TrimSpace(segment.TemplateID), "IMPORTANT_PHRASE")
}

func setPhraseWindow(item *capmodel.OverlayItem, startUS, durationUS int64) {
	item.StartUS = startUS
	item.DurationUS = durationUS
	item.StartMs = startUS / 1000
	item.EndMs = (startUS + durationUS + 999) / 1000
}

// enforcePhraseDurationFloor is the final timing guard after overlap
// resolution. A phrase that cannot hold for the readable floor is removed;
// keeping a 96 ms card would pass planning but fail editorial review and be
// unreadable in the master.
func enforcePhraseDurationFloor(plan *capmodel.OverlayPlan) {
	if plan == nil {
		return
	}
	kept := plan.Items[:0]
	for _, item := range plan.Items {
		if isPhraseItem(item) {
			if item.DurationUS < minimumPhraseHoldUS {
				continue
			}
			kept = append(kept, item)
			continue
		}
		segments, ok := item.Segments()
		if !ok {
			kept = append(kept, item)
			continue
		}
		readable := make([]capmodel.ChainSegment, 0, len(segments))
		for _, segment := range segments {
			if !isPhraseSegment(segment) || segment.DurationUS >= minimumPhraseHoldUS {
				readable = append(readable, segment)
				continue
			}
			// Reanchoring already extended phrase windows where room existed.
		}
		if len(readable) == 0 {
			continue
		}
		item.SetChainSegments(readable)
		first, last := readable[0].StartUS, readable[0].StartUS+readable[0].DurationUS
		for _, segment := range readable[1:] {
			if segment.StartUS < first {
				first = segment.StartUS
			}
			if end := segment.StartUS + segment.DurationUS; end > last {
				last = end
			}
		}
		setPhraseWindow(&item, first, last-first)
		kept = append(kept, item)
	}
	plan.Items = kept
}

// locateTimedSurface matches whole tokens against the provider's certified
// word boundaries. If a repeated phrase exists, choose the occurrence nearest
// the planner's proposed position so its editorial selection stays intact.
func locateTimedSurface(words []capabilityaudio.SpeechWordTiming, surface string, proposedStartUS int64) (int64, int64, error) {
	query := phraseTokens(surface)
	if len(query) == 0 {
		return 0, 0, fmt.Errorf("empty phrase surface")
	}
	type tokenBoundary struct {
		token string
		word  int
	}
	flat := make([]tokenBoundary, 0, len(words))
	for i, word := range words {
		for _, token := range phraseTokens(word.Text) {
			flat = append(flat, tokenBoundary{token: token, word: i})
		}
	}
	var bestStart, bestEnd int64
	bestDistance := int64(-1)
	for offset := 0; offset+len(query) <= len(flat); offset++ {
		matched := true
		for j := range query {
			if query[j] != flat[offset+j].token {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		first, last := words[flat[offset].word], words[flat[offset+len(query)-1].word]
		distance := first.StartUS - proposedStartUS
		if distance < 0 {
			distance = -distance
		}
		if bestDistance < 0 || distance < bestDistance {
			bestStart, bestEnd, bestDistance = first.StartUS, last.EndUS, distance
		}
	}
	if bestDistance < 0 || bestEnd <= bestStart {
		return 0, 0, fmt.Errorf("phrase is not anchored in certified voiceover timing")
	}
	return bestStart, bestEnd, nil
}

func phraseTokens(text string) []string {
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() > 0 {
			tokens = append(tokens, strings.ToLower(current.String()))
			current.Reset()
		}
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			current.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}
