package finaljob

// final_job_overlay_manifest.go builds the pure-manifest overlay handoff of
// the final-job PREPARE payload (OVERLAY-MANIFEST-CONTRACT.md §4 cutover):
// ONE certified timeline asset plus the typed manifest document
// (pipelinegen.overlay-manifest.v1) for every item the composition covers,
// instead of one Drive replace row per overlay. Independent replace rows
// survive ONLY for the dedicated-path items (maps, chain), whose renderers
// own separate artifacts and lifecycles.
//
// The wire is fail-closed exactly like the per-item handoff it replaces: a
// missing/unpublished timeline artifact, an uncertified digest, an entry that
// starts after the certified base ends, or a dedicated item without its own
// certified artifact all fail the whole handoff before any remote attempt.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// FinalJobOverlayRuntimeDTO converts the Producer's existing overlay wire
// projection into the versioned FINALIZE DTO. Unknown fields fail closed here
// so the adapter cannot silently drop a new wire field before it reaches the
// Master.
func FinalJobOverlayRuntimeDTO(overlays []any, manifest map[string]any) ([]kerneljob.OverlayRowV1, *kerneljob.OverlayManifestV1, error) {
	if overlays == nil {
		overlays = []any{}
	}
	overlayRaw, err := json.Marshal(overlays)
	if err != nil {
		return nil, nil, fmt.Errorf("encode final_job overlay rows: %w", err)
	}
	var typedOverlays []kerneljob.OverlayRowV1
	decoder := json.NewDecoder(bytes.NewReader(overlayRaw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&typedOverlays); err != nil {
		return nil, nil, fmt.Errorf("final_job overlay rows DTO: %w", err)
	}
	if typedOverlays == nil {
		typedOverlays = []kerneljob.OverlayRowV1{}
	}
	if manifest == nil {
		return typedOverlays, nil, nil
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		return nil, nil, fmt.Errorf("encode final_job overlay manifest: %w", err)
	}
	var typedManifest kerneljob.OverlayManifestV1
	decoder = json.NewDecoder(bytes.NewReader(manifestRaw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&typedManifest); err != nil {
		return nil, nil, fmt.Errorf("final_job overlay manifest DTO: %w", err)
	}
	return typedOverlays, &typedManifest, nil
}

// applyFinalJobOverlayWindowPolicy applies the final-job placement policy to a
// plan the caller already OWNS (see FrozenFinalJobOverlayPlan, which applies it
// to a copy). It must never be called on the durable result's plan directly:
// the render path normalizing its own snapshot while the checkpoint kept the
// un-normalized plan is exactly the divergence the binding digest closes.
//
// The policy runs BEFORE rendering because the pure-manifest wire freezes
// placement at render time (entries document the artifact's frames): the
// composition, the manifest and the payload then all agree on where every item
// sits. Idempotent — the moved window is computed absolutely from the clip
// scene's certified start — so resumed runs can re-apply it safely.
//
// Clip-scene overlays retain their planned windows. Each isolated overlay
// render carries the source clip for its scene as a full-canvas background,
// so replacement windows preserve the clip while placing the card above it.
func applyFinalJobOverlayWindowPolicy(plan *capmodel.OverlayPlan, result *contract.GenerateResult) error {
	if plan == nil {
		return nil
	}
	// Final artifacts r79/r82 showed fully white frames for text_3d_* phrase
	// overlays: the opaque white canvas replaced the stock picture while the
	// phrase itself was not visible. Normalize every 3D phrase motion here, at
	// the Producer boundary, before the render plan is sealed.
	for index := range plan.Items {
		item := &plan.Items[index]
		if item.Kind == "text_phrase" && strings.HasPrefix(item.MotionID, "text_3d_") {
			item.PresetID = "static_text_smoke"
			item.MotionID = ""
			item.MotionParams = nil
			item.RenderKey = ""
		}
	}
	return nil
}

// certifyFinalJobOverlayBatch enforces the deliverable certificate of ONE
// per-scene batch. It is the single authority for that decision: the final-job
// handoff calls it per batch, and the split render calls it before accepting a
// batch set, so the two can never drift.
//
// A batch is deliverable when its bytes are certified and its manifest names
// them:
//   - the manifest is a valid overlay-manifest document (one content one
//     overlay, unique item ids, canonical timeline digest), and
//   - the artifact carries a canonical SHA-256 and a positive size, and
//   - when the manifest declares a timeline digest it names THIS artifact,
//     because the artifact's bytes ARE the certified timeline, and
//   - when the artifact reports a duration it covers every placement — read
//     at the entry's ARTIFACT window (`artifact_in_us/artifact_out_us`, §3
//     packed timeline), because on a packed canvas the plan receipt is a
//     plan-absolute time that legitimately sits far past the artifact's own
//     length. Comparing the plan receipt against the artifact duration is what
//     rejected the r69 per-scene batch ("places ... at 28020500us but the
//     artifact lasts 3000000us" on a 3 s packed scene canvas whose frames the
//     entry addresses at 1275000us..3012500us), and
//   - the frame count, when reported, is a count — `-1` is the wire's
//     "unknown" for a packed scene composite whose frames are only addressable
//     through the manifest windows. Requiring a positive frame count rejected
//     exactly that artifact shape at r63, although the assembler places it by
//     in_us/out_us and never reads a frame count.
//
// One frame of overhang is not a defect (see finalJobArtifactWindowTolerance).
func certifyFinalJobOverlayBatch(batch contract.OverlayBatchRenderReference, fpsNum, fpsDen int) error {
	if batch.Manifest == nil || batch.Artifact == nil {
		return fmt.Errorf("final_job overlay batch %q lacks a certified manifest or artifact", batch.BatchID)
	}
	sha := strings.TrimSpace(batch.Artifact.SHA256)
	if !digest.IsCanonicalSHA256(sha) || batch.Artifact.SizeBytes <= 0 {
		return fmt.Errorf("final_job overlay batch %q is not a certified artifact (sha=%q size=%d)", batch.BatchID, sha, batch.Artifact.SizeBytes)
	}
	if err := batch.Manifest.Validate(); err != nil {
		return fmt.Errorf("final_job overlay batch %q: %w", batch.BatchID, err)
	}
	if timelineSHA := strings.TrimSpace(batch.Manifest.TimelineSHA256); timelineSHA != "" && !strings.EqualFold(timelineSHA, sha) {
		return fmt.Errorf("final_job overlay batch %q certifies %s but its manifest names %s", batch.BatchID, sha, timelineSHA)
	}
	if batch.Artifact.FrameCount < -1 {
		return fmt.Errorf("final_job overlay batch %q reports an impossible frame count %d", batch.BatchID, batch.Artifact.FrameCount)
	}
	if batch.Artifact.DurationUS < 0 {
		return fmt.Errorf("final_job overlay batch %q reports a negative duration %dus", batch.BatchID, batch.Artifact.DurationUS)
	}
	if batch.Artifact.DurationUS > 0 {
		// A manifest window is rounded UP to a frame boundary while the
		// artifact's duration is a frame COUNT, so the last placement can end
		// up to one frame past it: r70 asked for 3,012,500us on a 3,000,000us
		// packed canvas (12,5 ms at 24 fps) and the bytes to serve it exist.
		// Beyond one frame the window names frames the artifact cannot hold.
		tolerance := finalJobArtifactWindowTolerance(fpsNum, fpsDen)
		for _, entry := range batch.Manifest.Entries {
			artifactIn, artifactOut := manifestEntryArtifactWindow(entry)
			if artifactIn < 0 {
				return fmt.Errorf("final_job overlay batch %q places %q at a negative artifact time %dus", batch.BatchID, entry.ItemID, artifactIn)
			}
			if artifactOut > batch.Artifact.DurationUS+tolerance {
				return fmt.Errorf("final_job overlay batch %q places %q at %dus on the artifact but the artifact lasts %dus", batch.BatchID, entry.ItemID, artifactOut, batch.Artifact.DurationUS)
			}
		}
	}
	return nil
}

// manifestEntryArtifactWindow is the entry's span on the CERTIFIED artifact.
// A packed entry (artifact_in_us/artifact_out_us set, §3 packed timeline)
// addresses its frames there; an unpacked artifact is the plan canvas anchored
// at 0, so the plan window IS the artifact window (§3.1).
func manifestEntryArtifactWindow(entry capmodel.OverlayManifestEntry) (int64, int64) {
	if entry.ArtifactInUS != nil && entry.ArtifactOutUS != nil {
		return *entry.ArtifactInUS, *entry.ArtifactOutUS
	}
	return entry.InUS, entry.OutUS
}

// FinalJobOverlayHandoff is the compatibility map boundary for callers which
// still consume the deployed Master map. The production builder uses the typed
// variant below and converts only at MasterPayloadsOf.
func FinalJobOverlayHandoff(ctx context.Context, result *contract.GenerateResult, consumed map[string]struct{}, imageRequested bool) ([]any, map[string]any, error) {
	rows, manifest, err := FinalJobOverlayHandoffTyped(ctx, result, consumed, imageRequested)
	if err != nil {
		return nil, nil, err
	}
	legacyRows, err := finalJobOverlayRowsToLegacy(rows)
	if err != nil {
		return nil, nil, err
	}
	legacyManifest, err := finalJobOverlayManifestToLegacy(manifest)
	if err != nil {
		return nil, nil, err
	}
	return legacyRows, legacyManifest, nil
}

// FinalJobOverlayHandoffTyped returns typed replace rows and a typed overlay
// manifest. Either side may be empty (a plan with no maps/chain emits no rows;
// a plan with only maps/chain emits no manifest), but never both when semantic
// overlays exist.
func FinalJobOverlayHandoffTyped(ctx context.Context, result *contract.GenerateResult, consumed map[string]struct{}, imageRequested bool) ([]kerneljob.OverlayRowV1, *kerneljob.OverlayManifestV1, error) {
	if result == nil || result.OverlayPlan == nil || len(result.OverlayPlan.Items) == 0 {
		return []kerneljob.OverlayRowV1{}, nil, nil
	}
	if result.OverlayRender == nil || (result.OverlayRender.Manifest == nil && len(result.OverlayRender.Items) == 0) {
		return nil, nil, fmt.Errorf("final_job has semantic overlays but no published overlay render artifacts")
	}
	// Identity gate, upstream of every wire decision below: the composition the
	// handoff is about to describe must be the render of THIS sealed plan. Until
	// the digest was bound this check did not exist, so a retry could hand a
	// stale artifact to the compositor and only the unknown-ID check — much
	// later, inside finalJobManifestWire — noticed, by which point the payload
	// was already semantically wrong.
	if strings.TrimSpace(result.OverlayRender.PlanDigest) != "" {
		if err := validateOverlayPlanRenderDigest(result.OverlayPlan, result.OverlayRender); err != nil {
			return nil, nil, fmt.Errorf("final_job overlay render does not bind to the sealed plan: %w", err)
		}
	}
	// Image preflight (the r10 class): promised entity-image overlays must be
	// backed by a verified content address BEFORE a worker attempt exists.
	// The render boundary already verified this plan; the digest-bound marker
	// makes this check free when the plan did not change and still fail-closed
	// when it did.
	if err := FinalJobImagePreflightOnce(ctx, imageRequested, result); err != nil {
		return nil, nil, err
	}
	fpsNum, fpsDen := result.OverlayPlan.FPSNum, result.OverlayPlan.FPSDen
	if fpsNum <= 0 || fpsDen <= 0 {
		return nil, nil, fmt.Errorf("final_job overlay plan has invalid frame rate %d/%d", fpsNum, fpsDen)
	}
	baseFrameCount := int64(0)
	if result.FinalAudio != nil && result.FinalAudio.DurationMS > 0 {
		// The remote composite's base is bounded by the certified final audio.
		// Semantic overlay timing can extend a little past that boundary (for
		// example, a final date card planned against a longer source scene).
		// The worker clamps the last visible window to the actual output
		// (contract §3), so an entry that STARTS past the base is the only
		// hard error here.
		baseFrameCount = int64(result.FinalAudio.DurationMS) * int64(fpsNum) / (1000 * int64(fpsDen))
	}
	// One SSOT admission surface for the finalize handoff: content identity
	// (one overlay per rendered asset — the 2026-09-30 duplicate-image
	// incident class) and the FRAME windows the worker's replace decoder will
	// enforce. Both are fail-closed: a payload that violates either never
	// reaches the remote and can never burn a worker attempt on a guaranteed
	// rejection.
	// One SHA can legitimately recur in non-overlapping windows. Keep every
	// admitted owner, not only the last one: A(0-10), B(20-30), C(5-15)
	// must still reject C against A even though B is the most recent owner.
	admittedContent := make(map[string][]string)
	admittedFrames := make(map[string]FinalJobFrameWindow)
	var manifestWire *kerneljob.OverlayManifestV1
	manifestItems := make(map[string]struct{})
	if result.OverlayRender.Manifest != nil {
		for _, entry := range result.OverlayRender.Manifest.Entries {
			manifestItems[strings.TrimSpace(entry.ItemID)] = struct{}{}
		}
		var err error
		manifestWire, err = finalJobManifestWire(ctx, result, consumed, baseFrameCount, fpsNum, fpsDen, admittedContent, admittedFrames)
		if err != nil {
			return nil, nil, err
		}
	} else if len(result.OverlayRender.Batches) > 0 {
		batchWires := make([]kerneljob.OverlayManifestV1, 0, len(result.OverlayRender.Batches))
		owners := make(map[string]string)
		contentOwners := make(map[string]string)
		batchFrames := make(map[string]FinalJobFrameWindow)
		for _, batch := range result.OverlayRender.Batches {
			fpsNum, fpsDen := 0, 0
			if result.OverlayPlan != nil {
				fpsNum, fpsDen = result.OverlayPlan.FPSNum, result.OverlayPlan.FPSDen
			}
			if err := certifyFinalJobOverlayBatch(batch, fpsNum, fpsDen); err != nil {
				return nil, nil, err
			}
			for _, entry := range batch.Manifest.Entries {
				id := strings.TrimSpace(entry.ItemID)
				if prior, exists := owners[id]; exists {
					return nil, nil, fmt.Errorf("final_job overlay %q belongs to batches %q and %q", id, prior, batch.BatchID)
				}
				if prior, exists := contentOwners[entry.ContentHash]; exists {
					return nil, nil, fmt.Errorf("final_job overlays %q and %q share content; one content one overlay", prior, id)
				}
				owners[id], contentOwners[entry.ContentHash] = batch.BatchID, id
				manifestItems[id] = struct{}{}
			}
			for _, entry := range batch.Manifest.Entries {
				start := entry.InUS * int64(fpsNum) / (1_000_000 * int64(fpsDen))
				end := (entry.OutUS*int64(fpsNum) + 1_000_000*int64(fpsDen) - 1) / (1_000_000 * int64(fpsDen))
				for priorID, prior := range batchFrames {
					// Same-batch windows are validated by the batch's own manifest;
					// only cross-artifact overlaps belong here, so skip early.
					if owners[priorID] == batch.BatchID {
						continue
					}
					if start < prior.End && prior.Start < end {
						return nil, nil, fmt.Errorf("final_job overlay %q overlaps %q across artifacts", entry.ItemID, priorID)
					}
				}
				batchFrames[entry.ItemID] = FinalJobFrameWindow{Start: start, End: end}
			}
			copyResult := *result
			copyResult.OverlayRender = &contract.RenderReference{Manifest: batch.Manifest, Artifact: batch.Artifact}
			wire, err := finalJobManifestWire(ctx, &copyResult, consumed, baseFrameCount, fpsNum, fpsDen, admittedContent, admittedFrames)
			if err != nil {
				return nil, nil, err
			}
			batchWires = append(batchWires, *wire)
		}
		manifestWire = &kerneljob.OverlayManifestV1{SchemaVersion: "pipelinegen.overlay-manifest-set.v1", Manifests: batchWires}
	}
	rows, err := finalJobDedicatedOverlayRowsTyped(ctx, result, consumed, manifestItems, baseFrameCount, fpsNum, fpsDen, admittedContent, admittedFrames)
	if err != nil {
		return nil, nil, err
	}
	return rows, manifestWire, nil
}

// finalJobManifestWire projects the certified timeline artifact and its
// manifest onto the replace handoff. Entries keep their rendered placement
// (plan-absolute in_us/out_us, the same segment the composition rendered);
// the worker projects them onto frames with the §3 grid and replaces those
// windows with the SAME windows of the timeline artifact — every entry reads
// from one artifact, so overlapping entries are idempotent and the baked
// z-order (track) is authoritative.
//
// Two classes of entries are deliberately NOT emitted, and both are safe:
// their frames are simply never placed. Consumed phrase overlays become the
// scene clip itself (finalJobPhraseOverlayClip, referenced by timeline window
// instead of a standalone Drive clip); image-style cards on intermediate clip
// scenes are dropped for the same reason the per-item handoff dropped them —
// mode=replace would cover the source clip that must stay visible.
func finalJobManifestWire(ctx context.Context, result *contract.GenerateResult, consumed map[string]struct{}, baseFrameCount int64, fpsNum, fpsDen int, admittedContent map[string][]string, admittedFrames map[string]FinalJobFrameWindow) (*kerneljob.OverlayManifestV1, error) {
	manifest := result.OverlayRender.Manifest
	if manifest == nil {
		return nil, fmt.Errorf("final_job overlays are not on the manifest wire (missing overlay_manifest)")
	}
	if err := manifest.Validate(); err != nil {
		return nil, fmt.Errorf("final_job overlay manifest: %w", err)
	}
	artifact := result.OverlayRender.Artifact
	if artifact == nil && len(result.OverlayRender.Batches) == 1 && result.OverlayRender.Batches[0].Artifact != nil {
		artifact = result.OverlayRender.Batches[0].Artifact
	}
	if artifact == nil {
		return nil, fmt.Errorf("final_job overlay timeline has no published render artifact")
	}
	sha := strings.TrimSpace(artifact.SHA256)
	assetRef, refErr := finalJobRenderArtifactRef(ctx, artifact)
	if refErr != nil || len(sha) != 64 {
		return nil, fmt.Errorf("final_job overlay timeline is not a certified downloadable artifact: %w", refErr)
	}
	// The asset facts are a contract, not decoration: a multi-artifact
	// manifest set is refused by the worker unless frame_count is a positive
	// count of the artifact it names. A packed canvas reports frame_count=-1
	// in the render receipt (its frames are only addressable through the
	// manifest windows), so the handoff derives the honest grid count from the
	// certified duration — the same round(duration·fps) the worker probes on
	// that very file.
	assetFrames := int64(artifact.FrameCount)
	if assetFrames <= 0 && artifact.DurationUS > 0 && fpsNum > 0 && fpsDen > 0 {
		assetFrames = (artifact.DurationUS*int64(fpsNum) + 500_000*int64(fpsDen)) / (1_000_000 * int64(fpsDen))
	}
	if prior := admittedContent[sha]; len(prior) > 0 {
		return nil, fmt.Errorf("final_job overlays %q and the overlay timeline render the same artifact %s; one image one overlay", strings.Join(prior, ", "), sha)
	}
	admittedContent[sha] = append(admittedContent[sha], "overlay_timeline")

	itemsByID := make(map[string]capmodel.OverlayItem, len(result.OverlayPlan.Items))
	for _, item := range result.OverlayPlan.Items {
		itemsByID[strings.TrimSpace(item.ID)] = item
	}
	frameDenominator := int64(1_000_000 * fpsDen)
	entries := make([]kerneljob.OverlayRowV1, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		item, exists := itemsByID[strings.TrimSpace(entry.ItemID)]
		if !exists {
			// Review IDs include the selected motion, which may be reselected
			// after a cached/parallel render has frozen its manifest. Reconcile
			// year cards by their stable semantic value and time window; require
			// exactly one match so a stale manifest can never bind ambiguously.
			item, exists = finalJobManifestYearItem(entry, result.OverlayPlan.Items)
			if !exists {
				known := make([]string, 0, len(itemsByID))
				for id := range itemsByID {
					known = append(known, id)
				}
				sort.Strings(known)
				return nil, fmt.Errorf("final_job overlay manifest references unknown overlay %q (plan item ids: %s)", entry.ItemID, strings.Join(known, ","))
			}
		}
		sceneShiftUS := finalJobOverlaySceneTimelineShiftUS(result, item.SceneID)
		placementInUS, placementOutUS := entry.InUS+sceneShiftUS, entry.OutUS+sceneShiftUS
		// Coda clips are inserted after the narration scene. An overlay whose
		// planned window ends past that scene boundary would otherwise split the
		// following clip at an arbitrary source timestamp (often off its GOP
		// grid). Keep the rendered overlay frames inside their owning scene.
		sceneEndUS, hasSceneEnd := finalJobOverlaySceneTimelineEndUS(result, item.SceneID)
		if hasSceneEnd && placementOutUS > sceneEndUS {
			trimUS := placementOutUS - sceneEndUS
			placementOutUS = sceneEndUS
			if entry.ArtifactOutUS != nil {
				artifactOutUS := *entry.ArtifactOutUS - trimUS
				entry.ArtifactOutUS = &artifactOutUS
			}
		}
		if placementOutUS <= placementInUS {
			// The clamp left nothing to place. An entry that starts at or past
			// its own scene end was never placeable: silently dropping it hides
			// a Producer/render disagreement until the master is watched
			// (2026-12-09, the fail-closed base bound). Entries that merely end
			// beyond the scene are still trimmed above and kept.
			if hasSceneEnd && placementInUS >= sceneEndUS {
				startFrame := (placementInUS*int64(fpsNum) + frameDenominator - 1) / frameDenominator
				return nil, fmt.Errorf("final_job overlay %q starts at frame %d after the certified base ends at frame %d", entry.ItemID, startFrame, baseFrameCount)
			}
			continue
		}
		// Use the clamped semantic window for frame accounting and wire output.
		entry.OutUS = placementOutUS - sceneShiftUS
		startFrame := (placementInUS*int64(fpsNum) + frameDenominator - 1) / frameDenominator
		endFrame := (placementOutUS*int64(fpsNum) + frameDenominator - 1) / frameDenominator
		if endFrame <= startFrame {
			return nil, fmt.Errorf("final_job overlay %q has an empty frame interval", entry.ItemID)
		}
		if baseFrameCount > 0 {
			if startFrame >= baseFrameCount {
				return nil, fmt.Errorf("final_job overlay %q starts at frame %d after the certified base ends at frame %d", entry.ItemID, startFrame, baseFrameCount)
			}
			if endFrame > baseFrameCount {
				endFrame = baseFrameCount
			}
		}
		// The artifact must own the frames the entry asks for. A packed entry
		// reads its frames at its artifact window, so THAT is the span the
		// artifact's frame count bounds — its plan receipt may legitimately sit
		// far later on the timeline (the r69 batch: a 3 s canvas carrying a
		// 28,020,500us plan receipt).
		windowFrames := endFrame - startFrame
		if ArtifactInUS, artifactOutUS, packed := manifestEntryArtifactPositions(entry); packed {
			windowFrames = (artifactOutUS*int64(fpsNum)+frameDenominator-1)/frameDenominator - (ArtifactInUS * int64(fpsNum) / frameDenominator)
		}
		// One frame of slack, for the same reason the artifact certificate has
		// it: the window is ceil'd on both edges while the certified count is a
		// rounded frame count, so the same span can legitimately measure one
		// frame wider than the artifact's frame budget (r71: 85 measured against
		// 84 certified on a 24 fps grid). Two frames past the budget still name
		// frames the artifact does not contain.
		if assetFrames > 0 && windowFrames > assetFrames+1 {
			return nil, fmt.Errorf("final_job overlay %q has %d certified frames for a %d-frame replace window", entry.ItemID, assetFrames, windowFrames)
		}
		// The artifact owns these frames whether or not the entry is emitted:
		// seed the occupancy map for every entry so dedicated rows can never
		// schedule themselves onto composition frames.
		admittedFrames[entry.ItemID] = FinalJobFrameWindow{Start: startFrame, End: endFrame, SceneID: item.SceneID}
		if _, isConsumed := consumed[strings.TrimSpace(entry.ItemID)]; isConsumed {
			continue
		}
		if entry.Placement != nil {
			return nil, fmt.Errorf("final_job overlay %q requires unsupported spatial placement", entry.ItemID)
		}
		track := entry.Track
		wireEntry := kerneljob.OverlayRowV1{
			ItemID: entry.ItemID, Track: &track, InUS: placementInUS, OutUS: placementOutUS,
			ContentHash: entry.ContentHash, ArtifactInUS: entry.ArtifactInUS,
			ArtifactOutUS: entry.ArtifactOutUS,
		}
		if sceneShiftUS > 0 && wireEntry.ArtifactInUS == nil && wireEntry.ArtifactOutUS == nil {
			// The classic overlay artifact uses timeline coordinates as its source
			// window. Keep reading the original rendered frames while moving their
			// placement after the coda that was inserted before this scene.
			artifactInUS, artifactOutUS := entry.InUS, entry.OutUS
			wireEntry.ArtifactInUS, wireEntry.ArtifactOutUS = &artifactInUS, &artifactOutUS
		}
		entries = append(entries, wireEntry)
	}
	mode := manifest.OverlayMode()
	stream := FinalJobOverlayStreamWire(manifest, artifact)
	asset := finalJobOverlayAssetFromReference(assetRef, artifact, assetFrames, mode, stream)
	// Keep the derived frame count on packed canvases, where the render receipt
	// reports -1 and the worker requires a positive frame grid.
	if assetFrames > 0 {
		asset.FrameCount = assetFrames
	}
	return &kerneljob.OverlayManifestV1{
		SchemaVersion: manifest.SchemaVersion, PlanID: manifest.PlanID,
		VideoID: manifest.VideoID, Mode: mode,
		TimelineSHA256: strings.ToLower(strings.TrimSpace(manifest.TimelineSHA256)),
		Asset:          &asset, Entries: entries, Stream: stream,
	}, nil
}

// finalJobOverlaySceneTimelineShiftUS maps an overlay's original scene-local
// placement onto the expanded final-job timeline. Coda scenes are inserted
// after narration scenes in the audio projection; every later scene moves by
// the cumulative coda duration while its already-rendered overlay frames stay
// at their original artifact offsets.
func finalJobOverlaySceneTimelineShiftUS(result *contract.GenerateResult, sceneID string) int64 {
	if result == nil || result.CanonicalTimeline == nil || strings.TrimSpace(sceneID) == "" {
		return 0
	}
	var originalStartUS int64
	foundOriginal := false
	for _, scene := range result.ResolvedScenes {
		if strings.TrimSpace(scene.ID) == strings.TrimSpace(sceneID) {
			originalStartUS, foundOriginal = scene.TimelineStartUS, true
			break
		}
	}
	if !foundOriginal {
		return 0
	}
	for _, segment := range result.CanonicalTimeline.Segments {
		if strings.TrimSpace(segment.ID) == strings.TrimSpace(sceneID) {
			if shift := segment.TimelineStartUS - originalStartUS; shift > 0 {
				return shift
			}
			return 0
		}
	}
	return 0
}

// finalJobOverlaySceneTimelineEndUS returns the owning canonical scene's end
// on the expanded timeline. Overlay windows must not bleed into an appended
// post segment, because that would cut its source clip at a non-GOP boundary.
func finalJobOverlaySceneTimelineEndUS(result *contract.GenerateResult, sceneID string) (int64, bool) {
	if result == nil || result.CanonicalTimeline == nil || strings.TrimSpace(sceneID) == "" {
		return 0, false
	}
	for _, segment := range result.CanonicalTimeline.Segments {
		if strings.TrimSpace(segment.ID) == strings.TrimSpace(sceneID) && segment.DurationUS > 0 {
			return segment.TimelineStartUS + segment.DurationUS, true
		}
	}
	return 0, false
}

// FinalJobDedicatedOverlayRows builds the independent replace rows for the
// dedicated-path items (maps, chain): their renderers publish one certified
// artifact per item and the worker keeps replacing those windows one clip at
// a time. Every other plan item must be covered by the manifest — a regular
// item without a manifest entry is a broken handoff, not a fallback.
func FinalJobDedicatedOverlayRows(ctx context.Context, result *contract.GenerateResult, consumed, manifestItems map[string]struct{}, baseFrameCount int64, fpsNum, fpsDen int, admittedContent map[string][]string, admittedFrames map[string]FinalJobFrameWindow) ([]any, error) {
	rows, err := finalJobDedicatedOverlayRowsTyped(ctx, result, consumed, manifestItems, baseFrameCount, fpsNum, fpsDen, admittedContent, admittedFrames)
	if err != nil {
		return nil, err
	}
	return finalJobOverlayRowsToLegacy(rows)
}

func finalJobDedicatedOverlayRowsTyped(ctx context.Context, result *contract.GenerateResult, consumed, manifestItems map[string]struct{}, baseFrameCount int64, fpsNum, fpsDen int, admittedContent map[string][]string, admittedFrames map[string]FinalJobFrameWindow) ([]kerneljob.OverlayRowV1, error) {
	plan := result.OverlayPlan
	artifacts := make(map[string]contract.RenderArtifact, len(result.OverlayRender.Items))
	for _, rendered := range result.OverlayRender.Items {
		if rendered.Artifact != nil && strings.TrimSpace(rendered.ItemID) != "" {
			artifacts[strings.TrimSpace(rendered.ItemID)] = *rendered.Artifact
		}
	}
	rows := make([]kerneljob.OverlayRowV1, 0, len(plan.Items))
	itemsByID := make(map[string]capmodel.OverlayItem, len(plan.Items))
	for _, item := range plan.Items {
		itemsByID[strings.TrimSpace(item.ID)] = item
	}
	frameDenominator := int64(1_000_000 * fpsDen)
	type scheduledItem struct {
		index int
		item  capmodel.OverlayItem
	}
	orderedItems := make([]scheduledItem, 0, len(plan.Items))
	for index, item := range plan.Items {
		orderedItems = append(orderedItems, scheduledItem{index: index, item: item})
	}
	sort.SliceStable(orderedItems, func(i, j int) bool {
		return finalJobOverlaySchedulingPriority(orderedItems[i].item) < finalJobOverlaySchedulingPriority(orderedItems[j].item)
	})
	for _, scheduled := range orderedItems {
		index, item := scheduled.index, scheduled.item
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return nil, fmt.Errorf("final_job overlay plan has an item without an ID")
		}
		if _, isConsumed := consumed[id]; isConsumed {
			continue
		}
		if _, covered := manifestItems[id]; covered {
			continue
		}
		artifact, ok := artifacts[id]
		if !ok {
			return nil, fmt.Errorf("final_job overlay %q has no manifest entry and no dedicated render artifact", id)
		}
		sha := strings.TrimSpace(artifact.SHA256)
		assetRef, refErr := finalJobRenderArtifactRef(ctx, &artifact)
		if refErr != nil || len(sha) != 64 {
			return nil, fmt.Errorf("final_job overlay %q is not a certified downloadable artifact: %w", id, refErr)
		}
		if shiftUS := finalJobOverlaySceneTimelineShiftUS(result, item.SceneID); shiftUS > 0 {
			if item.DurationUS > 0 {
				item.StartUS += shiftUS
				item.StartMs = item.StartUS / 1000
				item.EndMs = (item.StartUS + item.DurationUS + 999) / 1000
			} else {
				shiftMS := (shiftUS + 999) / 1000
				item.StartMs += shiftMS
				item.EndMs += shiftMS
			}
		}
		StartUS, EndUS := item.StartUSValue(), item.EndUSValue()
		if sceneEndUS, ok := finalJobOverlaySceneTimelineEndUS(result, item.SceneID); ok && EndUS > sceneEndUS {
			EndUS = sceneEndUS
		}
		if EndUS <= StartUS {
			continue
		}
		startFrame := (StartUS*int64(fpsNum) + frameDenominator - 1) / frameDenominator
		endFrame := (EndUS*int64(fpsNum) + frameDenominator - 1) / frameDenominator
		if artifact.FrameCount > 0 && endFrame-startFrame > int64(artifact.FrameCount) {
			endFrame = startFrame + int64(artifact.FrameCount)
		}
		if baseFrameCount > 0 {
			if startFrame >= baseFrameCount {
				return nil, fmt.Errorf("final_job overlay %q starts at frame %d after the certified base ends at frame %d", id, startFrame, baseFrameCount)
			}
			if endFrame > baseFrameCount {
				endFrame = baseFrameCount
			}
		}
		if endFrame <= startFrame {
			return nil, fmt.Errorf("final_job overlay %q has an empty frame interval", id)
		}
		// Duplicate identity collapse: the same entity can be planned in two
		// scenes and render the same bytes. Replacing the same artifact twice
		// is idempotent, not a reason to kill the video. Collapse only when the
		// content AND the canonical identity agree; a different entity sharing
		// bytes is still a genuine one-image-one-overlay violation.
		if finalJobOverlayDuplicateIdentity(admittedContent[sha], admittedFrames, itemsByID, item, startFrame, endFrame) {
			continue
		}
		// Gate 2 — frame window: a dedicated row replaces its window with its
		// own clip, so it must never share a frame with another dedicated row
		// OR with composition frames (those belong to the timeline artifact).
		var conflictID string
		for otherID, prior := range admittedFrames {
			if startFrame < prior.End && prior.Start < endFrame {
				conflictID = otherID
				break
			}
		}
		if conflictID != "" {
			prior := admittedFrames[conflictID]
			if prior.SceneID != item.SceneID {
				return nil, fmt.Errorf("final_job overlays %q and %q overlap across scenes (%q, %q); cannot preserve both in mode=replace", id, conflictID, item.SceneID, prior.SceneID)
			}
			scheduledStart, scheduledEnd, scheduleErr := ScheduleFinalJobOverlayFrames(result, item, startFrame, endFrame, fpsNum, fpsDen, admittedFrames)
			if scheduleErr != nil {
				if errors.Is(scheduleErr, ErrFinalJobOptionalOverlayNoFreeGap) {
					// Maps, accent cards and fused chains are optional when the scene
					// has no sufficiently large remaining window. Standalone phrase
					// text remains fail-closed because it carries its own surface.
					continue
				}
				return nil, scheduleErr
			}
			startFrame, endFrame = scheduledStart, scheduledEnd
		}
		// Gate 1 — content identity: the same visual may legitimately recur
		// at a different time (the same card for a returning entity), so a
		// shared artifact is a defect only when it would replace the same
		// frames twice. Compare against EVERY admitted window for this SHA,
		// not just the most recent one.
		for _, prior := range admittedContent[sha] {
			priorWindow, tracked := admittedFrames[prior]
			if !tracked || (startFrame < priorWindow.End && priorWindow.Start < endFrame) {
				return nil, fmt.Errorf("final_job overlays %q and %q render the same artifact %s in overlapping windows; one image one overlay", prior, id, sha)
			}
		}
		admittedContent[sha] = append(admittedContent[sha], id)
		admittedFrames[id] = FinalJobFrameWindow{Start: startFrame, End: endFrame, SceneID: item.SceneID}
		row := finalJobOverlayRowFromReference(id, assetRef, artifact, startFrame, endFrame, index+1)
		rows = append(rows, row)
	}
	return rows, nil
}

// finalJobOverlaySchedulingPriority reserves contiguous windows for phrases,
// maps and chains before admitting optional accents that can shrink into the
// remaining gaps. Stable sorting preserves plan order within each class.
func finalJobOverlaySchedulingPriority(item capmodel.OverlayItem) int {
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	switch kind {
	case "phrase", "text_phrase", string(capmodel.KindPhraseChain), string(capmodel.KindMixedChain),
		string(capmodel.KindMap), string(capmodel.KindMapChain):
		return 0
	case "number", "image", "entity_card", "location", "organization":
		return 2
	default:
		return 1
	}
}

func finalJobOverlayAssetFromReference(ref map[string]any, artifact *contract.RenderArtifact, frameCount int64, mode string, stream *kerneljob.OverlayStreamV1) kerneljob.OverlayAssetV1 {
	asset := kerneljob.OverlayAssetV1{
		AssetID:     FinalJobStringValue(ref["asset_id"]),
		DriveFileID: FinalJobStringValue(ref["drive_file_id"]),
		URL:         FinalJobStringValue(ref["url"]), SourceURI: FinalJobStringValue(ref["source_uri"]),
		SHA256: FinalJobStringValue(ref["sha256"]), SizeBytes: finalJobInt64(ref["size_bytes"]),
		DurationMS: (artifact.DurationUS + 999) / 1000, FrameCount: frameCount,
		Mode: mode, AudioMode: "preserve_final_audio",
		Codec: artifact.Codec, Container: artifact.Container,
		PixelFormat: artifact.PixelFormat, AudioStreams: artifact.AudioStreams,
		Width: artifact.Width, Height: artifact.Height,
		FPSNum: artifact.FPSNum, FPSDen: artifact.FPSDen, Stream: stream,
		ProfileID:          FinalJobStringValue(ref["profile_id"]),
		CopyEligible:       boolValue(ref["copy_eligible"]),
		FirstFrameKeyframe: boolValue(ref["first_frame_keyframe"]),
		ClosedGOP:          boolValue(ref["closed_gop"]),
	}
	asset.DurationUS = finalJobInt64(ref["duration_us"])
	return asset
}

func finalJobOverlayRowFromReference(id string, ref map[string]any, artifact contract.RenderArtifact, startFrame, endFrame int64, zIndex int) kerneljob.OverlayRowV1 {
	frameCount := endFrame - startFrame
	if refFrameCount := finalJobInt64(ref["frame_count"]); refFrameCount > 0 && refFrameCount < frameCount {
		frameCount = refFrameCount
	}
	return kerneljob.OverlayRowV1{
		ID: id, AssetID: FinalJobStringValue(ref["asset_id"]),
		DriveFileID: FinalJobStringValue(ref["drive_file_id"]),
		URL:         FinalJobStringValue(ref["url"]), SourceURI: FinalJobStringValue(ref["source_uri"]),
		SHA256: FinalJobStringValue(ref["sha256"]), SizeBytes: finalJobInt64(ref["size_bytes"]),
		DurationUS: finalJobInt64(ref["duration_us"]),
		StartFrame: startFrame, EndFrame: endFrame, FrameCount: frameCount,
		Width: finalJobInt(ref["width"]), Height: finalJobInt(ref["height"]),
		FPSNum: finalJobInt(ref["fps_num"]), FPSDen: finalJobInt(ref["fps_den"]),
		ProfileID:          FinalJobStringValue(ref["profile_id"]),
		CopyEligible:       boolValue(ref["copy_eligible"]),
		FirstFrameKeyframe: boolValue(ref["first_frame_keyframe"]),
		ClosedGOP:          boolValue(ref["closed_gop"]),
		Mode:               "replace", ZIndex: zIndex, AudioMode: "preserve_final_audio",
	}
}

func finalJobOverlayRowsToLegacy(rows []kerneljob.OverlayRowV1) ([]any, error) {
	value, err := finalJobOverlayDTOToLegacy(rows)
	if err != nil {
		return nil, err
	}
	legacy, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("final_job overlay DTO rows have an invalid wire shape")
	}
	return legacy, nil
}

