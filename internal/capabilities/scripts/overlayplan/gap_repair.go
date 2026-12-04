// Package scriptgeneration — gap_repair.go owns the deterministic repair pass
// that runs immediately BEFORE the strict editorial gate.
//
// The gate's max-gap criterion is a real editorial contract, but a plan that is
// one uncovered interval over the threshold must not throw away an otherwise
// finished run (text, TTS, media acquisition and geocoding are already paid
// for). The planner's coverage pass already spaces the stills it ADMITS; what
// used to be lost were the verified stills the per-scene budget did not admit
// (ready=24, emitted=10 on the de-r8 case). This pass offers those bytes back,
// one still at the median of each uncovered interval, and never invents media:
// every added item is a verified, content-addressed candidate already attached
// to the scene.
//
// The pass is deterministic and pure with respect to the run: it only mutates
// the sealed plan (appending items), then lets OverlayPlan.Validate restamp the
// fingerprint and every render key. If no verified candidate remains, the gate
// still fails closed exactly as before.
package overlayplan

import (
	"fmt"
	"sort"
	"strings"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/editorialgate"
)

// GapRepairReport explains what the deterministic pass changed. It is carried
// into the editorial-gate report (auto_repaired_gaps) so an operator can tell a
// plan that passed on its own from one that was repaired.
type GapRepairReport struct {
	// AutoRepairedGaps counts the uncovered intervals that crossed the
	// threshold before the pass and no longer do after it.
	AutoRepairedGaps int `json:"auto_repaired_gaps"`
	// AddedItems names every item appended by the pass.
	AddedItems []string `json:"added_items,omitempty"`
	// RemainingGaps counts uncovered intervals still over the threshold.
	RemainingGaps int `json:"remaining_gaps,omitempty"`
}

// maxGapRepairItems bounds the appended work. Forty-eight extra stills is
// already ten times the largest real repair observed; the bound exists so a
// pathological plan can never grow without limit.
const maxGapRepairItems = 48

// RepairOverlayPlanGaps closes uncovered intervals longer than maxGapMS with
// verified scene stills the plan did not use. It returns the repaired plan and
// a report; a repair that cannot keep the plan contract-valid is an error, not
// a silent no-op.
func RepairOverlayPlanGaps(result *contract.GenerateResult, plan *capmodel.OverlayPlan, language contract.Language, maxGapMS int64) (GapRepairReport, error) {
	report := GapRepairReport{}
	if plan == nil || len(plan.Items) == 0 {
		return report, nil
	}
	if maxGapMS <= 0 {
		maxGapMS = editorialgate.DefaultMaxGapMS
	}
	planEndMS := plan.DurationMS
	if planEndMS <= 0 {
		for _, item := range plan.Items {
			if end := item.EndMs; end > planEndMS {
				planEndMS = end
			}
		}
	}
	if planEndMS <= 0 {
		return report, nil
	}
	windows := repairSceneWindows(result, plan, planEndMS)
	initialGaps := uncoveredGapIntervals(plan.Items, planEndMS, maxGapMS)
	if len(initialGaps) == 0 {
		return report, nil
	}
	usedHashes := repairUsedAssetHashes(plan.Items)
	usedIDs := make(map[string]struct{}, len(plan.Items))
	for _, item := range plan.Items {
		usedIDs[item.ID] = struct{}{}
	}
	template, hasTemplate := repairImageTemplate(plan)

	for len(report.AddedItems) < maxGapRepairItems {
		gaps := uncoveredGapIntervals(plan.Items, planEndMS, maxGapMS)
		if len(gaps) == 0 {
			break
		}
		addedThisPass := false
		for _, gap := range gaps {
			sceneID, window, ok := repairSceneForGap(windows, gap)
			if !ok {
				continue
			}
			candidates := SceneImageCandidates(result, sceneID, window[0]*1000, usedHashes, window[1]*1000, 12)
			item, candidateHash, ok := repairItemForGap(template, hasTemplate, sceneID, gap, window, candidates, planEndMS, usedIDs)
			if !ok {
				continue
			}
			plan.Items = append(plan.Items, item)
			usedIDs[item.ID] = struct{}{}
			usedHashes[candidateHash] = struct{}{}
			report.AddedItems = append(report.AddedItems, item.ID)
			addedThisPass = true
			if len(report.AddedItems) >= maxGapRepairItems {
				break
			}
		}
		if !addedThisPass {
			break
		}
	}

	if len(report.AddedItems) == 0 {
		report.RemainingGaps = len(initialGaps)
		return report, nil
	}
	// The pass appended semantic items, so the plan identity changed: clear the
	// sealed fingerprint and let the ONE validator restamp every render key.
	plan.Fingerprint = ""
	if err := plan.Validate(); err != nil {
		return report, fmt.Errorf("overlay plan: gap repair invalidated the plan: %w", err)
	}
	finalGaps := uncoveredGapIntervals(plan.Items, planEndMS, maxGapMS)
	report.RemainingGaps = len(finalGaps)
	report.AutoRepairedGaps = countRepairedGaps(initialGaps, finalGaps)
	return report, nil
}

