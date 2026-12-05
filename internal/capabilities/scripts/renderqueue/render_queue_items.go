package renderqueue

import (
	"context"
	"fmt"
	"strings"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	finaljob "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// Per-item overlay renders use the config package's default when the caller
// does not tune the pool. The queue fallback was 12 before 2026-11-27; it now
// matches the certified config default of 4.
// 4 (tuned 2026-09-27 from a live queue-wait audit): retuned 2026-10-23 together with
// TICKET-OVERLAY-THROUGHPUT fix 1, which moved the receipt verification (probe + sha256 + full-decode gate, ~0,9 s per item) OFF the render lane.
// One lane then needs ≈1,6 in-flight children to stay fed through the
// off-lane receipt+post tail (golden v12 mix: ~1,7 s of lane service + ~1,0 s
// of tail per item), so the dual-lane topology needs 3,2 → 4. The worker's
// gpu_lanes remains the sole GPU authority: this width pipelines the per-item pre/post chain, it does not raise GPU load.
// overlayItemMaxWidth caps an operator-tuned pool (config.Scripts.SeparateItemRenderWorkers /
// VELOX_SCRIPTS_SEPARATE_ITEM_RENDER_WORKERS). 16: pipelining width ensuring all 3 GPU lanes
// stay continuously pre-buffered with in-flight batches without starvation gaps.
const overlayItemMaxWidth = 16

const overlayMapRenderWidth = 2

// resolveOverlayItemWorkers applies the in-flight width policy: the pool never
// exceeds the caller's requested width and never exceeds overlayItemMaxWidth.
// Batch depth is deliberately not an input — only in-flight width feeds (or
// starves) the render lanes. The rule stays a pure function of the request so
// it is testable without a queue and cannot drift from what the enqueue path
// applies.
func resolveOverlayItemWorkers(requested int) int {
	if requested <= 0 {
		requested = config.DefaultSeparateItemRenderWorkers
	}
	if requested > overlayItemMaxWidth {
		return overlayItemMaxWidth
	}
	return requested
}

// overlayItemCandidate is the finaljob-owned renderable overlay item: the
// overlay manifest projection builds it, the queue consumes it. Aliased so
// the value crosses the boundary without a conversion.
type overlayItemCandidate = finaljob.OverlayItemCandidate

// overlayItemRenderResult carries both the per-item reference the caller
// publishes in `Items` and the full RenderReference the first item returns for
// backwards compatibility.
type overlayItemRenderResult struct {
	full  contract.RenderReference
	item  contract.OverlayItemRenderReference
	order int
}

type overlayItemPublicationMetadata struct {
	JobID            string
	ResultJobID      string
	ItemID           string
	BatchID          string
	BatchItemIDs     []string
	ItemKind         string
	MotionID         string
	EntityID         string
	EntityName       string
	EntityIDs        []string
	EntityLabels     []string
	Text             string
	SourceStartUS    int64
	SourceEndUS      int64
	TargetDurationUS int64
	BatchEndUS       int64
}

const (
	overlayItemPaddingUS int64 = 2_000_000
	// shortPhraseAnimationTailUS is the settled hold a phrase clip carries
	// after the spoken window. The clip IS what the final video shows, so the
	// tail is the only lever that makes a short phrase last longer: at 200ms
	// the text was cut the moment the voice stopped, and at two full seconds
	// the glyph stagger sweep stretched across the padding so words sat
	// half-faded (gray) for ~2s before disappearing.
	shortPhraseAnimationTailUS int64 = 1_000_000
	// shortPhraseAnimationMinDurationUS is the shortest a phrase clip may be.
	// A two-second annotation otherwise ends before its entrance is readable.
	shortPhraseAnimationMinDurationUS int64 = 3_500_000
	// Phrase overlays follow their certified spoken window. Do not impose a
	// fixed ceiling: the word-level phrase timing determines when the card
	// appears and disappears.
	maxPhraseOverlayDurationUS int64 = 0
	maxOverlayItemDurationUS   int64 = 5_000_000
)

// phraseWindowLimitUS is the longest the phrase clip may run before it would
// overlap the next overlay or leave the plan: the distance to the next item's
// start or the plan end, whichever comes first. The plan boundary is absolute:
// a spoken window that would escape it (the 4,075-frame R33 phrase) is clamped
// to the available space instead of commissioning a clip longer than the
// scene, which stalled the overlay scheduler (CODEX-12). Only a phrase with no
// next item and no plan duration keeps its spoken window.
func phraseWindowLimitUS(parent capmodel.OverlayPlan, sourceID string, startUS, spokenUS int64) int64 {
	limit := int64(0)
	if next := nextPlanItemStartUS(parent, sourceID, startUS); next > 0 {
		limit = next - startUS
	}
	if parent.DurationMS > 0 {
		if end := parent.DurationMS*1000 - startUS; limit == 0 || end < limit {
			limit = end
		}
	}
	if limit <= 0 {
		return spokenUS
	}
	return limit
}

// nextPlanItemStartUS is the start of the next overlay in the parent plan
// (absolute microseconds), or 0 when the source is the last timed item.
func nextPlanItemStartUS(parent capmodel.OverlayPlan, sourceID string, startUS int64) int64 {
	next := int64(0)
	for _, item := range parent.Items {
		if item.ID == sourceID {
			continue
		}
		itemStart := item.StartUSValue()
		if itemStart <= startUS {
			continue
		}
		if next == 0 || itemStart < next {
			next = itemStart
		}
	}
	return next
}

// plannedEnterFrames reads an enter_frames value the planner stamped, whatever
// numeric type it survived a JSON round-trip as. Absent or non-numeric is 0.
func plannedEnterFrames(params map[string]any) int {
	switch value := params["enter_frames"].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func separateOverlayItemPlan(parent capmodel.OverlayPlan, source capmodel.OverlayItem, index int) (capmodel.OverlayPlan, *overlayItemPublicationMetadata, error) {
	startUS, durationUS := source.StartUS, source.DurationUS
	if durationUS <= 0 {
		startUS = source.StartMs * 1000
		durationUS = (source.EndMs - source.StartMs) * 1000
	}
	if startUS < 0 || durationUS <= 0 {
		return capmodel.OverlayPlan{}, nil, fmt.Errorf("overlay item %q has no positive certified duration", source.ID)
	}
	targetUS := durationUS + overlayItemPaddingUS
	maxDurationUS := maxOverlayItemDurationUS
	if strings.EqualFold(strings.TrimSpace(source.TemplateID), "TIMELINE_DATE_CARD") {
		// Date cards are budgeted to end before the next spoken date. The
		// generic 2s tail would push every capped card to the 5s ceiling and
		// make consecutive dates overlap in the composited timeline. The
		// planner's window is the complete date-card clip.
		targetUS = durationUS
		maxDurationUS = durationUS
	}
	if strings.EqualFold(strings.TrimSpace(source.TemplateID), "IMPORTANT_PHRASE") || source.Kind == "text_phrase" || source.Kind == string(capmodel.KindImportantPhrase) {
		// A short phrase holds a settled tail after the spoken window and never
		// renders shorter than the minimum, so the entrance is visible instead of
		// being cut the moment the voice stops. The entrance is then one third of
		// the FINAL clip: growing the clip slows the animation down instead of
		// leaving settled text parked for the whole tail.
		targetUS = durationUS + shortPhraseAnimationTailUS
		if targetUS < shortPhraseAnimationMinDurationUS {
			targetUS = shortPhraseAnimationMinDurationUS
		}
		if limit := phraseWindowLimitUS(parent, source.ID, startUS, durationUS); limit < targetUS {
			targetUS = limit
		}
		if maxPhraseOverlayDurationUS > 0 && targetUS > maxPhraseOverlayDurationUS {
			targetUS = maxPhraseOverlayDurationUS
		}
		maxDurationUS = targetUS
		// Overlay items may share MotionParams after shallow copies in the
		// semantic planner. Batch windows are prepared concurrently, so never
		// write the child-specific entrance back into the parent/shared map.
		motionParams := make(map[string]any, len(source.MotionParams)+1)
		for key, value := range source.MotionParams {
			motionParams[key] = value
		}
		source.MotionParams = motionParams
		fpsNum, fpsDen := parent.FPSNum, parent.FPSDen
		if fpsNum <= 0 || fpsDen <= 0 {
			fpsNum, fpsDen = 24, 1
		}
		// Preserve the planner's entrance when the final clip is shorter, while
		// allowing the clip's one-third window to slow an entrance if the phrase
		// can safely hold a longer settled tail.
		entrance := int(capoverlay.PhraseEntranceFrames(targetUS, fpsNum, fpsDen))
		if entrance < 1 {
			entrance = 1
		}
		if planned := plannedEnterFrames(source.MotionParams); planned > entrance {
			entrance = planned
		}
		source.MotionParams["enter_frames"] = entrance
	}
	if source.Kind == capmodel.KindSummary {
		// The host exists only to give the summary sidecar a clip. RenderingGen
		// skips the host and expands the rebased points, so the clip must cover
		// the whole summary window instead of the 5s single-item cap.
		targetUS = durationUS
		maxDurationUS = durationUS
	}
	if source.Map != nil {
		// The planner certifies a map window long enough for its camera and all
		// per-pin spoken timing. Preserve that window in the child render; a
		// fixed 8-second clip can truncate later pins and fail map admission.
		targetUS = durationUS
		maxDurationUS = durationUS
	}
	if len(source.ImageLayers) > 0 {
		// Composite children carry staggered windows relative to the parent.
		// Use their actual parent window; the clip duration is data from the
		// certified timeline, not a separate renderer cap.
		targetUS = durationUS
		maxDurationUS = durationUS
	}
	if capmodel.IsChainItemKind(source.Kind) {
		// A chain item carries its segments at absolute plan times, but the
		// child plan is rebased to start at zero: rebase a COPY of the
		// segments (the parent plan's Params map must not be mutated) so
		// both this validation and the RenderingGen window check see
		// child-local times. Keep the full span: truncating a chain to the
		// 5s single-item cap would push later segments outside the child
		// window and fail validation downstream.
		rebased, ok := capmodel.RebaseChainSegments(source.Params, startUS)
		if !ok {
			return capmodel.OverlayPlan{}, nil, fmt.Errorf("overlay item %q chain segments are not decodable", source.ID)
		}
		params := make(map[string]any, len(source.Params))
		for k, v := range source.Params {
			params[k] = v
		}
		source.Params = params
		source.SetChainSegments(rebased)
		targetUS = durationUS
		maxDurationUS = durationUS
	}
	if targetUS > maxDurationUS {
		targetUS = maxDurationUS
	}
	if targetUS <= 0 {
		return capmodel.OverlayPlan{}, nil, fmt.Errorf("overlay item %q has invalid target duration", source.ID)
	}
	child := parent
	child.PlanID = overlayItemChildPlanID(parent.PlanID, index, source.ID)
	child.VideoID = child.PlanID
	child.DurationMS = (targetUS + 999) / 1000
	child.Fingerprint = ""
	child.Items = []capmodel.OverlayItem{source}
	if source.Map == nil && child.SceneBackgrounds != nil {
		if background := child.SceneBackgrounds[strings.TrimSpace(source.SceneID)]; background != nil {
			child.Background = cloneOverlayBackground(background)
		}
	}
	child.SceneBackgrounds = nil
	child.Items[0].StartUS = 0
	child.Items[0].DurationUS = targetUS
	child.Items[0].StartMs = 0
	child.Items[0].EndMs = child.DurationMS
	child.Items[0].RenderKey = ""
	// A folded date/metric reaches the plan only as item params; the renderer
	// lowers attachments from the editorial sidecar. Project it onto the child
	// clip (time zero, this item's window) so the value is actually drawn.
	if err := appendEntityAttachmentComposition(&parent, &child, source, targetUS); err != nil {
		return capmodel.OverlayPlan{}, nil, fmt.Errorf("build child plan for %q: %w", source.ID, err)
	}
	if err := child.Validate(); err != nil {
		return capmodel.OverlayPlan{}, nil, fmt.Errorf("build child plan for %q: %w", source.ID, err)
	}
	metadata := &overlayItemPublicationMetadata{
		JobID:       textutil.FirstNonEmpty(parent.DriveJobID, parent.PlanID),
		ResultJobID: textutil.FirstNonEmpty(parent.ResultJobID, parent.DriveJobID),
		ItemID:      source.ID, ItemKind: source.Kind, MotionID: source.MotionID, EntityID: source.EntityID,
		Text: source.Text, SourceStartUS: startUS, SourceEndUS: startUS + durationUS,
		TargetDurationUS: targetUS,
	}
	if capmodel.IsChainItemKind(source.Kind) {
		if segments, ok := source.Segments(); ok {
			for _, segment := range segments {
				if segment.Kind != string(capmodel.KindEntityImage) && segment.Kind != string(capmodel.KindEntityCard) {
					continue
				}
				metadata.ItemKind = segment.Kind
				metadata.EntityName = strings.TrimSpace(segment.EntityCaption)
				metadata.MotionID = strings.TrimSpace(segment.MotionID)
				break
			}
		}
	}
	if source.EntityRef != nil {
		if metadata.EntityName == "" {
			metadata.EntityName = source.EntityRef.Name
		}
	}
	if source.Map != nil {
		metadata.EntityIDs, metadata.EntityLabels = mapEntityLineage(source.Map)
	}
	return child, metadata, nil
}

func cloneOverlayBackground(source *capmodel.OverlayBackground) *capmodel.OverlayBackground {
	if source == nil {
		return nil
	}
	clone := *source
	clone.Color = append([]float64(nil), source.Color...)
	clone.AssetRefs = append([]capmodel.OverlayAssetRef(nil), source.AssetRefs...)
	if source.Opacity != nil {
		opacity := *source.Opacity
		clone.Opacity = &opacity
	}
	if source.Style != nil {
		clone.Style = make(map[string]any, len(source.Style))
		for key, value := range source.Style {
			clone.Style[key] = value
		}
	}
	return &clone
}

func overlayItemChildPlanID(parentPlanID string, index int, itemID string) string {
	full := fmt.Sprintf("%s:item:%03d:%s", parentPlanID, index, itemID)
	const maxPlanIDBytes = 180
	if len(full) <= maxPlanIDBytes {
		return full
	}
	// Byte-identical to the old direct sha256.Sum256 call: the digest SSOT
	// (godlike/06) centralises SHA-256 in internal/kernel/digest and the
	// delegation is verified golden old==new, so persisted plan IDs do not
	// change.
	sum := digest.SHA256String(full)
	const prefixLimit = 160
	var prefix strings.Builder
	for _, r := range full {
		if prefix.Len()+len(string(r)) > prefixLimit {
			break
		}
		prefix.WriteRune(r)
	}
	return strings.TrimRight(prefix.String(), ":-_") + "-" + sum[:16]
}

// OverlayPlanItemEnqueuer renders every semantic overlay as its own short
// alpha-bearing artifact. It is the only overlay render capability the local
// runner accepts.
type OverlayPlanItemEnqueuer interface {
	EnqueueChrononPlanItems(context.Context, capmodel.OverlayPlan) (contract.RenderReference, error)
}

// EnqueueChrononPlanItems emits one short alpha-bearing artifact per semantic
// overlay. No scene-wide or whole-timeline canvas is made.
func (e *QueueRenderEnqueuer) EnqueueChrononPlanItems(ctx context.Context, plan capmodel.OverlayPlan) (contract.RenderReference, error) {
	candidates := finaljob.OverlayRenderableCandidates(plan)
	if len(candidates) == 0 {
		return contract.RenderReference{}, fmt.Errorf("overlay plan %q has no renderable items", plan.PlanID)
	}
	return e.enqueueStandaloneOverlayItems(ctx, plan, candidates)
}
