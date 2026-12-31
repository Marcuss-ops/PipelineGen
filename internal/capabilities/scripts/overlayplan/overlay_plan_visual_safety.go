package overlayplan

import (
	"sort"
	"strconv"
	"strings"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const numericCardMinimumHoldUS int64 = 1_800_000

// seedIndex maps a seed to a stable index in [0,n) through the digest SSOT.
// It reads the same first eight bytes the previous crypto/sha256 call did, so
// the selected candidate is byte-identical for every recorded seed.
func seedIndex(seed string, n int) int {
	if n <= 0 {
		return 0
	}
	value, err := strconv.ParseUint(digest.SHA256Bytes([]byte(seed))[:16], 16, 64)
	if err != nil {
		return 0
	}
	return int(value % uint64(n))
}

func normalizePhraseMotionFamilies(plan *capmodel.OverlayPlan) {
	if plan == nil {
		return
	}
	longMotions := capabilityoverlay.LongPhraseMotions()
	if len(longMotions) == 0 {
		return
	}
	for i := range plan.Items {
		item := &plan.Items[i]
		if isPhraseItem(*item) {
			item.MotionID = longPhraseMotionForText(plan.MotionSeed, item.ID, item.Text, item.MotionID, longMotions)
		}
		segments, ok := item.Segments()
		if !ok {
			continue
		}
		changed := false
		for j := range segments {
			if isPhraseSegment(segments[j]) {
				motion := longPhraseMotionForText(plan.MotionSeed, item.ID+"/"+strconv.Itoa(j), segments[j].Text, segments[j].MotionID, longMotions)
				if motion != segments[j].MotionID {
					segments[j].MotionID = motion
					changed = true
				}
			}
		}
		if changed {
			item.SetChainSegments(segments)
		}
	}
}

func longPhraseMotionForText(runSeed, itemID, text, current string, longMotions []string) string {
	if len(strings.Fields(strings.TrimSpace(text))) <= 5 ||
		(!strings.HasPrefix(strings.ToLower(strings.TrimSpace(current)), "short-phrase-") &&
			!strings.EqualFold(strings.TrimSpace(current), "typewriter_word_step_short")) {
		return current
	}
	seed := strings.TrimSpace(runSeed) + "\x00" + strings.TrimSpace(itemID)
	return longMotions[seedIndex(seed, len(longMotions))]
}

func classifyYearCards(plan *capmodel.OverlayPlan, directiveSets ...[]scriptpkg.AnimationDirective) {
	if plan == nil {
		return
	}
	var directives []scriptpkg.AnimationDirective
	if len(directiveSets) > 0 {
		directives = directiveSets[0]
	}
	for i := range plan.Items {
		item := &plan.Items[i]
		if strings.EqualFold(strings.TrimSpace(item.TemplateID), metricStatCardTemplate) {
			year, err := strconv.Atoi(strings.TrimSpace(item.Text))
			if err == nil && year >= 1000 && year <= 2099 && (isTypedYearFact(item.Params) || hasExactDateDirective(item, directives)) {
				item.TemplateID = timelineDateCardTemplate
			}
		}
	}
}

func isTypedYearFact(params map[string]any) bool {
	for _, key := range []string{"fact_type", "numeric_kind", "date_precision"} {
		value, _ := params[key].(string)
		if strings.EqualFold(strings.TrimSpace(value), "year") {
			return true
		}
	}
	return false
}

func hasExactDateDirective(item *capmodel.OverlayItem, directives []scriptpkg.AnimationDirective) bool {
	if item == nil {
		return false
	}
	for _, directive := range directives {
		if directive.Target != scriptpkg.AnimationTargetDate || directive.Mode != scriptpkg.AnimationDirectiveExact {
			continue
		}
		if scene := strings.TrimSpace(directive.SceneRef); scene != "" && !strings.EqualFold(scene, strings.TrimSpace(item.SceneID)) {
			continue
		}
		content := strings.TrimSpace(directive.Content)
		if content == "" || strings.EqualFold(content, strings.TrimSpace(item.Text)) {
			return true
		}
	}
	return false
}

func enforceNumericCardDurationFloor(plan *capmodel.OverlayPlan, resolved []contract.ResolvedScene) {
	if plan == nil {
		return
	}
	sceneEnds := make(map[string]int64, len(resolved))
	for _, scene := range resolved {
		if scene.DurationUS > 0 {
			sceneEnds[strings.TrimSpace(scene.ID)] = scene.TimelineStartUS + scene.DurationUS
		}
	}
	for i := range plan.Items {
		item := &plan.Items[i]
		if !isNumericFactItem(*item) {
			continue
		}
		start, end := item.StartUSValue(), item.EndUSValue()
		if end-start >= numericCardMinimumHoldUS {
			continue
		}
		targetEnd := start + numericCardMinimumHoldUS
		if sceneEnd := sceneEnds[strings.TrimSpace(item.SceneID)]; sceneEnd > 0 && targetEnd > sceneEnd {
			targetEnd = sceneEnd
		}
		if targetEnd > start {
			setPhraseWindow(item, start, targetEnd-start)
		}
	}
	serializeDateCards(plan)
}

// serializeDateCards keeps adjacent year/date overlays readable when the
// planner anchors them only a few hundred milliseconds apart. The first
// card keeps its spoken anchor; each following card starts after the previous
// date's full hold instead of overlapping it and forcing phrase admission to
// discard otherwise readable narration overlays.
func serializeDateCards(plan *capmodel.OverlayPlan) {
	if plan == nil || len(plan.Items) < 2 {
		return
	}
	indices := make([]int, 0, len(plan.Items))
	for i := range plan.Items {
		if strings.EqualFold(strings.TrimSpace(plan.Items[i].TemplateID), timelineDateCardTemplate) {
			indices = append(indices, i)
		}
	}
	sort.SliceStable(indices, func(i, j int) bool {
		a, b := plan.Items[indices[i]], plan.Items[indices[j]]
		if a.SceneID != b.SceneID {
			return a.SceneID < b.SceneID
		}
		return a.StartUSValue() < b.StartUSValue()
	})
	lastEnd := make(map[string]int64)
	for _, index := range indices {
		item := &plan.Items[index]
		sceneID := strings.TrimSpace(item.SceneID)
		start, end := item.StartUSValue(), item.EndUSValue()
		duration := end - start
		if duration <= 0 {
			continue
		}
		if previousEnd := lastEnd[sceneID]; start < previousEnd {
			start = previousEnd
			setPhraseWindow(item, start, duration)
			end = start + duration
		}
		lastEnd[sceneID] = end
	}
}

func isEntityNameCard(item capmodel.OverlayItem) bool {
	switch strings.TrimSpace(item.Kind) {
	case string(capmodel.KindEntityCard), string(capmodel.KindOrganization), string(capmodel.KindLocation), string(capmodel.KindConcept):
		return true
	}
	return strings.EqualFold(strings.TrimSpace(item.TemplateID), "person_default")
}

func isImageOverlay(item capmodel.OverlayItem) bool {
	switch strings.TrimSpace(item.Kind) {
	case "image", string(capmodel.KindEntityImage), string(capmodel.KindImagePopup):
		return true
	}
	return strings.EqualFold(strings.TrimSpace(item.TemplateID), "IMAGE_OVERLAY")
}

// keepFirstEntityImage keeps one portrait per entity for entity scope, or one
// portrait per scene/entity for per-scene scope. Contextual stills continue
// through the independent image lane.
func keepFirstEntityImage(plan *capmodel.OverlayPlan, imageOptions ...overlayPlanImageOptions) {
	if plan == nil || len(plan.Items) < 2 {
		return
	}
	sceneScoped := len(imageOptions) > 0 && imageOptions[0].perSceneEntityCards()
	indices := make([]int, len(plan.Items))
	for i := range indices {
		indices[i] = i
	}
	// The planner response is not guaranteed to be in timeline order.
	sort.SliceStable(indices, func(i, j int) bool {
		return plan.Items[indices[i]].StartUSValue() < plan.Items[indices[j]].StartUSValue()
	})
	seen := make(map[string]struct{})
	seenAssetHashes := make(map[string]struct{})
	keep := make([]bool, len(plan.Items))
	for i := range keep {
		keep[i] = true
	}
	for _, index := range indices {
		item := plan.Items[index]
		if !strings.EqualFold(strings.TrimSpace(item.Kind), string(capmodel.KindEntityImage)) {
			continue
		}
		// Prefer the planner's canonical identity over a display name. Aliases
		// and localized captions for one person must not create a second
		// portrait occurrence in entity scope.
		key := strings.ToLower(strings.TrimSpace(item.EntityID))
		if key == "" {
			name := firstNonEmpty(item.EntityCaption, item.Text)
			key = strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
		}
		if key == "" {
			continue
		}
		if sceneScoped {
			key = strings.TrimSpace(item.SceneID) + "|" + key
		}
		if _, exists := seen[key]; exists {
			keep[index] = false
			continue
		}
		duplicateAsset := false
		for _, ref := range item.AssetRefs {
			digest := strings.ToLower(strings.TrimSpace(ref.SHA256))
			if digest == "" {
				continue
			}
			if _, exists := seenAssetHashes[digest]; exists {
				duplicateAsset = true
				break
			}
		}
		if duplicateAsset {
			keep[index] = false
			continue
		}
		seen[key] = struct{}{}
		for _, ref := range item.AssetRefs {
			if digest := strings.ToLower(strings.TrimSpace(ref.SHA256)); digest != "" {
				seenAssetHashes[digest] = struct{}{}
			}
		}
	}
	items := plan.Items[:0]
	for i, item := range plan.Items {
		if keep[i] {
			items = append(items, item)
		}
	}
	plan.Items = items
}

// resolveImageEntityCardOverlaps moves centered image overlays past the
// entity-card windows in their scene. If no complete image hold fits before
// the scene ends, the image is omitted instead of flashing over a name card.
func resolveImageEntityCardOverlaps(plan *capmodel.OverlayPlan, resolved []contract.ResolvedScene) {
	if plan == nil || len(plan.Items) == 0 {
		return
	}
	sceneEnds := make(map[string]int64, len(resolved))
	for _, scene := range resolved {
		if scene.DurationUS > 0 {
			sceneEnds[strings.TrimSpace(scene.ID)] = scene.TimelineStartUS + scene.DurationUS
		}
	}
	removed := make([]bool, len(plan.Items))
	for i := range plan.Items {
		image := &plan.Items[i]
		if !isImageOverlay(*image) {
			continue
		}
		start, end := image.StartUSValue(), image.EndUSValue()
		duration := end - start
		if duration <= 0 {
			removed[i] = true
			continue
		}
		for pass := 0; pass < len(plan.Items); pass++ {
			moved := false
			for j := range plan.Items {
				if i == j || !isEntityNameCard(plan.Items[j]) || plan.Items[j].SceneID != image.SceneID {
					continue
				}
				card := plan.Items[j]
				if start < card.EndUSValue() && card.StartUSValue() < end {
					start = card.EndUSValue()
					end = start + duration
					moved = true
				}
			}
			if !moved {
				break
			}
		}
		if sceneEnd := sceneEnds[strings.TrimSpace(image.SceneID)]; sceneEnd > 0 && end > sceneEnd {
			removed[i] = true
			continue
		}
		if start != image.StartUSValue() {
			setPhraseWindow(image, start, duration)
		}
	}
	kept := plan.Items[:0]
	for i, item := range plan.Items {
		if !removed[i] {
			kept = append(kept, item)
		}
	}
	plan.Items = kept
}