// repairSceneWindows maps each scene to its certified timeline window. The
// canonical timeline is authoritative; a legacy/partial result falls back to
// the extent of that scene's own items, with the last scene extended to the
// plan end so a tail gap is repairable.
func repairSceneWindows(result *contract.GenerateResult, plan *capmodel.OverlayPlan, planEndMS int64) map[string][2]int64 {
	windows := make(map[string][2]int64)
	if result != nil && result.CanonicalTimeline != nil {
		for _, segment := range result.CanonicalTimeline.Segments {
			id := strings.TrimSpace(segment.ID)
			if id == "" || segment.DurationUS <= 0 {
				continue
			}
			start := segment.TimelineStartUS / 1000
			end := (segment.TimelineStartUS + segment.DurationUS + 999) / 1000
			if end > start {
				windows[id] = [2]int64{start, end}
			}
		}
	}
	lastEnd := int64(-1)
	lastScene := ""
	for _, item := range plan.Items {
		id := strings.TrimSpace(item.SceneID)
		if id == "" {
			continue
		}
		window, ok := windows[id]
		if !ok {
			window = [2]int64{item.StartMs, item.EndMs}
		}
		if item.StartMs < window[0] {
			window[0] = item.StartMs
		}
		if item.EndMs > window[1] {
			window[1] = item.EndMs
		}
		windows[id] = window
		if window[1] > lastEnd {
			lastEnd, lastScene = window[1], id
		}
	}
	if lastScene != "" && planEndMS > windows[lastScene][1] {
		window := windows[lastScene]
		window[1] = planEndMS
		windows[lastScene] = window
	}
	return windows
}

// repairSceneForGap picks the scene whose certified window covers most of the
// gap. A gap that spans two scenes is filled inside the scene that owns most of
// it; the remainder is measured again on the next pass.
func repairSceneForGap(windows map[string][2]int64, gap [2]int64) (string, [2]int64, bool) {
	bestID := ""
	bestOverlap := int64(0)
	bestWindow := [2]int64{}
	ids := make([]string, 0, len(windows))
	for id := range windows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		window := windows[id]
		start := gap[0]
		if window[0] > start {
			start = window[0]
		}
		end := gap[1]
		if window[1] < end {
			end = window[1]
		}
		overlap := end - start
		if overlap > bestOverlap {
			bestID, bestOverlap, bestWindow = id, overlap, window
		}
	}
	if bestID == "" || bestOverlap <= 0 {
		return "", [2]int64{}, false
	}
	return bestID, bestWindow, true
}

// repairItemForGap builds one standalone image item at the median of the gap.
// It prefers an unused verified candidate; when the pool is exhausted it falls
// back to a still already in the plan ONLY if the plan has a proven image
// template, which keeps the item renderable without inventing a preset.
func repairItemForGap(template capmodel.OverlayItem, hasTemplate bool, sceneID string, gap, window [2]int64, candidates []capabilityoverlay.ImageCandidate, planEndMS int64, usedIDs map[string]struct{}) (capmodel.OverlayItem, string, bool) {
	if gap[1] <= gap[0] {
		return capmodel.OverlayItem{}, "", false
	}
	start := gap[0] + (gap[1]-gap[0])/2
	duration := capabilityoverlay.MaxImageOverlayDurationMS
	if available := gap[1] - gap[0]; available < duration {
		duration = available
	}
	if start+duration > window[1] {
		start = window[1] - duration
	}
	if start > planEndMS-duration {
		start = planEndMS - duration
	}
	if start < window[0] {
		start = window[0]
	}
	if start < 0 || duration <= 0 || start+duration > planEndMS {
		return capmodel.OverlayItem{}, "", false
	}
	item := template
	item.ID = ""
	item.SceneID = sceneID
	item.StartMs, item.EndMs = start, start+duration
	item.StartUS, item.DurationUS = start*1000, duration*1000
	item.AssetRefs = nil
	item.RenderKey = ""
	if item.Params == nil {
		item.Params = map[string]any{}
	}
	item.Params["auto_gap_repair"] = true

	hash := ""
	if len(candidates) > 0 {
		candidate := candidates[0]
		hash = strings.ToLower(strings.TrimSpace(candidate.SHA256))
		item.AssetRefs = []capmodel.OverlayAssetRef{{
			AssetID: candidate.AssetID, URL: candidate.URL, LocalPath: candidate.LocalPath,
			SHA256: hash, MediaType: candidate.MediaType,
		}}
		item.Kind = "image"
		if strings.TrimSpace(item.TemplateID) == "" {
			item.TemplateID = "image_popup"
		}
	} else if hasTemplate && len(template.AssetRefs) > 0 {
		// No unused bytes: re-use the plan's own verified still. The item is a
		// legitimate second placement of already-certified media, not a new
		// asset, and it is explicitly marked as an auto repair.
		item.AssetRefs = append([]capmodel.OverlayAssetRef(nil), template.AssetRefs...)
		hash = strings.ToLower(strings.TrimSpace(template.AssetRefs[0].SHA256))
	} else {
		return capmodel.OverlayItem{}, "", false
	}
	for index := 1; ; index++ {
		id := fmt.Sprintf("%s:gap-repair:%02d", sceneID, index)
		if _, exists := usedIDs[id]; exists {
			continue
		}
		item.ID = id
		break
	}
	return item, hash, true
}

