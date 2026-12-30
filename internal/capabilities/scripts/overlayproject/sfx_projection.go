package overlayproject

// overlay_sfx_projection.go owns the ONE projection of overlay-bound SFX cues
// onto the canonical master audio plan.
//
// The cue is no longer written into the RenderingGen payload
// (item.sound_effect): that contract fights the worker's video-only output
// profile, its ValidateOverlay gate, the P4 segment lane and the canonical -an
// encode. Instead the overlay plan — which already carries the final item and
// image-layer windows — is projected into absolute SoundEffectIntent values
// and appended to the CompiledAudioPlan, the same master that already mixes
// voiceover, BGM and clip-start whooshes.
//
// Selection is deterministic: an explicit pin cue wins, otherwise the
// random_sfx_on_image_overlay and random_sfx_on_phrase_overlay lanes pick a
// bound alias from plan / item / content identity. Image chains emit one cue
// at clip start; phrase chains emit one cue at each phrase segment start.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	// OverlaySFXCueDurationMS is the default cue length: an entrance is heard
	// for 0.3 s and no more. The indexed effects are 344–1944 ms long, so the
	// cue is a short slice of the file; the runner further clamps it to the
	// resolved file's duration and to the item's visible window, and the
	// payload (overlay_group_sfx / overlay_images.sound_effect) still overrides
	// it up to MaxEntranceSFXDurationMS.
	OverlaySFXCueDurationMS = int64(300)
	// OverlaySFXCueGainDB IS the kernel's canonical SFX level, referenced
	// instead of restated: one mixer policy, one number, so a change to the
	// canonical level cannot leave an overlay cue on the old one. -18 dB was
	// inaudible under the voiceover; the payload still overrides it per cue
	// and per group.
	OverlaySFXCueGainDB = kernelaudio.SoundEffectGainDB
)

// overlaySFXCueWindow is one visible window inside an overlay item, relative
// to the item start. A single-layer image has exactly one window; a composite
// or a fused image chain has one per distinct image-layer start.
type overlaySFXCueWindow struct {
	startOffsetMS int64
	durationMS    int64
}

// OverlaySFXIntentsForPlan projects the cues of one overlay plan. It fails
// closed: a scene that declares more cues than visible images, a cue that does
// not fit its image, or an invalid cue is a job error, never a silent drop.
// Plans without image items legitimately return no cues.
//
// ONE cue per visible image, anchored at its first frame: a standalone image
// item gets one cue, and every image inside an image_chain gets its own cue at
// the segment start, so a fused five-photo chain scores five entrances instead
// of one. pool is the indexed SFX library projection; nil keeps the built-in
// whoosh vocabulary.
func OverlaySFXIntentsForPlan(req contract.GenerateRequest, plan *capmodel.OverlayPlan, pool []string) ([]scriptpkg.SoundEffectIntent, error) {
	return OverlayGroupSFXIntentsForPlan(req, plan, pool, nil)
}