func finalJobOverlayManifestToLegacy(manifest *kerneljob.OverlayManifestV1) (map[string]any, error) {
	if manifest == nil {
		return nil, nil
	}
	value, err := finalJobOverlayDTOToLegacy(manifest)
	if err != nil {
		return nil, err
	}
	legacy, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("final_job overlay manifest DTO has an invalid wire shape")
	}
	return legacy, nil
}

func finalJobOverlayDTOToLegacy(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode final_job overlay compatibility DTO: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var legacy any
	if err := decoder.Decode(&legacy); err != nil {
		return nil, fmt.Errorf("decode final_job overlay compatibility DTO: %w", err)
	}
	normalizeOverlayLegacyNumbers(legacy)
	return legacy, nil
}

func normalizeOverlayLegacyNumbers(value any) {
	switch typed := value.(type) {
	case json.Number:
		return
	case map[string]any:
		for key, item := range typed {
			if number, ok := item.(json.Number); ok {
				if integer, err := number.Int64(); err == nil {
					if key == "track" || key == "z_index" || key == "audio_streams" || key == "width" || key == "height" || key == "fps_num" || key == "fps_den" {
						typed[key] = int(integer)
					} else {
						typed[key] = integer
					}
					continue
				}
				if decimal, err := number.Float64(); err == nil {
					typed[key] = decimal
					continue
				}
			}
			normalizeOverlayLegacyNumbers(item)
		}
	case []any:
		for _, item := range typed {
			normalizeOverlayLegacyNumbers(item)
		}
	}
}
