package finaljob

import (
	"context"
	"fmt"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	overlaystatus "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlaystatus"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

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
	// CF-07: certify the per-cut effect decisions against the sealed plan
	// before any delivery envelope is published.
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	if err := CertifyClipEffectsAudio(ctx, result, nil); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
	if err := CertifyClipEffectsVisual(ctx, result, nil); err != nil {
		return finaljob.PrepareV1{}, finaljob.FinalizeEnvelopeV1{}, err
	}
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