// OverlayGroupSFXIntentsForPlan applies per-group policies, then legacy
// image/phrase flags when no matching group or default policy was supplied.
// familyPools contains only indexed assets from the requested SFX family.
func OverlayGroupSFXIntentsForPlan(req contract.GenerateRequest, plan *capmodel.OverlayPlan, pool []string, familyPools map[string][]string) ([]scriptpkg.SoundEffectIntent, error) {
	if plan == nil {
		return nil, nil
	}
	// The run-level NO wins over every overlay lane, including explicit pins
	// and transition cues. Clip-start audio is projected by a different path.
	if strings.EqualFold(strings.TrimSpace(req.OverlaySFXMode), "off") {
		return nil, nil
	}
	explicit, explicitEntranceClaimed, err := explicitImageSFXCues(req.OverlayImages, plan)
	if err != nil {
		return nil, err
	}
	transitionIntents, transitionInClaimed, err := transitionSFXCues(req.OverlayStyle, plan, explicitEntranceClaimed)
	if err != nil {
		return nil, err
	}
	typingIntents, err := overlayTypingSFXCues(req, plan, familyPools)
	if err != nil {
		return nil, err
	}
	if len(pool) == 0 {
		pool = scriptpkg.BuiltInWhooshAliases()
	}
	candidates := make([]overlaySFXCandidate, 0, len(plan.Items)+len(transitionIntents))
	for index := range plan.Items {
		item := &plan.Items[index]
		group := overlaySFXGroup(*item)
		if group == "" {
			continue
		}
		isImage := group == string(scriptpkg.SFXGroupImages)
		isPhrase := group == string(scriptpkg.SFXGroupPhrases)
		phraseWindows := []overlaySFXCueWindow(nil)
		policy, configured := req.OverlayGroupSFX[group]
		if !configured {
			policy, configured = req.OverlayGroupSFX[string(scriptpkg.SFXGroupDefault)]
		}
		legacyRandom := !configured && ((isImage && req.RandomSFXOnImageOverlay) || (isPhrase && req.RandomSFXOnPhraseOverlay))
		if isPhrase && ((configured && policy.Mode != "none") || legacyRandom) {
			phraseWindows = phraseSFXCueWindows(*item)
		}
		if isPhrase && len(phraseWindows) == 0 {
			continue
		}
		surfaces := []overlaySFXCueSurface{{itemID: item.ID, window: overlaySFXCueWindow{durationMS: item.EndMs - item.StartMs}}}
		if isPhrase {
			surfaces = overlaySFXCueSurfacesFromWindows(item.ID, phraseWindows)
		}
		if isImage {
			surfaces = imageSFXCueSurfaces(*item)
		}
		if len(surfaces) == 0 {
			continue
		}
		for windowIndex, surface := range surfaces {
			window := surface.window
			cue := explicit[overlaySFXCueKey{itemID: item.ID, windowIndex: windowIndex}]
			// The transition-in cue is the caller's explicit choice for this
			// item's entrance; the group/legacy lane must not double it. A pin
			// is still more specific and already owns the cue in that case.
			if _, claimed := transitionInClaimed[item.ID]; windowIndex == 0 && cue == nil && claimed {
				continue
			}
			durationMS := OverlaySFXCueDurationMS
			gainDB := OverlaySFXCueGainDB
			assetID := ""
			if cue != nil && isImage {
				assetID = strings.TrimSpace(cue.AssetID)
				if cue.DurationMS != nil {
					durationMS = *cue.DurationMS
				}
				if cue.GainDB != nil {
					gainDB = *cue.GainDB
				}
			} else if configured {
				switch policy.Mode {
				case "fixed":
					assetID = strings.TrimSpace(policy.AssetID)
				case "random":
					selectionPool := pool
					if family := strings.ToLower(strings.TrimSpace(policy.Family)); family != "" {
						// A family the deployment has not indexed yet must not
						// silence the group: fall back to the flat editorial pool
						// (the runner warns about it once per run). Only an empty
						// flat pool falls back to the built-in whoosh aliases.
						if familyPool := familyPools[family]; len(familyPool) > 0 {
							selectionPool = familyPool
						}
					}
					assetID = selectOverlayWhoosh(selectionPool, plan, *item, window.startOffsetMS)
				}
				if policy.DurationMS != nil {
					durationMS = *policy.DurationMS
				}
				if policy.GainDB != nil {
					gainDB = *policy.GainDB
				}
			} else if legacyRandom {
				assetID = selectOverlayWhoosh(pool, plan, *item, window.startOffsetMS)
			}
			if assetID == "" {
				continue
			}
			if durationMS > window.durationMS {
				durationMS = window.durationMS
			}
			if durationMS <= 0 {
				return nil, fmt.Errorf("overlay SFX: item %q has no positive visible window for its cue", item.ID)
			}
			sourceInMS := soundEffectSourceInMS(cue)
			if cue == nil {
				sourceInMS = overlayGroupSFXSourceInMS(assetID)
			}
			candidates = append(candidates, overlaySFXCandidate{
				intent: scriptpkg.SoundEffectIntent{
					AssetID:    assetID,
					AtMS:       item.StartMs + window.startOffsetMS,
					SourceInMS: sourceInMS,
					DurationMS: durationMS,
					GainDB:     gainDB,
				},
				// A pin is caller intent; the group/legacy lane is generated
				// and loses a same-frame collision to a more visible group.
				priority:  overlaySFXGroupPriority(group),
				generated: cue == nil,
			})
		}
	}
	for _, intent := range transitionIntents {
		candidates = append(candidates, overlaySFXCandidate{intent: intent})
	}
	candidates = append(candidates, typingIntents...)
	intents, err := collapseSimultaneousOverlaySFXCues(candidates, plan.FPSNum, plan.FPSDen)
	if err != nil {
		return nil, err
	}
	// Chronological order keeps the master plan readable and makes event ids
	// (overlay-sfx-N) stable for a given plan.
	sort.SliceStable(intents, func(i, j int) bool {
		if intents[i].AtMS != intents[j].AtMS {
			return intents[i].AtMS < intents[j].AtMS
		}
		return intents[i].AssetID < intents[j].AssetID
	})
	return intents, nil
}