// repairImageTemplate finds a standalone image item whose complete render
// contract (template, preset, motion, frame, style, params) can be cloned. A
// chain, map, entity card, chart or captioned image is never used: its contract
// is not an independent still.
func repairImageTemplate(plan *capmodel.OverlayPlan) (capmodel.OverlayItem, bool) {
	for _, item := range plan.Items {
		if !isRepairImageTemplate(item) {
			continue
		}
		clone := item
		clone.Params = cloneStringAnyMap(item.Params)
		clone.Style = cloneStringAnyMap(item.Style)
		clone.MotionParams = cloneStringAnyMap(item.MotionParams)
		clone.EntityRef = nil
		clone.SoundEffect = nil
		clone.ImageLayers = nil
		clone.Map = nil
		clone.ChainSegments = nil
		clone.Text = ""
		clone.EntityCaption = ""
		clone.GroupMotionID = ""
		clone.RenderKey = ""
		return clone, true
	}
	return capmodel.OverlayItem{Kind: "image", TemplateID: "image_popup", PresetID: "image_focus_in"}, true
}

func isRepairImageTemplate(item capmodel.OverlayItem) bool {
	if item.Map != nil || item.SoundEffect != nil || len(item.ImageLayers) > 0 || item.EntityRef != nil || len(item.ChainSegments) > 0 {
		return false
	}
	if strings.TrimSpace(item.Text) != "" || strings.TrimSpace(item.EntityCaption) != "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(item.Kind)) {
	case "image", "product", "logo":
	default:
		return false
	}
	if len(item.AssetRefs) == 0 {
		return false
	}
	return strings.TrimSpace(item.TemplateID) != ""
}

func cloneStringAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

// repairUsedAssetHashes is the content-address set every added still must not
// repeat. Dedupe is by bytes, not by logical asset id.
func repairUsedAssetHashes(items []capmodel.OverlayItem) map[string]struct{} {
	used := make(map[string]struct{})
	for _, item := range items {
		for _, ref := range item.AssetRefs {
			if hash := strings.ToLower(strings.TrimSpace(ref.SHA256)); hash != "" {
				used[hash] = struct{}{}
			}
		}
	}
	return used
}

// uncoveredGapIntervals is the single gap projection both the repair and its
// report use: merged coverage, then the complement inside [0, planEnd], keeping
// only intervals STRICTLY longer than the threshold.
func uncoveredGapIntervals(items []capmodel.OverlayItem, planEndMS, maxGapMS int64) [][2]int64 {
	if planEndMS <= 0 {
		return nil
	}
	intervals := editorialgate.CoverageIntervals(items)
	var gaps [][2]int64
	cursor := int64(0)
	for _, interval := range intervals {
		start, end := interval[0], interval[1]
		if start > planEndMS {
			break
		}
		if end > planEndMS {
			end = planEndMS
		}
		if start > cursor && start-cursor > maxGapMS {
			gaps = append(gaps, [2]int64{cursor, start})
		}
		if end > cursor {
			cursor = end
		}
	}
	if cursor < planEndMS && planEndMS-cursor > maxGapMS {
		gaps = append(gaps, [2]int64{cursor, planEndMS})
	}
	return gaps
}

func countRepairedGaps(initial, final [][2]int64) int {
	repaired := 0
	for _, gap := range initial {
		center := gap[0] + (gap[1]-gap[0])/2
		stillOpen := false
		for _, remaining := range final {
			if remaining[0] <= center && center < remaining[1] {
				stillOpen = true
				break
			}
		}
		if !stillOpen {
			repaired++
		}
	}
	return repaired
}
