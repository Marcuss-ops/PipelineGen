package finaljob

import (
	"context"
	"fmt"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	overlaystatus "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlaystatus"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// finalJobSceneBuilder owns one pass over the canonical timeline. It keeps the
// three visual decisions (fixed media, clip-only, concrete stock) separate so
// the payload orchestration stays readable and each lane can be tested without
// rebuilding the whole handoff. It changes no wire field and no ordering.
// finalJobMasterCapabilities is the negotiated Master V2 contract used at the
// Producer-side preflight gate. It is a variable only so contract tests can
// simulate a Master that does not offer a capability; production uses the
// deployed default and never broadens it silently.
var finalJobMasterCapabilities = finaljob.DefaultMasterCapabilities()

// enforceFinalJobV2DryRun is the single client-side preflight gate: it checks
// the exact canonical plan string that will be handed off, against the same
// runtime assets, with the negotiated Master capabilities. No I/O happens
// here, so a deterministic refusal cannot leave a remote job behind.
func enforceFinalJobV2DryRun(compiledPlan string, runtimeAssets []finaljob.RuntimeAssetV1) error {
	report := DryRunFinalJobPlanStrict([]byte(compiledPlan), runtimeAssets, finalJobMasterCapabilities)
	if err := report.Error(); err != nil {
		return fmt.Errorf("final_job V2 dry-run refused handoff before submit: %w", err)
	}
	return nil
}

type finalJobSceneBuilder struct {
	ctx                    context.Context
	req                    contract.GenerateRequest
	result                 *contract.GenerateResult
	resolver               FinalJobAssetResolver
	stockPoolFolderID      string
	renderLanguage         string
	renderLanguageErr      error
	scenesByID             map[string]contract.Scene
	remoteScenes           []FinalJobRemoteScene
	runtimeAssets          []finaljob.RuntimeAssetV1
	seenRuntimeAssets      map[string]bool
	stockBoundWindowsMS    map[string]int64
	consumedPhraseOverlays map[string]struct{}
	clipOrdinal            int
	plannedDurationMS      int64
	scriptText             strings.Builder
	// poolFiles caches the Drive listing of stockPoolFolderID, and poolExpanded
	// records that at least one pool slot was materialized locally. An expanded
	// pool needs no remote shuffle, and shipping PlanStockPool afterwards would
	// re-introduce the `stockpool:<file id>` handoff the Master cannot resolve.
	poolFiles    []FinalJobStockFile
	poolFilesSet bool
	poolExpanded bool
	stockAssets  map[string]map[string]any
	// invalidStockPoolAssets memoizes pool files that cannot be resolved. A
	// folder with one bad entry used to retry that entry for every remaining
	// window of the scene; the builder scope is a single plan compilation, so
	// a transient error is not cached beyond it.
	invalidStockPoolAssets map[string]error
}

func newFinalJobSceneBuilder(ctx context.Context, req contract.GenerateRequest, result *contract.GenerateResult, resolver FinalJobAssetResolver, stockPoolFolderID string) *finalJobSceneBuilder {
	scenesByID := make(map[string]contract.Scene, len(result.Scenes))
	for _, scene := range result.Scenes {
		scenesByID[scene.ID] = scene
	}
	// The remote video is built from ONE language: the certified renders of the
	// source language, or the single render language the run produced. The
	// decision is made once here instead of per scene, and an ambiguous run is
	// reported by the clip-only path rather than silently resolved.
	renderLanguage, renderLanguageErr := FinalJobRenderLanguage(req, result)
	return &finalJobSceneBuilder{
		ctx: ctx, req: req, result: result, resolver: resolver,
		stockPoolFolderID: stockPoolFolderID,
		renderLanguage:    renderLanguage, renderLanguageErr: renderLanguageErr,
		scenesByID:             scenesByID,
		remoteScenes:           make([]FinalJobRemoteScene, 0, len(result.CanonicalTimeline.Segments)),
		runtimeAssets:          make([]finaljob.RuntimeAssetV1, 0),
		seenRuntimeAssets:      make(map[string]bool),
		stockBoundWindowsMS:    make(map[string]int64),
		consumedPhraseOverlays: make(map[string]struct{}),
		stockAssets:            make(map[string]map[string]any),
		invalidStockPoolAssets: make(map[string]error),
	}
}

func (b *finalJobSceneBuilder) appendSegments() error {
	matchedPostSegments := make(map[string]bool, len(b.req.MediaPlan.PostSegments))
	seenCanonicalScenes := make(map[string]bool, len(b.result.CanonicalTimeline.Segments))
	lastCanonicalSceneID := ""
	for _, segment := range b.result.CanonicalTimeline.Segments {
		if sourceID, isPostSegment := finalJobPostSegmentSourceSceneID(segment.ID); isPostSegment {
			if !seenCanonicalScenes[sourceID] || lastCanonicalSceneID != sourceID {
				return fmt.Errorf("final_job post-segment audio scene %q is not immediately after its narration scene", segment.ID)
			}
			matchedPostSegments[sourceID] = true
		} else {
			seenCanonicalScenes[strings.TrimSpace(segment.ID)] = true
			lastCanonicalSceneID = strings.TrimSpace(segment.ID)
		}
		if err := b.appendSegment(segment); err != nil {
			return err
		}
	}
	for _, post := range b.req.MediaPlan.PostSegments {
		segmentID := strings.TrimSpace(post.SegmentID)
		if segmentID == "" {
			return fmt.Errorf("final_job post_segments entry has no segment_id")
		}
		if !matchedPostSegments[segmentID] {
			return fmt.Errorf("final_job post_segments reference %q, which has no clip-only coda on the canonical timeline", segmentID)
		}
	}
	return nil
}

// cloneFinalJobAssetMap copies a shared asset reference before a placement
// adds fields to it. The map is reused by every scene bound to the same SHA;
// mutating it in place made one scene's cut the asset's duration for all.
func cloneFinalJobAssetMap(asset map[string]any) map[string]any {
	if asset == nil {
		return nil
	}
	cloned := make(map[string]any, len(asset)+4)
	for key, value := range asset {
		cloned[key] = value
	}
	return cloned
}

func (b *finalJobSceneBuilder) appendSegment(segment capabilityaudio.TimelineSegment) error {
	localScene, sceneExists := b.scenesByID[segment.ID]
	if _, isPostSegment := finalJobPostSegmentSourceSceneID(segment.ID); isPostSegment {
		return b.appendFixedSegment(segment, localScene)
	}
	fixedMedia := segment.FixedMedia || (sceneExists && localScene.ExecutionMode.IsFixedMedia())
	if !fixedMedia && !sceneExists {
		return fmt.Errorf("final_job scene %q has no generated scene", segment.ID)
	}
	if fixedMedia {
		return b.appendFixedSegment(segment, localScene)
	}
	if !sceneExists {
		return fmt.Errorf("final_job scene %q has no generated scene", segment.ID)
	}
	poolSlot := b.stockPoolFolderID != "" && (localScene.Stock != nil && localScene.Stock.PoolSlot || b.req.MediaMode == scriptpkg.MediaModeStockOnly)
	if poolSlot {
		// Expand the pool here: the Producer owns the folder and the certified
		// assets, so it can hand over concrete clips the Master only has to
		// play. There is deliberately NO opaque fallback: `stockpool:<file id>`
		// is resolved by the Master's asset bridge, which does not know the
		// Producer's catalog (tickets 03 and 19). A pool the Producer cannot
		// expand is refused now, before voice, overlays and render are spent.
		return b.appendExpandedStockPoolScene(segment, localScene, localScene.Stock == nil || !localScene.Stock.PoolSlot)
	}
	if b.req.MediaMode == scriptpkg.MediaModeStockOnly && !hasFinalJobStockBinding(localScene.Stock) {
		return fmt.Errorf("final_job stock_only scene %q has no stock binding (folder or concrete); refusing to route it through the clip path", segment.ID)
	}
	if renderunits.SceneVisualClipsAreStockOnly(localScene) && !hasFinalJobStockBinding(localScene.Stock) {
		return fmt.Errorf("final_job scene %q has only stock-marked clips and no stock binding (folder or concrete)", segment.ID)
	}
	if !hasFinalJobStockBinding(localScene.Stock) {
		// Defense in depth for the 2026-12-06 v26 run: the payload bound these
		// scenes to stock, the projection lost the binding, and the builder
		// quietly routed the epilogue through the clip-only path. Naming the
		// loss here makes the failure point at the binding instead of at a
		// missing certified clip.
		if b.req.MediaMode != scriptpkg.MediaModeClipOnly && declaredStockBindingForSegment(b.req.StockBindings, segment.ID) {
			return fmt.Errorf("STOCK_BINDING_LOST: final_job scene %q declares a stock binding in the payload but reached the builder without one; refusing to route it through the clip-only path", segment.ID)
		}
		return b.appendClipScene(segment, localScene)
	}
	return b.appendConcreteStockScene(segment, localScene)
}

// declaredStockBindingForSegment reports whether the payload explicitly bound
// this segment (or scene id) to stock.
func declaredStockBindingForSegment(bindings []scriptpkg.StockBindingInput, segmentID string) bool {
	segmentID = strings.TrimSpace(segmentID)
	if segmentID == "" {
		return false
	}
	for _, binding := range bindings {
		if strings.TrimSpace(binding.SegmentID) == segmentID || strings.TrimSpace(binding.SceneID) == segmentID {
			return true
		}
	}
	return false
}

// finalJobFixedClipPlacement is one bound extract of a fixed-media section. The
// window is the placement's own certified duration, never the section policy.
type finalJobFixedClipPlacement struct {
	AssetID    string
	SourceInUS int64
	DurationUS int64
}

func (b *finalJobSceneBuilder) appendFixedSegment(segment capabilityaudio.TimelineSegment, localScene contract.Scene) error {
	fixedClips := make([]finalJobFixedClipPlacement, 0)
	// Keep the original clips in their declared order, but fit them inside the
	// fixed-media segment's canonical timeline duration. The physical Drive
	// asset can be longer than the authored window (for example, a 10-second
	// intro cut from a 27-second source clip).
	for _, intent := range segment.EffectiveAudioIntents() {
		AssetID := strings.TrimSpace(intent.ClipAssetID)
		if AssetID == "" {
			continue
		}
		fixedClips = append(fixedClips, finalJobFixedClipPlacement{
			AssetID: AssetID, SourceInUS: intent.SourceInUS,
			DurationUS: intent.TimelineDurationUS,
		})
	}
	if len(fixedClips) == 0 {
		for _, clip := range localScene.Clips {
			if clip != nil && strings.TrimSpace(clip.ID) != "" {
				fixedClips = append(fixedClips, finalJobFixedClipPlacement{AssetID: strings.TrimSpace(clip.ID)})
			}
		}
	}
	if len(fixedClips) == 0 && localScene.Clip != nil && strings.TrimSpace(localScene.Clip.ID) != "" {
		fixedClips = append(fixedClips, finalJobFixedClipPlacement{AssetID: strings.TrimSpace(localScene.Clip.ID)})
	}
	if len(fixedClips) == 0 {
		return fmt.Errorf("fixed scene %q has no clip assets", segment.ID)
	}
	remainingMS := (segment.DurationUS + 999) / 1000
	// A multi-clip fixed section mixes extracts of different lengths (45s and
	// 70s in the Garlasco intro): every placement carries its own certified
	// window, so the section duration is their sum. Using one scene window for
	// every clip replayed the first 45s window on the next 70s extract and the
	// final job rejected the certified render.
	authoredWindowMS := finalJobFixedPlaybackWindowMS(localScene)
	// A single scene policy window cannot describe one clip per placement: with
	// several extracts the per-placement durations are the only per-clip
	// authority. A one-clip section keeps the policy path, and so does a section
	// whose placements carry no window at all (silent fixed sections).
	placementTotalMS, placementWindows := finalJobFixedPlacementTotalMS(fixedClips)
	placementWindows = placementWindows && len(fixedClips) > 1
	if placementWindows {
		// The timeline and the scene must agree with the certified placements.
		// A shorter section would silently drop trailing clips; a longer one
		// would invent video the placements do not cover.
		toleranceMS := finalJobFixedClipDurationToleranceMS * int64(len(fixedClips))
		if segment.DurationUS > 0 && absFinalJobInt64(remainingMS-placementTotalMS) > toleranceMS {
			return fmt.Errorf("fixed scene %q canonical duration %dms does not match its %d certified placement windows (%dms)", segment.ID, remainingMS, len(fixedClips), placementTotalMS)
		}
		// For fixed sections with an explicit window on every placement, the
		// canonical timeline segment and its certified placement windows are the
		// timing authorities. The localized scene's DurationMS can describe the
		// source scene before those windows are projected (for example, a
		// 34,686ms source scene projected onto 34,500ms of certified placements).
		// The segment/window check above still rejects a real plan mismatch; using
		// stale scene metadata here rejects a plan whose actual placements agree.
		remainingMS = placementTotalMS
	} else if authoredWindowMS > 0 {
		// The compiled timeline can still carry the whole physical asset for a
		// silent fixed section (no audio intent to clamp it), while the local
		// scene owns its authored playback window. That policy is the sealed
		// authority (it is what the localized render was bounded to): never
		// request more fixed video than the authored cut, or a 12s outro asks
		// for the 53s source asset and the final job rejects the certified
		// render. Without per-placement windows the policy applies to each
		// bound clip, so the section total is the window times the count.
		if authoredTotalMS := authoredWindowMS * int64(len(fixedClips)); authoredTotalMS > 0 && authoredTotalMS < remainingMS {
			remainingMS = authoredTotalMS
		}
	}
	if !placementWindows && localScene.ExecutionMode.IsFixedMedia() && localScene.DurationMS > 0 && localScene.DurationMS < remainingMS {
		remainingMS = localScene.DurationMS
	}
	if remainingMS <= 0 {
		return fmt.Errorf("fixed scene %q has no positive canonical duration", segment.ID)
	}
	emitted := 0
	for i, fixed := range fixedClips {
		if remainingMS <= 0 {
			break
		}
		// The requested playback window is this placement's own audio intent.
		// It is the only honest comparison target for the localized render; the
		// scene policy window is only a fallback for a placement that carries
		// no window, and 0 keeps the complete-clip sentinel.
		requestedWindowMS := int64(0)
		if fixed.DurationUS > 0 {
			requestedWindowMS = (fixed.DurationUS + 999) / 1000
		} else if authoredWindowMS > 0 {
			requestedWindowMS = authoredWindowMS
		}
		if requestedWindowMS > remainingMS {
			requestedWindowMS = remainingMS
		}
		placementInMS := fixed.SourceInUS / 1000
		placementOutMS := placementInMS + requestedWindowMS
		asset, err := resolveFinalJobFixedMediaAssetForPlacement(b.ctx, b.resolver, b.result, segment.ID, fixed.AssetID, b.renderLanguage, i, placementInMS, placementOutMS, requestedWindowMS)
		if err != nil {
			return fmt.Errorf("resolve intro clip %s: %w", fixed.AssetID, err)
		}
		durationMS, _ := asset["duration_ms"].(int64)
		if durationMS <= 0 {
			return fmt.Errorf("fixed intro/outro clip %q has no certified physical duration", fixed.AssetID)
		}
		sceneMS := min(durationMS, remainingMS)
		if requestedWindowMS > 0 {
			sceneMS = min(sceneMS, requestedWindowMS)
		}
		// A localized render is frame/packet rounded: a clip whose physical
		// duration is a few ms short of its requested window still belongs to
		// that window. Extend the LAST fixed clip to the canonical remainder
		// (within the same 50 ms tolerance the fixed-media asset check uses)
		// instead of failing the final job; otherwise the video would
		// accumulate a shortfall against the canonical audio timeline.
		if i == len(fixedClips)-1 {
			if shortfall := remainingMS - sceneMS; shortfall > 0 && shortfall <= finalJobFixedClipDurationToleranceMS {
				sceneMS = remainingMS
			}
		}
		// The fixed-section resolver can return a shared reference; the window
		// belongs to this placement, so never write it into the shared map.
		asset = cloneFinalJobAssetMap(asset)
		if fixed.SourceInUS > 0 {
			asset["source_in_ms"] = fixed.SourceInUS / 1000
		}
		// The source clip file may cover a much longer archive window than its
		// authored intro beat. Carry the exact clip window into the render
		// contract; otherwise the first clip consumes the whole intro and later
		// beats are silently omitted (or appear as overlapping source footage).
		asset["source_out_ms"] = fixed.SourceInUS/1000 + sceneMS
		asset["duration_ms"] = sceneMS
		b.remoteScenes = append(b.remoteScenes, CompositeVideoScene(fmt.Sprintf("scene-%04d", b.clipOrdinal), b.clipOrdinal, "clip", asset, sceneMS, "Protected intro clip"))
		if err := appendFinalJobRuntimeAssetTyped(&b.runtimeAssets, b.seenRuntimeAssets, "clip", asset); err != nil {
			return err
		}
		b.plannedDurationMS += sceneMS
		remainingMS -= sceneMS
		b.clipOrdinal++
		emitted++
	}
	// Every certified placement must reach the plan: an early zero residual used
	// to drop trailing clips without any error.
	if emitted != len(fixedClips) {
		return fmt.Errorf("fixed scene %q emitted %d of %d placements (%dms section)", segment.ID, emitted, len(fixedClips), placementTotalMS)
	}
	if remainingMS > 0 {
		return fmt.Errorf("fixed scene %q clips are %dms shorter than its canonical duration", segment.ID, remainingMS)
	}
	return nil
}

// finalJobFixedPlacementTotalMS sums the per-placement certified windows. The
// boolean is true only when EVERY placement carries an explicit window, so a
// silent fixed section (placements described by the whole physical asset) keeps
// the legacy scene-policy path.
func finalJobFixedPlacementTotalMS(clips []finalJobFixedClipPlacement) (int64, bool) {
	totalMS := int64(0)
	all := len(clips) > 0
	for _, clip := range clips {
		if clip.DurationUS <= 0 {
			all = false
			continue
		}
		totalMS += (clip.DurationUS + 999) / 1000
	}
	return totalMS, all
}

func absFinalJobInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// finalJobFixedPlaybackWindowMS returns the authored per-clip playback window
// of a protected fixed-media scene. The physical asset can be much longer than
// the authored cut (a 12s outro pulled from a 53s source), so the policy — not
// the catalog duration — is the honest target for the certified localized
// render. A zero window keeps the complete-clip sentinel.
func finalJobFixedPlaybackWindowMS(scene contract.Scene) int64 {
	if scene.FixedPlayback != nil && scene.FixedPlayback.SourceOutMS > scene.FixedPlayback.SourceInMS {
		return scene.FixedPlayback.SourceOutMS - scene.FixedPlayback.SourceInMS
	}
	if scene.Clip != nil && scene.Clip.SourceOutMS > scene.Clip.SourceInMS {
		return scene.Clip.SourceOutMS - scene.Clip.SourceInMS
	}
	return 0
}

// finalJobPoolChunkMS bounds one concrete window taken from a stock pool. The
// library clips are 5 s long; the 200 ms margin keeps the authored window
// inside the measured duration, the same rule the fixed-section window check
// enforces on the preflight side (tickets 10 and 16).
const finalJobPoolChunkMS int64 = 4800

// FinalJobStockFolderLister lists the video files of a Drive folder. The final
// job uses it to expand a stock pool into concrete clips the Master only has to
// play: the folder-only handoff (`stockpool:<file id>`) is resolved by the
// Master's asset bridge, which does not know the Producer's catalog, so a
// certified pool still died in PUBLISHING_DOCUMENTS (2026-12-06, tickets 03 and
// 18). A resolver that cannot list is a hard error: the Producer must never
// re-emit the opaque slot its own catalog cannot certify.
type FinalJobStockFolderLister interface {
	ListFinalJobStockFolder(ctx context.Context, folderID string) ([]FinalJobStockFile, error)
}

// appendExpandedStockPoolScene materializes a pool slot as a sequence of
// concrete stock scenes. One 5 s clip repeated for a three-minute scene is
// worse than the pool it replaces, so the expansion cycles the folder listing
// and gives every window its own asset. The chunk boundaries sum exactly to the
// scene duration, so the canonical audio timeline is unchanged. A pool that
// cannot be listed or resolved fails closed here; no opaque slot is emitted.
func (b *finalJobSceneBuilder) appendExpandedStockPoolScene(segment capabilityaudio.TimelineSegment, localScene contract.Scene, appendText bool) error {
	files, err := b.stockPoolCandidates()
	if err != nil {
		return err
	}
	sceneMS := (segment.DurationUS + 999) / 1000
	if sceneMS <= 0 {
		return fmt.Errorf("final_job stock pool scene %q has no positive canonical duration", segment.ID)
	}
	sceneText := firstFinalJobValue(localScene.Text[b.req.SourceLanguage], b.req.Title, localScene.ID)
	// Every scene starts at a different point of the listing, so two scenes of
	// the same video do not show the same clips in the same order.
	start := 0
	if len(files) > 0 {
		start = (localScene.Index * 7) % len(files)
	}
	remaining := sceneMS
	placed := 0
	cursor := 0
	missesSincePlacement := 0
	var lastErr error
	delivery := finalJobPlanDelivery()
	minFrameUS := finaljob.FrameDurationUSAtFPS(1, int64(delivery.FPS.Num), int64(delivery.FPS.Den))
	minFrameMS := (minFrameUS + 999) / 1000
	for remaining > 0 {
		if placed > 0 && remaining < minFrameMS {
			// The final canonical millisecond range can end partway through an
			// output frame. Keep it on the preceding stock placement so the plan
			// never asks the Master to packet-copy a sub-frame source window.
			last := &b.remoteScenes[len(b.remoteScenes)-1]
			last.DurationSeconds += float64(remaining) / 1000
			b.plannedDurationMS += remaining
			break
		}
		if missesSincePlacement >= len(files) {
			if lastErr != nil {
				return fmt.Errorf("final_job stock pool %q: no resolvable asset for the remaining %dms of scene %q (scanned %d candidates; last error: %w)",
					b.stockPoolFolderID, remaining, segment.ID, len(files), lastErr)
			}
			return fmt.Errorf("final_job stock pool %q: no resolvable asset for the remaining %dms of scene %q (scanned %d candidates)",
				b.stockPoolFolderID, remaining, segment.ID, len(files))
		}
		file := files[(start+cursor)%len(files)]
		cursor++
		asset, visibleMS, err := b.stockPoolAsset(file.ID)
		if err != nil || visibleMS <= 0 {
			missesSincePlacement++
			if err != nil {
				lastErr = err
			}
			continue
		}
		missesSincePlacement = 0
		chunk := remaining
		if chunk > visibleMS {
			chunk = visibleMS
		}
		sceneID := fmt.Sprintf("scene-%04d", b.clipOrdinal)
		b.stockBoundWindowsMS[sceneID] = chunk
		if err := appendFinalJobRuntimeAssetTyped(&b.runtimeAssets, b.seenRuntimeAssets, "stock", asset); err != nil {
			return err
		}
		b.remoteScenes = append(b.remoteScenes, CompositeVideoScene(sceneID, b.clipOrdinal, "stock", asset, chunk, sceneText))
		b.plannedDurationMS += chunk
		b.clipOrdinal++
		remaining -= chunk
		placed++
	}
	if appendText && sceneText != "" {
		b.scriptText.WriteString(sceneText)
		b.scriptText.WriteByte('\n')
	}
	b.poolExpanded = true
	return nil
}

// stockPoolCandidates lists the pool folder once. Every failure is a typed
// error: an unwired lister, a Drive read error and an empty folder are all
// reasons the Producer cannot certify a concrete hand-off, and the opaque
// `stockpool:` slot is exactly what tickets 03/19 removed.
func (b *finalJobSceneBuilder) stockPoolCandidates() ([]FinalJobStockFile, error) {
	if b.poolFilesSet {
		return b.poolFiles, nil
	}
	folderID := strings.TrimSpace(b.stockPoolFolderID)
	if folderID == "" {
		return nil, fmt.Errorf("STOCK_POOL_MISSING_FOLDER: final_job stock pool has no Drive folder id")
	}
	lister, ok := b.resolver.(FinalJobStockFolderLister)
	if !ok {
		return nil, fmt.Errorf("STOCK_POOL_NOT_EXPANDABLE: final_job stock pool %q: the resolver cannot list stock folders; refusing the opaque stockpool: handoff", folderID)
	}
	files, err := lister.ListFinalJobStockFolder(b.ctx, folderID)
	if err != nil {
		return nil, fmt.Errorf("STOCK_POOL_NOT_EXPANDABLE: final_job stock pool %q: list folder: %w", folderID, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("STOCK_POOL_EMPTY: final_job stock pool %q lists no video files; refusing the opaque stockpool: handoff", folderID)
	}
	b.poolFiles = files
	b.poolFilesSet = true
	return files, nil
}

// stockPoolAsset resolves one pool file and returns its playable window.
func (b *finalJobSceneBuilder) stockPoolAsset(id string) (map[string]any, int64, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, 0, fmt.Errorf("final_job stock pool entry has no file id")
	}
	if asset, ok := b.stockAssets[id]; ok {
		// The asset's duration_ms is the physical file. The playable window of
		// this pool entry is the bound field, so a cached lookup cannot widen
		// the scene back to the whole source.
		windowMS := finalJobInt64(asset["bound_duration_ms"])
		if windowMS <= 0 {
			windowMS = finalJobInt64(asset["duration_ms"])
		}
		return asset, windowMS, nil
	}
	if cachedErr, bad := b.invalidStockPoolAssets[id]; bad {
		return nil, 0, cachedErr
	}
	asset, err := resolveFinalJobStockAsset(b.ctx, b.resolver, id)
	if err != nil {
		b.rememberInvalidStockPoolAsset(id, err)
		return nil, 0, err
	}
	if asset == nil {
		err = fmt.Errorf("final_job stock pool file %q resolved no metadata", id)
		b.rememberInvalidStockPoolAsset(id, err)
		return nil, 0, err
	}
	durationMS := finalJobInt64(asset["duration_ms"])
	if durationMS <= 0 {
		durationMS = (finalJobInt64(asset["duration_us"]) + 999) / 1000
	}
	visibleMS := durationMS - 200
	if visibleMS > finalJobPoolChunkMS {
		visibleMS = finalJobPoolChunkMS
	}
	// A positive millisecond window can still contain no complete output
	// frame (for example, a 20 ms tail after the safety margin). Skip that pool
	// entry before plan compilation; the caller will try the next certified
	// file instead of handing the Master a source window it cannot packet-copy.
	delivery := finalJobPlanDelivery()
	minFrameUS := finaljob.FrameDurationUSAtFPS(1, int64(delivery.FPS.Num), int64(delivery.FPS.Den))
	if visibleMS*1000 < minFrameUS {
		err = fmt.Errorf("final_job stock pool file %q has no complete output frame after the safety margin (visible %dms)", id, visibleMS)
		b.rememberInvalidStockPoolAsset(id, err)
		return nil, 0, err
	}
	// Same rule as post_segments: a bound stock window is a placement, never a
	// mutation of the asset's physical duration.
	asset = cloneFinalJobAssetMap(asset)
	asset["start_ms"] = int64(0)
	asset["bound_duration_ms"] = visibleMS
	b.stockAssets[id] = asset
	return asset, visibleMS, nil
}

// rememberInvalidStockPoolAsset memoizes a failed pool lookup for the rest of
// this plan compilation. Cancellation/deadline errors are intentionally not
// cached: they describe the run, not the file.
func (b *finalJobSceneBuilder) rememberInvalidStockPoolAsset(id string, err error) {
	if err == nil || b.ctx.Err() != nil {
		return
	}
	if b.invalidStockPoolAssets == nil {
		b.invalidStockPoolAssets = make(map[string]error)
	}
	b.invalidStockPoolAssets[id] = err
}

func (b *finalJobSceneBuilder) appendClipScene(segment capabilityaudio.TimelineSegment, localScene contract.Scene) error {
	// Clip-only scene: the runtime receives the clip THIS pipeline produced,
	// never the unmodified source clip from the library.
	var asset map[string]any
	var durationMS int64
	asset, durationMS, err := clipSceneRuntimeAsset(b.ctx, b.resolver, b.result, b.renderLanguage, b.renderLanguageErr, segment.ID)
	if err != nil {
		if b.req.AllowOriginalSourceClipFallback {
			if sourceAsset, sourceDurationMS, ok, sourceErr := b.originalSourceClipVisual(localScene); sourceErr != nil {
				return fmt.Errorf("final_job scene %q original source clip fallback: %w", segment.ID, sourceErr)
			} else if ok {
				asset, durationMS = sourceAsset, sourceDurationMS
			}
		}
	}
	if asset == nil {
		// Text-only narration beats in a clip-only documentary have no source
		// video of their own. Use the next protected clip's already-certified
		// localized render as their visual bed, keeping the narration beat in
		// the canonical timeline without sending an unmodified source clip.
		if visual, visualDurationMS, ok, visualErr := b.nextCertifiedClipVisual(localScene); visualErr != nil {
			return visualErr
		} else if ok {
			asset, durationMS = visual, visualDurationMS
		} else {
			// A phrase-only scene has no source video to localize. Its certified
			// full-frame phrase render is already the visual for that scene, so
			// hand that video to the compositor as the clip and don't overlay the
			// same animation a second time.
			var overlayID string
			var phraseOK bool
			var overlayErr error
			asset, durationMS, overlayID, phraseOK, overlayErr = finalJobPhraseOverlayClip(b.ctx, b.result, segment.ID)
			if overlayErr != nil {
				return overlayErr
			}
			if !phraseOK {
				// Keep the original clip error but say why the phrase-only fallback
				// did not apply: it needs exactly one text_phrase item for this
				// scene with a certified copy-eligible video artifact. Returning the
				// bare clip error hid that reason.
				return fmt.Errorf("%w; phrase-only fallback did not apply for scene %q (need exactly one text_phrase item with a certified copy-eligible video artifact)", err, segment.ID)
			}
			b.consumedPhraseOverlays[overlayID] = struct{}{}
		}
	}
	// A certified scene render often contains only the selected source clip's
	// original duration, while its narration can be much longer. Repeat that
	// same pipeline-produced visual in bounded chunks to fill the canonical
	// scene duration; otherwise the final video ends before the certified audio
	// and later overlays are lost.
	remainingMS := (segment.DurationUS + 999) / 1000
	if remainingMS <= 0 {
		return fmt.Errorf("final_job clip-only scene %q has no positive canonical duration", segment.ID)
	}
	for remainingMS > 0 {
		chunkMS := min(durationMS, remainingMS)
		b.remoteScenes = append(b.remoteScenes, CompositeVideoScene(fmt.Sprintf("scene-%04d", b.clipOrdinal), b.clipOrdinal, "clip", asset, chunkMS, firstFinalJobValue(localScene.Text[b.req.SourceLanguage], b.req.Title, localScene.ID)))
		b.plannedDurationMS += chunkMS
		b.clipOrdinal++
		remainingMS -= chunkMS
	}
	if err := appendFinalJobRuntimeAssetTyped(&b.runtimeAssets, b.seenRuntimeAssets, "clip", asset); err != nil {
		return err
	}
	if text := localScene.Text[b.req.SourceLanguage]; text != "" {
		b.scriptText.WriteString(text)
		b.scriptText.WriteByte('\n')
	}
	return nil
}

func (b *finalJobSceneBuilder) originalSourceClipVisual(scene contract.Scene) (map[string]any, int64, bool, error) {
	var ids []string
	if scene.Clip != nil && strings.TrimSpace(scene.Clip.ID) != "" {
		ids = append(ids, strings.TrimSpace(scene.Clip.ID))
	}
	for _, clip := range scene.Clips {
		if clip != nil && strings.TrimSpace(clip.ID) != "" {
			ids = append(ids, strings.TrimSpace(clip.ID))
		}
	}
	seen := make(map[string]struct{}, len(ids))
	unique := ids[:0]
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	ids = unique
	if len(ids) == 0 {
		return nil, 0, false, nil
	}
	if len(ids) != 1 {
		return nil, 0, false, fmt.Errorf("expected one source clip for the scene, found %d", len(ids))
	}
	asset, err := resolveFinalJobAsset(b.ctx, b.resolver, ids[0])
	if err != nil {
		return nil, 0, false, err
	}
	durationMS := finalJobInt64(asset["duration_ms"])
	if durationMS <= 0 {
		return nil, 0, false, fmt.Errorf("source clip %q has no certified positive duration", ids[0])
	}
	return asset, durationMS, true, nil
}

// nextCertifiedClipVisual gives a text-only clip-mode scene a visual from the
// next fixed-media scene. This is used for narration bridges that precede the
// clip they introduce; the localized render is already certified and carries
// the target-language treatment, so no raw media fallback is possible.
func (b *finalJobSceneBuilder) nextCertifiedClipVisual(scene contract.Scene) (map[string]any, int64, bool, error) {
	if b == nil || b.result == nil || scene.Clip != nil || len(scene.Clips) != 0 {
		return nil, 0, false, nil
	}
	for _, candidate := range b.result.Scenes {
		if candidate.Index <= scene.Index || !candidate.ExecutionMode.IsFixedMedia() {
			continue
		}
		for _, unit := range renderunits.RenderUnitsForScene(candidate) {
			if unit.Clip == nil {
				continue
			}
			rendered, ok := CertifiedLocalizedRenderForClip(b.result, candidate.ID, unit.Clip.ID, b.renderLanguage)
			if !ok {
				continue
			}
			asset, durationMS, err := RenderedClipAssetRef(b.ctx, b.resolver, rendered, candidate.ID)
			if err != nil {
				return nil, 0, false, err
			}
			return asset, durationMS, true, nil
		}
	}
	return nil, 0, false, nil
}

func (b *finalJobSceneBuilder) appendConcreteStockScene(segment capabilityaudio.TimelineSegment, localScene contract.Scene) error {
	sceneText := firstFinalJobValue(localScene.Text[b.req.SourceLanguage], b.req.Title, localScene.ID)
	sceneMS := (segment.DurationUS + 999) / 1000
	// The selected stock file is handed to the remote compositor unchanged.
	// Clip card styling and subtitle renders never replace a stock binding.
	stockAsset, stockWindowMS, err := finalJobStockBindingAsset(b.ctx, b.resolver, localScene.Stock)
	if err != nil {
		return fmt.Errorf("final_job scene %q: %w", segment.ID, err)
	}
	if localScene.Stock != nil && localScene.Stock.DurationMs <= 0 && localScene.Stock.EndMs <= localScene.Stock.StartMs && sceneMS > 0 {
		stockWindowMS = sceneMS
	}
	// The binding window is Producer-local metadata: it is keyed by the
	// generated scene id and never added to the asset the Master receives.
	// The compiled plan repeats this immutable range as contiguous, frame-exact
	// placements when the canonical voiceover runs longer than the window.
	SceneID := fmt.Sprintf("scene-%04d", b.clipOrdinal)
	b.stockBoundWindowsMS[SceneID] = stockWindowMS
	// The Master owns the Drive bytes and materializes the frame-exact source
	// windows declared by the compiled plan. The Producer never downloads,
	// cuts or re-encodes stock locally.
	if err := appendFinalJobRuntimeAssetTyped(&b.runtimeAssets, b.seenRuntimeAssets, "stock", stockAsset); err != nil {
		return err
	}
	b.remoteScenes = append(b.remoteScenes, CompositeVideoScene(SceneID, b.clipOrdinal, "stock", stockAsset, sceneMS, sceneText))
	b.plannedDurationMS += sceneMS
	b.clipOrdinal++
	if text := localScene.Text[b.req.SourceLanguage]; text != "" {
		b.scriptText.WriteString(text)
		b.scriptText.WriteByte('\n')
	}
	return nil
}

// finalJobPreflight validates the canonical inputs and records the overlay
// gate before any expensive work starts. It returns the three facts the later
// phases need instead of recomputing them.
func finalJobPreflight(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult) (string, bool, bool, error) {
	if result == nil || result.CanonicalTimeline == nil || result.CanonicalTimeline.DurationUS <= 0 {
		return "", false, false, fmt.Errorf("final_job requires a canonical timeline with positive duration")
	}
	// Audio is optional for render-only runs (for example phrase animation
	// previews). When present, retain the certified mux checks below. The
	// canonical video timeline remains the duration authority when audio is off.
	hasFinalAudio := result.FinalAudio != nil && result.FinalAudio.DurationMS > 0
	// The finalizer muxes this single canonical mix at video time zero. A
	// non-zero encoded PTS would shift the voiceover against every scene even
	// when the reported duration matches, so reject it before handing off to 51.
	if hasFinalAudio && result.FinalAudio.StartPTS != 0 {
		return "", false, false, fmt.Errorf("final_job final audio start_pts is %d, want 0 for voiceover alignment", result.FinalAudio.StartPTS)
	}
	if len(result.Scenes) == 0 {
		return "", false, false, fmt.Errorf("final_job has no generated scenes")
	}
	stockPoolFolderID, err := finalJobStockPoolFolder(req)
	if err != nil {
		return "", false, false, err
	}
	imageRequested := FinalJobImageRequested(req)
	var preflightWarnings []string
	if budget := result.PhraseOverlayBudget; budget != nil && budget.Shortfall > 0 {
		preflightWarnings = append(preflightWarnings, fmt.Sprintf(
			"phrase overlay shortfall: requested %d, materialized %d, missing %d",
			budget.Requested, budget.Materialized, budget.Shortfall))
	}
	overlaystatus.Update(runID, func(status *overlaystatus.Status) {
		status.Stage = "preflight"
		status.Requested = OverlayStatusRequest(req)
		status.Audit = result.OverlayAudit
		status.Plan = OverlayStatusPlanSummary(result.OverlayPlan)
	})
	if err := FinalJobEntityImageGate(result.OverlayAudit, imageRequested); err != nil {
		overlaystatus.Update(runID, func(status *overlaystatus.Status) {
			status.Stage = "preflight_failed"
			status.Error = err.Error()
			status.Preflight = &overlaystatus.Preflight{Passed: false, Error: err.Error()}
		})
		return "", false, false, err
	}
	if imageRequested {
		if err := FinalJobImagePreflightOnce(ctx, true, result); err != nil {
			overlaystatus.Update(runID, func(status *overlaystatus.Status) {
				status.Stage = "preflight_failed"
				status.Error = err.Error()
				status.Preflight = &overlaystatus.Preflight{Passed: false, Error: err.Error()}
			})
			return "", false, false, err
		}
		imageRequired := result.OverlayAudit != nil && result.OverlayAudit.EntityImages != nil && result.OverlayAudit.EntityImages.Required
		if !imageRequired && !finalJobPlanHasImageItems(result.OverlayPlan) {
			preflightWarnings = append(preflightWarnings, "entity images are optional; no verified image overlays were found, continuing with text-only cards")
		}
	}
	overlaystatus.Update(runID, func(status *overlaystatus.Status) {
		status.Stage = "preflight_passed"
		status.Error = ""
		status.Preflight = &overlaystatus.Preflight{Passed: true, Warnings: preflightWarnings}
	})
	return stockPoolFolderID, hasFinalAudio, imageRequested, nil
}

func finalJobPlanHasImageItems(plan *capmodel.OverlayPlan) bool {
	if plan == nil {
		return false
	}
	for _, item := range plan.Items {
		kind := strings.ToLower(strings.TrimSpace(item.Kind))
		if strings.Contains(kind, "image") || len(item.ImageLayers) > 0 || len(item.AssetRefs) > 0 {
			return true
		}
	}
	return false
}

// finalJobFinalizePayload turns the scene plan into the two Master payloads.
// It is the only place that serializes the compiled plan and the runtime
// assets; the scene builder never sees the wire DTO.
func finalJobFinalizeEnvelope(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult, builder *finalJobSceneBuilder, preparers []FinalJobVideoSegmentPreparer, hasFinalAudio, imageRequested bool) (finaljob.PrepareV1, finaljob.FinalizeEnvelopeV1, error) {
	remoteScenes := builder.remoteScenes
	runtimeAssets := builder.runtimeAssets
	seenRuntimeAssets := builder.seenRuntimeAssets
	var audioRef map[string]any
	stockBoundWindowsMS := builder.stockBoundWindowsMS
	clipOrdinal := builder.clipOrdinal
	scriptText := builder.scriptText
	consumedPhraseOverlays := builder.consumedPhraseOverlays
	if clipOrdinal == 0 {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("final_job produced no remote scenes")
	}
	if err := EnforceFinalJobMinimumSceneDuration(remoteScenes, 100); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	plannedDurationMS := FinalJobSceneDurationMS(remoteScenes)
	if hasFinalAudio {
		// AAC-LC container padding can extend the final audio file beyond the
		// canonical scene timeline by up to three 1024-sample frames (~64 ms).
		// Accept that container tail on the audio-longer side only; the compiled
		// plan keeps the canonical PCM/video timeline and trims the audio tail.
		if delta := plannedDurationMS - result.FinalAudio.DurationMS; delta < -finalJobAudioContainerPaddingToleranceMS || delta > capabilityaudio.FinalAudioDurationToleranceMS {
			return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("final_job scene duration %dms does not match certified final audio %dms (tolerance -%dms/+%dms)", plannedDurationMS, result.FinalAudio.DurationMS, finalJobAudioContainerPaddingToleranceMS, capabilityaudio.FinalAudioDurationToleranceMS)
		}
		if err := EnforceFinalJobPreflight(remoteScenes, result.FinalAudio.DurationMS); err != nil {
			return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
		}
		var err error
		audioRef, err = FinalJobAudioAsset(ctx, *result.FinalAudio)
		if err != nil {
			return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
		}
		if err := appendFinalJobRuntimeAssetTyped(&runtimeAssets, seenRuntimeAssets, "final_audio", audioRef); err != nil {
			return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
		}
	} else if delta := plannedDurationMS*1000 - result.CanonicalTimeline.DurationUS; delta < -capabilityaudio.FinalAudioDurationToleranceUS || delta > capabilityaudio.FinalAudioDurationToleranceUS {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("final_job scene duration %dms does not match canonical timeline %dus", plannedDurationMS, result.CanonicalTimeline.DurationUS)
	}
	typedOverlays, typedOverlayManifest, err := FinalJobOverlayHandoffTyped(ctx, result, consumedPhraseOverlays, imageRequested)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	runtimeAssets, err = appendFinalJobTypedOverlayRuntimeAssets(runtimeAssets, seenRuntimeAssets, typedOverlays, typedOverlayManifest)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	// Master 51's deployed build may predate source_uri propagation in the
	// future-asset plan. Keep the canonical field and mirror it into url for
	// that worker path so assets do not fall back to master_asset_bridge.
	exposeFinalJobTypedSourceURLs(runtimeAssets)
	if audioRef == nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("final_job V2 worker submission requires certified final audio")
	}
	// Build, align, prune and prepare the plan IN MEMORY. Every step mutates the
	// same *FinalJobCompiledPlan; the payload is serialized exactly once at the
	// end, together with the digest the Master verifies. Re-encoding between
	// steps used to make the hand-off pay three json.Marshal calls per job.
	// A pool that was expanded into concrete scenes keeps no remote shuffle: the
	// scenes already carry their clips, and PlanStockPool would send the Master
	// back to the `stockpool:` handoff its bridge rejects (tickets 03 and 18).
	// A folder that produced no concrete scene is the same opaque handoff in a
	// different shape: fail here, before voice/render are spent, rather than
	// emitting plan.StockPool for a Master that cannot resolve the Producer's
	// folder identity.
	if folderID := strings.TrimSpace(builder.stockPoolFolderID); folderID != "" && !builder.poolExpanded {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("STOCK_POOL_NOT_EXPANDED: final_job stock pool %q produced no concrete scenes; the Master cannot resolve the opaque stockpool identity", folderID)
	}
	planStockPoolFolderID := ""
	compiledPlanObject, stockAssetIDs, err := buildFinalJobCompiledPlanTyped(remoteScenes, typedOverlays, typedOverlayManifest, *result.FinalAudio, audioRef, result.CanonicalTimeline.DurationUS, planStockPoolFolderID, stockBoundWindowsMS)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	if err := finalJobSealCompiledPlan(compiledPlanObject, remoteScenes, stockAssetIDs); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	// The runtime refs are content-addressed (SHA), while the plan may still
	// carry the fragment work ids used while building it. Bind both to the
	// same canonical identities before the Master sees the plan; otherwise the
	// copy-only assembler rejects segment-0000 with "manifest binding is not
	// exact" even though the prefetched bytes are correct.
	if err := alignFinalJobCompiledPlanAssetIDs(compiledPlanObject, runtimeAssets); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	retainedRuntimeAssets, err := retainFinalJobRuntimeAssets(compiledPlanObject, runtimeAssets)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	runtimeAssets = retainedRuntimeAssets
	if len(preparers) > 0 && preparers[0] != nil {
		runtimeAssets, err = prepareFinalJobVideoSegments(ctx, compiledPlanObject, runtimeAssets, preparers[0])
		if err != nil {
			return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("prepare non-stock final_job segments: %w", err)
		}
		// Prepared refs are added after the initial source-URL projection.
		// Mirror their signed HTTPS source_uri into url as well: deployed
		// Master workers that predate source_uri propagation otherwise fall
		// back to master_asset_bridge for the velox-asset:// placeholder.
		exposeFinalJobTypedSourceURLs(runtimeAssets)
	}
	if err := reconcileFinalJobPlanAssetDurations(compiledPlanObject, runtimeAssets); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, fmt.Errorf("reconcile final_job physical asset durations before handoff: %w", err)
	}
	// DRY-RUN OF THE COMPILER (ticket 07). At this point both documents the
	// Master needs are final: the sealed, prepared plan and the runtime asset
	// list that carries its bytes. Nothing has been serialized or submitted, so
	// this is the last moment to refuse a plan the Master would fail in
	// PUBLISHING_DOCUMENTS. The check reads the same validators the seal used and
	// adds the one fact the seal cannot see: whether every plan asset is
	// locatable and consistent in the payload beside it.
	dryRun := DryRunFinalJobPlan(*compiledPlanObject, runtimeAssets)
	if err := dryRun.Error(); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	if len(dryRun.Warnings) > 0 || len(dryRun.Unverified) > 0 {
		notes := make([]string, 0, len(dryRun.Warnings)+len(dryRun.Unverified))
		for _, warning := range dryRun.Warnings {
			notes = append(notes, warning.String())
		}
		notes = append(notes, dryRun.Unverified...)
		overlaystatus.Update(runID, func(status *overlaystatus.Status) {
			if status.Preflight == nil {
				status.Preflight = &overlaystatus.Preflight{Passed: true}
			}
			status.Preflight.Warnings = append(status.Preflight.Warnings, notes...)
		})
	}
	compiledPlan, compiledPlanSHA, err := marshalFinalJobCompiledPlan(compiledPlanObject)
	if err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	// Ticket #140: the Producer-side client re-validates the exact bytes it is
	// about to hand off with the same strict decoder and capability profile the
	// Master uses. This is still pure (no submit, render, transfer or upload),
	// but it now also rejects unknown fields, unsupported schema/capabilities,
	// audio-timeline drift and mixed avcC identities before any GPU work is
	// submitted. The canonical JSON above is the only document checked, so the
	// verified SHA is the SHA the Master will receive.
	if err := enforceFinalJobV2DryRun(compiledPlan, runtimeAssets); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	attempt := 1
	if result.RemoteFinalJob != nil && result.RemoteFinalJob.Attempt > 0 {
		attempt = result.RemoteFinalJob.Attempt
	}
	key := FinalJobAttemptIdempotencyKey(req.IdempotencyKey, runID, attempt, compiledPlanSHA)
	videoName := FinalJobVideoName(req, runID)
	script := strings.TrimSpace(scriptText.String())
	// The stable PREPARE keys are assembled from the typed contract, never from
	// a hand-built map: a renamed or misspelled field is a compile error, not a
	// Master 422 discovered in production.
	prepare := finaljob.PrepareV1{
		IdempotencyKey:           key,
		JobType:                  "video.render.v2",
		RenderOnly:               true,
		VideoName:                videoName,
		ScriptText:               script,
		CompiledRenderPlanJSON:   compiledPlan,
		CompiledRenderPlanSHA256: compiledPlanSHA,
	}
	// The Master has a strict FINALIZE DTO. Overlay and legacy runtime hints
	// stay inside its opaque runtime_payload; the worker's executable timing
	// source is compiled_render_plan_json above.
	runtimePayload := finaljob.RuntimePayloadV1{
		VideoName:  videoName,
		ScriptText: script,
		Overlays:   typedOverlays,
	}
	if typedOverlayManifest != nil {
		runtimePayload.OverlayManifest = typedOverlayManifest
	}
	if hasFinalAudio {
		runtimePayload.RuntimeAudio = &finaljob.RuntimeAudioV1{
			VoiceoverAssetID:         strings.TrimSpace(result.FinalAudio.AssetID),
			VoiceoverVolume:          1.0,
			VoiceoverDurationSeconds: float64(result.FinalAudio.DurationMS) / 1000,
		}
	}
	// The runtime asset list stays the dynamic transport document: each entry
	// carries Master-forward-compatible metadata in RuntimeAssetV1.Additional.
	// It remains typed until MasterPayloadsOf crosses the transport boundary.
	finalize := finaljob.FinalizeEnvelopeV1{
		IdempotencyKey: key + "-finalize",
		RuntimeAssets:  runtimeAssets,
		RuntimePayload: runtimePayload,
	}
	// The submitted envelope IS the durable diagnostic surface. Writing a
	// second copy under /tmp made a temporary path look authoritative and
	// lost the evidence whenever the host cleaned it up.
	return prepare, finalize, nil
}
