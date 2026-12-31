package overlayplan

import (
	"fmt"
	"log"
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
// anchored to the same spoken words by the Go seal boundary. The same
// normalized phrase is an editorial occurrence globally: a second projection
// in another scene must not restart the animation or repeat the copy.
func dedupeReanchoredPhrasePlanItems(plan *capmodel.OverlayPlan) {
	if plan == nil || len(plan.Items) == 0 {
		return
	}
	// A cumulative mixed chain can contain the same extracted phrase more than
	// once even when there is no standalone phrase item to compare against.
	// Keep its first occurrence so later chain leaves cannot replay the same
	// text and animation within one editorial scene.
	preferredStandalone := make(map[string]struct{})
	for i := range plan.Items {
		item := plan.Items[i]
		if !isPhraseItem(item) {
			continue
		}
		role, _ := item.Params["editorial_role"].(string)
		if role != "chapter_bullet" && role != "scene_bullet" {
			continue
		}
		if normalized := strings.Join(phraseTokens(item.Text), " "); normalized != "" {
			preferredStandalone[normalized] = struct{}{}
		}
	}
	seenChainPhrases := make(map[string]struct{})
	droppedChains := make(map[int]struct{})
	for i := range plan.Items {
		chain := &plan.Items[i]
		if !isPhraseChain(*chain) {
			continue
		}
		segments, ok := chain.Segments()
		if !ok {
			continue
		}
		filtered := make([]capmodel.ChainSegment, 0, len(segments))
		changed := false
		for _, segment := range segments {
			if !isPhraseSegment(segment) {
				filtered = append(filtered, segment)
				continue
			}
			normalized := strings.Join(phraseTokens(segment.Text), " ")
			if normalized == "" {
				filtered = append(filtered, segment)
				continue
			}
			if _, preferred := preferredStandalone[normalized]; preferred {
				changed = true
				continue
			}
			if _, duplicate := seenChainPhrases[normalized]; duplicate {
				changed = true
				continue
			}
			seenChainPhrases[normalized] = struct{}{}
			filtered = append(filtered, segment)
		}
		if changed || len(filtered) == 1 {
			if len(filtered) == 0 {
				droppedChains[i] = struct{}{}
			} else if len(filtered) == 1 {
				// A chain with one surviving leaf is invalid at the seal boundary.
				// Promote that leaf to a standalone overlay instead of preserving a
				// malformed chain or dropping the only non-duplicate content.
				plan.Items[i] = promoteChainSingleton(*chain, filtered[0])
			} else {
				chain.SetChainSegments(filtered)
			}
		}
	}
	if len(droppedChains) > 0 {
		items := make([]capmodel.OverlayItem, 0, len(plan.Items)-len(droppedChains))
		for i, item := range plan.Items {
			if _, drop := droppedChains[i]; !drop {
				items = append(items, item)
			}
		}
		plan.Items = items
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
		duplicate := false
		for chainIndex := range plan.Items {
			chain := &plan.Items[chainIndex]
			if chainIndex == index || !isPhraseChain(*chain) {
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
				duplicate = true
				break
			}
			if duplicate {
				break
			}
		}
		if !duplicate {
			for _, keptIndex := range kept {
				previous := plan.Items[keptIndex]
				if strings.Join(phraseTokens(previous.Text), " ") == normalized {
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

func promoteChainSingleton(chain capmodel.OverlayItem, segment capmodel.ChainSegment) capmodel.OverlayItem {
	item := chain
	item.ID = chain.ID + "__" + strings.TrimSpace(segment.Kind)
	item.Kind = segment.Kind
	item.GroupID = segment.GroupID
	item.SubgroupID = segment.SubgroupID
	item.Text = segment.Text
	item.TemplateID = segment.TemplateID
	item.PresetID = segment.PresetID
	item.ImagePresetID = segment.ImagePresetID
	item.MotionID = segment.MotionID
	item.MotionParams = segment.MotionParams
	item.EntityID = segment.EntityID
	item.EntityCaption = segment.EntityCaption
	item.CaptionMotionID = segment.CaptionMotionID
	item.CaptionMotionParams = segment.CaptionMotionParams
	item.CaptionFontFamily = segment.CaptionFontFamily
	item.CaptionLayout = segment.CaptionLayout
	item.CaptionColor = segment.CaptionColor
	item.EntityStyleID = segment.EntityStyleID
	item.Style = segment.Style
	item.ImageLayers = segment.ImageLayers
	item.Frame = segment.Frame
	item.Map = segment.Map
	item.StartUS = segment.StartUS
	item.DurationUS = segment.DurationUS
	item.StartMs = segment.StartUS / 1000
	item.EndMs = (segment.StartUS + segment.DurationUS + 999) / 1000
	item.AssetRefs = append([]capmodel.OverlayAssetRef(nil), segment.Assets...)
	if segment.AssetID != "" && len(item.AssetRefs) == 0 {
		item.AssetRefs = []capmodel.OverlayAssetRef{{AssetID: segment.AssetID}}
	}
	params := make(map[string]any, len(chain.Params)+len(segment.Params))
	for name, value := range chain.Params {
		if name != "chain_segments" {
			params[name] = value
		}
	}
	for name, value := range segment.Params {
		params[name] = value
	}
	if len(params) == 0 {
		item.Params = nil
	} else {
		item.Params = params
	}
	item.ChainSegments = nil
	return item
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
		changed := false
		for _, segment := range segments {
			if !isPhraseSegment(segment) || segment.DurationUS >= minimumPhraseHoldUS {
				readable = append(readable, segment)
				continue
			}
			// Reanchoring already extended phrase windows where room existed.
			changed = true
		}
		if len(readable) == 0 {
			continue
		}
		if !changed {
			kept = append(kept, item)
			continue
		}
		item.SetChainSegments(readable)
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