// overlaySFXCandidate is one projected cue plus the information the
// same-frame collapse needs: whether it is caller intent, and how visible the
// group it belongs to is.
type overlaySFXCandidate struct {
	intent    scriptpkg.SoundEffectIntent
	priority  int
	generated bool
}

// overlaySFXCooldownMS is the quiet gap after a generated cue. Two entrances
// 10 ms apart are the same frame at 24 fps and must not stack whooshes.
const overlaySFXCooldownMS int64 = 250

// collapseSimultaneousOverlaySFXCues serialises cues on the canonical frame
// clock. Caller intent (pins, transitions) always survives; generated cues
// lose deterministically to an earlier reservation on the same frame or in
// its tail. Comparing raw AtMS left 1000 ms and 1010 ms as two cues while the
// renderer painted both on frame 24 (R61-10).
func collapseSimultaneousOverlaySFXCues(candidates []overlaySFXCandidate, fpsNum, fpsDen int) ([]scriptpkg.SoundEffectIntent, error) {
	if fpsNum <= 0 || fpsDen <= 0 {
		fpsNum, fpsDen = 24, 1
	}
	numerator := int64(fpsNum)
	denominator := 1000 * int64(fpsDen)
	frameOf := func(ms int64) int64 { return ms * numerator / denominator }
	framesOf := func(ms int64) int64 { return (ms*numerator + denominator - 1) / denominator }
	sorted := append([]overlaySFXCandidate(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool {
		iFrame, jFrame := frameOf(sorted[i].intent.AtMS), frameOf(sorted[j].intent.AtMS)
		if iFrame != jFrame {
			return iFrame < jFrame
		}
		if sorted[i].generated != sorted[j].generated {
			return !sorted[i].generated
		}
		return overlaySFXCandidateLess(sorted[i], sorted[j])
	})
	type reservation struct {
		start, end int64
		guardEnd   int64
		generated  bool
		assetID    string
	}
	cooldown := framesOf(overlaySFXCooldownMS)
	if cooldown < 1 {
		cooldown = 1
	}
	var explicit []reservation
	for _, candidate := range sorted {
		if candidate.generated {
			continue
		}
		start := frameOf(candidate.intent.AtMS)
		length := framesOf(candidate.intent.DurationMS)
		if length < 1 {
			length = 1
		}
		end := start + length
		for _, prior := range explicit {
			if start < prior.end && prior.start < end {
				return nil, fmt.Errorf("overlay SFX: explicit cues %q and %q overlap on the canonical frame timeline", prior.assetID, candidate.intent.AssetID)
			}
		}
		explicit = append(explicit, reservation{start: start, end: end, guardEnd: end + cooldown, assetID: candidate.intent.AssetID})
	}
	var reserved []reservation
	kept := make([]overlaySFXCandidate, 0, len(sorted))
	for _, candidate := range sorted {
		start := frameOf(candidate.intent.AtMS)
		length := framesOf(candidate.intent.DurationMS)
		if length < 1 {
			length = 1
		}
		end := start + length
		if candidate.generated {
			conflict := false
			guardedEnd := end + cooldown
			for _, explicitCue := range explicit {
				if start < explicitCue.guardEnd && explicitCue.start < guardedEnd {
					conflict = true
					break
				}
			}
			for _, r := range reserved {
				if r.generated && start < r.guardEnd && r.start < guardedEnd {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
		}
		reserved = append(reserved, reservation{start: start, end: end, guardEnd: end + cooldown, generated: candidate.generated, assetID: candidate.intent.AssetID})
		kept = append(kept, candidate)
	}
	intents := make([]scriptpkg.SoundEffectIntent, 0, len(kept))
	for _, candidate := range kept {
		intents = append(intents, candidate.intent)
	}
	return intents, nil
}

func overlaySFXCandidateLess(a, b overlaySFXCandidate) bool {
	if a.priority != b.priority {
		return a.priority < b.priority
	}
	return a.intent.AssetID < b.intent.AssetID
}

// overlaySFXGroupPriority orders cues that start on the same frame: a photo or
// entity entrance is the visible edit, a spoken phrase the least prominent.
// Unknown groups sort last so a newly added group never outranks images.
func overlaySFXGroupPriority(group string) int {
	switch scriptpkg.SFXGroup(group) {
	case scriptpkg.SFXGroupImages:
		return 0
	case scriptpkg.SFXGroupEntities:
		return 1
	case scriptpkg.SFXGroupMaps:
		return 2
	case scriptpkg.SFXGroupCharts:
		return 3
	case scriptpkg.SFXGroupDates:
		return 4
	case scriptpkg.SFXGroupNumbers:
		return 5
	case scriptpkg.SFXGroupPhrases:
		return 6
	default:
		return 7
	}
}

// overlayGroupSFXSourceInMS is the trim the group/legacy lane applies when it
// plays a cue from its start. The built-in whooshes carry roughly 280 ms of
// lead-in before the transient, so an untrimmed 250–900 ms cue would open on
// silence. An indexed library asset is left untouched: its attack is measured
// per file, not declared, and a blind trim could cut a real hit.
func overlayGroupSFXSourceInMS(assetID string) int64 {
	id := strings.ToLower(strings.TrimSpace(assetID))
	for _, alias := range scriptpkg.BuiltInWhooshAliases() {
		if id == alias {
			return scriptpkg.DefaultClipStartSFXSourceInMS
		}
	}
	return 0
}

// transitionSFXCues turns the run-level entrance/exit SFX selections into
// absolute cues. They are explicit choices, so they replace the group/legacy
// entrance cue for that item (an image pin remains the most specific choice and
// keeps its own cue). The exit cue is anchored so it ENDS with the overlay,
// which is where a transition-out sound is perceived.
func transitionSFXCues(style *scriptpkg.OverlayStyleSpec, plan *capmodel.OverlayPlan, explicitEntrance map[string]struct{}) ([]scriptpkg.SoundEffectIntent, map[string]struct{}, error) {
	if style == nil || plan == nil {
		return nil, nil, nil
	}
	inSpec := transitionSoundEffect(style.TransitionIn)
	outSpec := transitionSoundEffect(style.TransitionOut)
	if inSpec == nil && outSpec == nil {
		return nil, nil, nil
	}
	claimed := make(map[string]struct{})
	intents := make([]scriptpkg.SoundEffectIntent, 0, len(plan.Items))
	for _, item := range plan.Items {
		visibleMS := item.EndMs - item.StartMs
		if visibleMS <= 0 {
			continue
		}
		if inSpec != nil {
			if _, explicit := explicitEntrance[item.ID]; !explicit {
				intent, err := transitionSFXIntent(item.ID, "transition_in", *inSpec, item.StartMs, visibleMS)
				if err != nil {
					return nil, nil, err
				}
				intents = append(intents, intent)
				claimed[item.ID] = struct{}{}
			}
		}
		if outSpec != nil {
			durationMS, _, err := transitionSFXCueBounds(*outSpec, visibleMS)
			if err != nil {
				return nil, nil, fmt.Errorf("overlay_style.transition_out.sound_effect: item %q: %w", item.ID, err)
			}
			startMS := item.EndMs - durationMS
			if startMS < item.StartMs {
				startMS = item.StartMs
			}
			intent, err := transitionSFXIntent(item.ID, "transition_out", *outSpec, startMS, visibleMS)
			if err != nil {
				return nil, nil, err
			}
			intents = append(intents, intent)
		}
	}
	return intents, claimed, nil
}

// transitionSoundEffect returns the cue of one transition edge, or nil when
// the edge carries no SFX.
func transitionSoundEffect(transition *scriptpkg.OverlayTransitionSpec) *scriptpkg.OverlayImageSoundEffect {
	if transition == nil {
		return nil
	}
	return transition.SoundEffect
}

func transitionSFXIntent(itemID, edge string, spec scriptpkg.OverlayImageSoundEffect, atMS, visibleMS int64) (scriptpkg.SoundEffectIntent, error) {
	durationMS, gainDB, err := transitionSFXCueBounds(spec, visibleMS)
	if err != nil {
		return scriptpkg.SoundEffectIntent{}, fmt.Errorf("overlay_style.%s.sound_effect: item %q: %w", edge, itemID, err)
	}
	return scriptpkg.SoundEffectIntent{
		AssetID:    strings.TrimSpace(spec.AssetID),
		AtMS:       atMS,
		SourceInMS: soundEffectSourceInMS(&spec),
		DurationMS: durationMS,
		GainDB:     gainDB,
	}, nil
}

// soundEffectSourceInMS returns the declared source trim, zero when the cue
// plays from the start. A nil cue is the group/legacy lane, which never trims.
func soundEffectSourceInMS(cue *scriptpkg.OverlayImageSoundEffect) int64 {
	if cue == nil || cue.SourceInMS == nil {
		return 0
	}
	return *cue.SourceInMS
}

func transitionSFXCueBounds(spec scriptpkg.OverlayImageSoundEffect, visibleMS int64) (int64, float64, error) {
	durationMS := OverlaySFXCueDurationMS
	gainDB := OverlaySFXCueGainDB
	if spec.DurationMS != nil {
		durationMS = *spec.DurationMS
	}
	if spec.GainDB != nil {
		gainDB = *spec.GainDB
	}
	if durationMS > visibleMS {
		durationMS = visibleMS
	}
	if durationMS <= 0 {
		return 0, 0, fmt.Errorf("cue has no positive visible window")
	}
	if strings.TrimSpace(spec.AssetID) == "" {
		return 0, 0, fmt.Errorf("asset_id is required")
	}
	return durationMS, gainDB, nil
}

func overlaySFXGroup(item capmodel.OverlayItem) string {
	// Every group returned here is one of the kernel's SFXGroup values, so the
	// payload validation and this projection cannot disagree about the
	// vocabulary (kernel/script/sfx_vocabulary.go).
	if isImageSFXCueItem(item) {
		return string(scriptpkg.SFXGroupImages)
	}
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	template := strings.ToUpper(strings.TrimSpace(item.TemplateID))
	if isPhraseSFXItem(item) {
		return string(scriptpkg.SFXGroupPhrases)
	}
	if strings.Contains(template, "DATE") || strings.Contains(kind, "date") {
		return string(scriptpkg.SFXGroupDates)
	}
	if strings.Contains(template, "METRIC") || strings.Contains(template, "NUMBER") || strings.Contains(kind, "number") || strings.Contains(kind, "metric") {
		return string(scriptpkg.SFXGroupNumbers)
	}
	if item.Params["chart_card"] == true || item.Params["chart_bar"] == true || strings.TrimSpace(stringValue(item.Params["chart_group_id"])) != "" {
		return string(scriptpkg.SFXGroupCharts)
	}
	if strings.Contains(kind, "map") || strings.Contains(template, "MAP") {
		return string(scriptpkg.SFXGroupMaps)
	}
	if strings.Contains(template, "CHART") || strings.Contains(kind, "chart") {
		return string(scriptpkg.SFXGroupCharts)
	}
	if strings.Contains(kind, "entity") || strings.Contains(kind, "location") || strings.Contains(kind, "organization") || strings.Contains(kind, "person") {
		return string(scriptpkg.SFXGroupEntities)
	}
	return ""
}

func isPhraseSFXItem(item capmodel.OverlayItem) bool {
	if strings.EqualFold(strings.TrimSpace(item.TemplateID), "IMPORTANT_PHRASE") {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "text_phrase", "important_phrase", "phrase", capmodel.KindPhraseChain, capmodel.KindMixedChain, "quote", "keyword", "brand_text":
		return true
	default:
		return false
	}
}

func phraseSFXCueWindows(item capmodel.OverlayItem) []overlaySFXCueWindow {
	duration := item.EndMs - item.StartMs
	if duration <= 0 {
		return nil
	}
	if item.Kind != capmodel.KindPhraseChain && item.Kind != capmodel.KindMixedChain {
		return []overlaySFXCueWindow{{durationMS: duration}}
	}
	segments, ok := item.Params["chain_segments"].([]any)
	if !ok {
		return []overlaySFXCueWindow{{durationMS: duration}}
	}
	windows := make([]overlaySFXCueWindow, 0, len(segments))
	baseUS := item.StartUS
	if baseUS == 0 {
		baseUS = item.StartMs * 1000
	}
	for _, raw := range segments {
		segment, ok := raw.(map[string]any)
		if !ok || !isPhraseSFXItem(capmodel.OverlayItem{Kind: stringValue(segment["kind"]), TemplateID: stringValue(segment["template_id"])}) {
			continue
		}
		startMS := (numberInt64(segment["start_us"]) - baseUS) / 1000
		durationMS := numberInt64(segment["duration_us"]) / 1000
		if startMS < 0 {
			startMS = 0
		}
		if durationMS <= 0 || startMS >= duration {
			continue
		}
		if startMS+durationMS > duration {
			durationMS = duration - startMS
		}
		windows = append(windows, overlaySFXCueWindow{startOffsetMS: startMS, durationMS: durationMS})
	}
	return windows
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func numberInt64(value any) int64 {
	switch number := value.(type) {
	case float64:
		return int64(number)
	case int64:
		return number
	case int:
		return int64(number)
	case json.Number:
		parsed, _ := number.Int64()
		return parsed
	default:
		return 0
	}
}

// overlaySFXCueKey identifies one visible image inside one plan item. The
// window index is the image's position among that item's cue surfaces: always
// 0 for a standalone image, and the chain segment index for an image_chain.
type overlaySFXCueKey struct {
	itemID      string
	windowIndex int
}

// overlaySFXCueSurface is one image that becomes visible inside one plan item.
// assetIDs is the plan's image identity for that surface, used to bind a
// per-image pin to the right photo when the planner fused it into a chain.
type overlaySFXCueSurface struct {
	itemID          string
	windowIndex     int
	window          overlaySFXCueWindow
	absoluteStartMS int64
	assetIDs        []string
}

// explicitImageSFXCues binds each scene's pins to its visible images in start
// order. A pin is matched by its image asset id first, so a photo fused into an
// image_chain keeps its own cue; when the id is not in the plan the binder
// falls back to the next unclaimed surface, which preserves the original
// positional contract. Returns the per-surface cues and the items whose
// entrance is already claimed by a pin (so transition_in does not double it).
func explicitImageSFXCues(pins []scriptpkg.OverlayImageAsset, plan *capmodel.OverlayPlan) (map[overlaySFXCueKey]*scriptpkg.OverlayImageSoundEffect, map[string]struct{}, error) {
	scenePins, sceneOrder := groupImageSFXPinsByScene(pins)
	if len(sceneOrder) == 0 {
		return nil, nil, nil
	}
	surfacesByScene := imageSFXCueSurfacesByScene(plan)
	bound := make(map[overlaySFXCueKey]*scriptpkg.OverlayImageSoundEffect)
	entranceClaimed := make(map[string]struct{})
	for _, scene := range sceneOrder {
		cues := scenePins[scene]
		surfaces := surfacesByScene[scene]
		if len(cues) > len(surfaces) {
			return nil, nil, fmt.Errorf("overlay_images.sound_effect: scene %q declares %d cues but the overlay plan has %d visible images", scene, len(cues), len(surfaces))
		}
		used := make([]bool, len(surfaces))
		for pinIndex := range cues {
			pin := cues[pinIndex]
			if err := pin.SoundEffect.Validate(); err != nil {
				return nil, nil, fmt.Errorf("overlay_images.sound_effect: image %q: %w", pin.AssetID, err)
			}
			surfaceIndex := bindImageSFXCue(pin, surfaces, used)
			if surfaceIndex < 0 {
				continue
			}
			used[surfaceIndex] = true
			surface := surfaces[surfaceIndex]
			bound[overlaySFXCueKey{itemID: surface.itemID, windowIndex: surface.windowIndex}] = pin.SoundEffect
			if surface.windowIndex == 0 {
				entranceClaimed[surface.itemID] = struct{}{}
			}
		}
	}
	return bound, entranceClaimed, nil
}

// bindImageSFXCue returns the surface a pin owns: the first unclaimed image
// with the same asset id, or the next unclaimed image in start order.
func bindImageSFXCue(pin scriptpkg.OverlayImageAsset, surfaces []overlaySFXCueSurface, used []bool) int {
	assetID := strings.TrimSpace(pin.AssetID)
	if assetID != "" {
		for index := range surfaces {
			if used[index] || !containsString(surfaces[index].assetIDs, assetID) {
				continue
			}
			return index
		}
	}
	for index := range surfaces {
		if !used[index] {
			return index
		}
	}
	return -1
}

// imageSFXCueSurfacesByScene lists every visible image of the plan in scene
// order, so pins and chain segments share one chronological surface list.
func imageSFXCueSurfacesByScene(plan *capmodel.OverlayPlan) map[string][]overlaySFXCueSurface {
	surfacesByScene := make(map[string][]overlaySFXCueSurface)
	if plan == nil {
		return surfacesByScene
	}
	for index := range plan.Items {
		item := &plan.Items[index]
		if !isImageSFXCueItem(*item) {
			continue
		}
		scene := strings.ToLower(strings.TrimSpace(item.SceneID))
		surfacesByScene[scene] = append(surfacesByScene[scene], imageSFXCueSurfaces(*item)...)
	}
	for scene := range surfacesByScene {
		surfaces := surfacesByScene[scene]
		sort.SliceStable(surfaces, func(i, j int) bool {
			if surfaces[i].absoluteStartMS != surfaces[j].absoluteStartMS {
				return surfaces[i].absoluteStartMS < surfaces[j].absoluteStartMS
			}
			if surfaces[i].itemID != surfaces[j].itemID {
				return surfaces[i].itemID < surfaces[j].itemID
			}
			return surfaces[i].windowIndex < surfaces[j].windowIndex
		})
	}
	return surfacesByScene
}

// imageSFXCueSurfaces lists the entrance surfaces of one image item. A chain
// contributes one surface per image segment; a standalone image or a composite
// contributes one entrance, because its layers appear together.
func imageSFXCueSurfaces(item capmodel.OverlayItem) []overlaySFXCueSurface {
	if strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindImageChain) {
		if surfaces := imageChainSFXCueSurfaces(item); len(surfaces) > 0 {
			return surfaces
		}
	}
	windows := overlaySFXCueWindows(item)
	if len(windows) > 1 {
		windows = windows[:1]
	}
	assetIDs := itemImageAssetIDs(item)
	surfaces := make([]overlaySFXCueSurface, 0, len(windows))
	for windowIndex, window := range windows {
		surfaces = append(surfaces, overlaySFXCueSurface{
			itemID:          item.ID,
			windowIndex:     windowIndex,
			window:          window,
			absoluteStartMS: item.StartMs + window.startOffsetMS,
			assetIDs:        assetIDs,
		})
	}
	return surfaces
}

// imageChainSFXCueSurfaces reads the fused chain segments instead of the item
// window: each segment that carries an image is one visible image and gets its
// own entrance cue at its absolute segment start.
func imageChainSFXCueSurfaces(item capmodel.OverlayItem) []overlaySFXCueSurface {
	segments, ok := item.Segments()
	if !ok || len(segments) == 0 {
		return nil
	}
	itemDurationMS := item.EndMs - item.StartMs
	if itemDurationMS <= 0 {
		return nil
	}
	baseUS := item.StartUS
	if baseUS == 0 {
		baseUS = item.StartMs * 1000
	}
	surfaces := make([]overlaySFXCueSurface, 0, len(segments))
	for _, segment := range segments {
		assetIDs := chainSegmentImageAssetIDs(segment)
		if len(assetIDs) == 0 {
			continue
		}
		startMS := (segment.StartUS - baseUS) / 1000
		durationMS := segment.DurationUS / 1000
		if startMS < 0 {
			startMS = 0
		}
		if durationMS <= 0 || startMS >= itemDurationMS {
			continue
		}
		if startMS+durationMS > itemDurationMS {
			durationMS = itemDurationMS - startMS
		}
		surfaces = append(surfaces, overlaySFXCueSurface{
			itemID:          item.ID,
			windowIndex:     len(surfaces),
			window:          overlaySFXCueWindow{startOffsetMS: startMS, durationMS: durationMS},
			absoluteStartMS: item.StartMs + startMS,
			assetIDs:        assetIDs,
		})
	}
	return surfaces
}

// overlaySFXCueSurfacesFromWindows wraps phrase windows in the shared surface
// shape so the projection loop has one path for every overlay kind.
func overlaySFXCueSurfacesFromWindows(itemID string, windows []overlaySFXCueWindow) []overlaySFXCueSurface {
	surfaces := make([]overlaySFXCueSurface, 0, len(windows))
	for windowIndex, window := range windows {
		surfaces = append(surfaces, overlaySFXCueSurface{itemID: itemID, windowIndex: windowIndex, window: window})
	}
	return surfaces
}

// isImageSFXCueItem reports whether the item contributes image entrances to
// the SFX lanes. Image chains are included explicitly: the shared image
// classifier only knows primitive image kinds.
func isImageSFXCueItem(item capmodel.OverlayItem) bool {
	return capoverlay.IsImageOverlayItem(item) || strings.EqualFold(strings.TrimSpace(item.Kind), capmodel.KindImageChain)
}

// itemImageAssetIDs lists the image identities a standalone or composite item
// carries; used to bind an explicit pin to its planned image.
func itemImageAssetIDs(item capmodel.OverlayItem) []string {
	ids := make([]string, 0, len(item.AssetRefs)+len(item.ImageLayers))
	seen := make(map[string]struct{}, cap(ids))
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, ref := range item.AssetRefs {
		add(ref.AssetID)
	}
	for _, layer := range item.ImageLayers {
		add(layer.AssetID)
	}
	return ids
}

// chainSegmentImageAssetIDs lists the image identities of one chain segment.
// A segment without images (text or map) returns nil and contributes no cue.
func chainSegmentImageAssetIDs(segment capmodel.ChainSegment) []string {
	ids := make([]string, 0, 1+len(segment.Assets)+len(segment.ImageLayers))
	seen := make(map[string]struct{}, cap(ids))
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	add(segment.AssetID)
	for _, ref := range segment.Assets {
		add(ref.AssetID)
	}
	for _, layer := range segment.ImageLayers {
		add(layer.AssetID)
	}
	return ids
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// overlaySFXCueWindows lists the visible windows of one image item. A
// single-layer item is visible for the whole item. A composite/chain emits one
// window per distinct image-layer start; layers that start together share one
// window (the widest end), so a simultaneous image stack still gets a single
// cue.
