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
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	// OverlaySFXCueDurationMS is the default cue length. A 250 ms cue was
	// inaudible under a voiceover plus the -30 dB BGM bed, and it truncated
	// the indexed whoosh files (600–1100 ms) to their attack. The default now
	// keeps the natural length; the runner further clamps it to the resolved
	// file's own duration and to the item's visible window, and the payload
	// (overlay_group_sfx / overlay_images.sound_effect) still overrides it.
	OverlaySFXCueDurationMS = int64(900)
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
// closed: a scene that declares more cues than planned image items, a cue that
// does not fit its item, or an invalid cue is a job error, never a silent
// drop. Plans without image items legitimately return no cues.
//
// ONE cue per image item, anchored at the item start: a chain of photos is a
// single clip, so repeating the effect on every chain segment made the same
// sound play several times inside one clip. pool is the indexed SFX library
// projection; nil keeps the built-in whoosh vocabulary.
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
	explicit, err := explicitImageSFXCues(req.OverlayImages, plan)
	if err != nil {
		return nil, err
	}
	transitionIntents, transitionInClaimed, err := transitionSFXCues(req.OverlayStyle, plan, explicit)
	if err != nil {
		return nil, err
	}
	if len(pool) == 0 {
		pool = scriptpkg.BuiltInWhooshAliases()
	}
	intents := make([]scriptpkg.SoundEffectIntent, 0, len(plan.Items)+len(transitionIntents))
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
		windows := []overlaySFXCueWindow{{durationMS: item.EndMs - item.StartMs}}
		if isPhrase {
			windows = phraseWindows
		}
		if isImage {
			windows = overlaySFXCueWindows(*item)
		}
		if len(windows) == 0 {
			continue
		}
		// Image chains are one visual clip and keep one cue at their start;
		// phrase chains emit one cue for each phrase segment that enters.
		if isImage && len(windows) > 1 {
			windows = windows[:1]
		}
		for windowIndex, window := range windows {
			cue := explicit[item.ID]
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
						selectionPool = familyPools[family]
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
			intents = append(intents, scriptpkg.SoundEffectIntent{
				AssetID:    assetID,
				AtMS:       item.StartMs + window.startOffsetMS,
				DurationMS: durationMS,
				GainDB:     gainDB,
			})
		}
	}
	intents = append(intents, transitionIntents...)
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

// transitionSFXCues turns the run-level entrance/exit SFX selections into
// absolute cues. They are explicit choices, so they replace the group/legacy
// entrance cue for that item (an image pin remains the most specific choice and
// keeps its own cue). The exit cue is anchored so it ENDS with the overlay,
// which is where a transition-out sound is perceived.
func transitionSFXCues(style *scriptpkg.OverlayStyleSpec, plan *capmodel.OverlayPlan, explicit map[string]*scriptpkg.OverlayImageSoundEffect) ([]scriptpkg.SoundEffectIntent, map[string]struct{}, error) {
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
			if explicit[item.ID] == nil {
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
		DurationMS: durationMS,
		GainDB:     gainDB,
	}, nil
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
	if capoverlay.IsImageOverlayItem(item) {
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

// explicitImageSFXCues binds each scene's pin cues positionally, in start
// order, exactly like the removed item-level attach did: cue N of a scene goes
// to the Nth planned image item of that scene.
func explicitImageSFXCues(pins []scriptpkg.OverlayImageAsset, plan *capmodel.OverlayPlan) (map[string]*scriptpkg.OverlayImageSoundEffect, error) {
	sceneCues, sceneOrder := groupImageSFXByScene(pins)
	if len(sceneOrder) == 0 {
		return nil, nil
	}
	itemsByScene := ImageOverlayItemsBySceneWhere(plan, func(*capmodel.OverlayItem) bool { return true })
	bound := make(map[string]*scriptpkg.OverlayImageSoundEffect)
	for _, scene := range sceneOrder {
		cues := sceneCues[scene]
		candidates := itemsByScene[scene]
		if len(cues) > len(candidates) {
			return nil, fmt.Errorf("overlay_images.sound_effect: scene %q declares %d cues but the overlay plan has %d image items", scene, len(cues), len(candidates))
		}
		for cueIndex, cue := range cues {
			item := candidates[cueIndex]
			if err := cue.Validate(); err != nil {
				return nil, fmt.Errorf("overlay_images.sound_effect: item %q: %w", item.ID, err)
			}
			bound[item.ID] = &cues[cueIndex]
		}
	}
	return bound, nil
}

// overlaySFXCueWindows lists the visible windows of one image item. A
// single-layer item is visible for the whole item. A composite/chain emits one
// window per distinct image-layer start; layers that start together share one
// window (the widest end), so a simultaneous image stack still gets a single
// cue.
func overlaySFXCueWindows(item capmodel.OverlayItem) []overlaySFXCueWindow {
	itemDurationMS := item.EndMs - item.StartMs
	if itemDurationMS <= 0 {
		return nil
	}
	if len(item.ImageLayers) == 0 {
		return []overlaySFXCueWindow{{startOffsetMS: 0, durationMS: itemDurationMS}}
	}
	starts := make([]int64, 0, len(item.ImageLayers))
	endByStart := make(map[int64]int64, len(item.ImageLayers))
	for _, layer := range item.ImageLayers {
		start := layer.StartMS
		end := layer.EndMS
		if start < 0 {
			start = 0
		}
		if end > itemDurationMS {
			end = itemDurationMS
		}
		if end <= start {
			continue
		}
		current, seen := endByStart[start]
		if !seen {
			starts = append(starts, start)
			endByStart[start] = end
			continue
		}
		if end > current {
			endByStart[start] = end
		}
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
	windows := make([]overlaySFXCueWindow, 0, len(starts))
	for _, start := range starts {
		windows = append(windows, overlaySFXCueWindow{startOffsetMS: start, durationMS: endByStart[start] - start})
	}
	return windows
}

// selectOverlayWhoosh picks a cue from stable plan/item/window/content
// identity, so retries are idempotent and different photos normally receive
// different cues. The pool is either the indexed SFX library projection or the
// built-in whoosh aliases when no library is indexed.
func selectOverlayWhoosh(aliases []string, plan *capmodel.OverlayPlan, item capmodel.OverlayItem, startOffsetMS int64) string {
	if len(aliases) == 0 {
		return ""
	}
	hashes := make([]string, 0, len(item.AssetRefs))
	for _, ref := range item.AssetRefs {
		hashes = append(hashes, strings.ToLower(strings.TrimSpace(ref.SHA256)))
	}
	sort.Strings(hashes)
	identity := fmt.Sprintf("%d:%s|%d:%s|%d|%s",
		len(plan.PlanID), plan.PlanID, len(item.ID), item.ID, startOffsetMS, strings.Join(hashes, ","))
	seed := digest.SHA256Sum([]byte(identity))
	return aliases[int(seed[0])%len(aliases)]
}
