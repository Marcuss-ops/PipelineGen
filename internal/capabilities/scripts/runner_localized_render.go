package scriptgeneration

import (
	"context"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	"go.uber.org/zap"
)

// enqueueLocalizedRender emits one localized render for a ready (scene,
// language) unit. Callers build the input under the per-unit lock when needed;
// this helper performs no map reads.
func (r *Runner) enqueueLocalizedRender(ctx context.Context, input LocalizedRenderInput) error {
	if r == nil {
		return fmt.Errorf("localized render: runner is nil")
	}
	// A run that did not request a render is a no-op; the preflight already
	// rejects a render-enabled clip run whose enqueuer is absent.
	if !localizedRenderRequested(input.Render) {
		return nil
	}
	if r.localizedRenderEnqueuer == nil {
		return ErrLocalizedRendererNotWired
	}
	if r.frameCertificateReader != nil {
		if err := r.sealFrameGateReceipt(ctx, &input); err != nil {
			return err
		}
	}
	prepared, err := r.prepareLocalizedRenderInput(ctx, input, false)
	if err != nil {
		return err
	}
	input = prepared
	input = bindLocalizedRenderIdentity(input)
	// Cross-scene coalescing: two narrated scenes on the same clip and
	// language (no burned subtitles) share one render at the larger window.
	// The coalescer fans the artifact out to each scene; non-coalescable
	// requests (burn-in, fixed media, resumed units) execute directly.
	if coalescer := r.localizedRenderCoalescer(); coalescer != nil && localizedRenderCoalescable(input) {
		if err := coalescer.enqueue(ctx, input); err != nil {
			return newSceneReadyRenderEnqueueError(err)
		}
		return nil
	}
	return r.enqueueLocalizedRenderDirect(ctx, input)
}

func bindLocalizedRenderIdentity(in LocalizedRenderInput) LocalizedRenderInput {
	startMS, endMS := localizedRenderEffectiveWindow(in)
	identity := renderunits.LocalizedRenderIdentityForPlacement(in.SceneID, in.Language, in.ClipID, in.PlacementIndex, startMS*1000, endMS*1000)
	in.OnRenderReady = renderunits.BindLocalizedRenderResult(in.OnRenderReady, identity, in.SceneIndex)
	in.OnRendered = renderunits.BindLocalizedRenderResult(in.OnRendered, identity, in.SceneIndex)
	in.OnFailed = renderunits.BindLocalizedRenderFailure(in.OnFailed, identity)
	return in
}

func (r *Runner) sealFrameGateReceipt(ctx context.Context, input *LocalizedRenderInput) error {
	clipID := strings.TrimSpace(input.ClipAssetID)
	if clipID == "" {
		clipID = strings.TrimSpace(input.ClipID)
	}
	if clipID == "" {
		return fmt.Errorf("framegate gate2: clip asset id is required")
	}
	cert, found, err := r.frameCertificateReader.FrameCertificate(ctx, clipID)
	if err != nil {
		return fmt.Errorf("framegate gate2: read current certificate for %q: %w", clipID, err)
	}
	if !found {
		return fmt.Errorf("framegate gate2: current certificate for %q is missing", clipID)
	}
	if strings.TrimSpace(cert.AssetID) != clipID {
		return fmt.Errorf("framegate gate2: catalog returned certificate for %q while %q was requested", cert.AssetID, clipID)
	}
	if input.ClipSHA256 != "" && !strings.EqualFold(input.ClipSHA256, cert.SHA256) {
		return fmt.Errorf("framegate gate2: source SHA changed for %q (input %s, catalog %s)", clipID, input.ClipSHA256, cert.SHA256)
	}
	outMS := input.SourceOutMS
	if input.MaxDurationMS > 0 && outMS > input.SourceInMS+input.MaxDurationMS {
		outMS = input.SourceInMS + input.MaxDurationMS
	}
	if outMS <= input.SourceInMS && input.MaxDurationMS > 0 {
		outMS = input.SourceInMS + input.MaxDurationMS
	}
	if outMS <= input.SourceInMS && input.ClipDurationMS > 0 {
		outMS = input.SourceInMS + input.ClipDurationMS
	}
	plan := framegate.Plan{Revision: strings.Join([]string{input.RunID, input.SceneID, clipID, fmt.Sprint(input.SourceInMS), fmt.Sprint(outMS), fmt.Sprint(input.MaxDurationMS)}, ":"),
		Placements: []framegate.Placement{{SceneID: input.SceneID, ClipID: clipID, SourceInMS: input.SourceInMS, SourceOutMS: outMS, Resolved: true}}}
	certs := map[string]framegate.MediaCertificate{clipID: cert}
	verdict := framegate.Gate2(plan, certs)
	if !verdict.Valid || verdict.Receipt == nil {
		return fmt.Errorf("framegate gate2 rejected scene %q: %v", input.SceneID, verdict.Violations)
	}
	if err := framegate.VerifyReceipt(verdict.Receipt, plan, certs); err != nil {
		return fmt.Errorf("framegate gate2 receipt: %w", err)
	}
	input.FrameGateReceipt = verdict.Receipt
	return nil
}

// preflightLocalizedRenderWave seals every resolved placement before callers
// dispatch any render goroutine. The per-enqueue check remains in place to
// catch a certificate that changes after this wave gate, while this pass
// prevents a late invalid placement from allowing earlier scenes to consume
// render capacity.
func (r *Runner) preflightLocalizedRenderWave(ctx context.Context, inputs []LocalizedRenderInput) ([]LocalizedRenderInput, error) {
	sealed := append([]LocalizedRenderInput(nil), inputs...)
	if r == nil || r.frameCertificateReader == nil {
		return sealed, nil
	}
	for i := range sealed {
		if err := r.sealFrameGateReceipt(ctx, &sealed[i]); err != nil {
			return nil, fmt.Errorf("framegate gate2 wave: %w", err)
		}
	}
	return sealed, nil
}

// enqueueLocalizedRenderDirect executes one render without coalescing.
func (r *Runner) enqueueLocalizedRenderDirect(ctx context.Context, input LocalizedRenderInput) error {
	if input.ResumeFrom != nil {
		if recovery, ok := r.localizedRenderEnqueuer.(LocalizedRenderRecoveryEnqueuer); ok {
			if err := recovery.UploadRendered(ctx, input, *input.ResumeFrom); err != nil {
				return newSceneReadyRenderEnqueueError(err)
			}
			return nil
		}
	}
	if err := r.localizedRenderEnqueuer.EnqueueLocalizedRender(ctx, input); err != nil {
		return newSceneReadyRenderEnqueueError(err)
	}
	return nil
}

// Chronon renders locally; the remote final worker assembles and publishes.
const sceneRenderDispatchSealed = false

func (r *Runner) stagedLocalizedRenderForPlacement(result *contract.GenerateResult, sceneID string, lang contract.Language, clipID string, placementIndex int, sourceInUS, sourceOutUS int64) *contract.LocalizedRenderResult {
	if result == nil {
		return nil
	}
	identity := renderunits.LocalizedRenderIdentityForPlacement(sceneID, lang, clipID, placementIndex, sourceInUS, sourceOutUS)
	r.localizedRenderMu.Lock()
	defer r.localizedRenderMu.Unlock()
	return renderunits.FindStagedLocalizedRender(result.LocalizedRenderStaged, identity)
}

func (r *Runner) recordLocalizedRenderReady(ctx context.Context, runID string, exec ExecutionContext, result *contract.GenerateResult, rendered contract.LocalizedRenderResult) error {
	if result == nil || strings.TrimSpace(rendered.LocalPath) == "" || strings.TrimSpace(rendered.SHA256) == "" {
		return fmt.Errorf("localized render ready: local path and sha256 are required")
	}
	// Snapshot under lock, release before I/O.
	r.localizedRenderMu.Lock()
	found := false
	for i := range result.LocalizedRenderStaged {
		v := &result.LocalizedRenderStaged[i]
		if renderunits.LocalizedRenderIdentityForResult(*v) == renderunits.LocalizedRenderIdentityForResult(rendered) {
			*v = rendered
			found = true
			break
		}
	}
	if !found {
		result.LocalizedRenderStaged = append(result.LocalizedRenderStaged, rendered)
	}
	// The render itself is certified (only its publication is pending), so the
	// parent-visible `render` stage is reported completed here too: the upload
	// stage separately owns the publication that has not happened yet.
	recordRenderStageProgress(result, rendered)
	renderProgress := localizedRenderProgressSnapshotLocked(result)
	// Copy for checkpoint outside lock.
	snapshot := *result
	r.localizedRenderMu.Unlock()
	// The durable job row is the surface an operator polls while the run is
	// silent. Project the same certified-unit counter onto it so a render
	// fan-out is not stuck at the voiceover percentage until it finishes.
	r.writeRenderProgress(ctx, runID, renderProgress)

	if err := r.saveLocalizedRenderArtifactCheckpoint(ctx, runID, exec.Attempt, rendered); err != nil {
		return err
	}
	if err := r.saveLocalizedRenderUnitEnvelope(ctx, runID, &snapshot); err != nil {
		if found {
			return fmt.Errorf("localized render ready: checkpoint update: %w", err)
		}
		return fmt.Errorf("localized render ready: checkpoint save: %w", err)
	}
	r.log.Info("localized render staged", zap.String("job_id", exec.JobID), zap.String("scene_id", rendered.SceneID), zap.String("language", string(rendered.Language)), zap.String("clip_id", rendered.ClipID), zap.String("sha256", rendered.SHA256))
	return nil
}

func (r *Runner) localizedRenderProducedForPlacement(result *contract.GenerateResult, sceneID string, lang contract.Language, clipID string, placementIndex int, sourceInUS, sourceOutUS int64) bool {
	if result == nil {
		return false
	}
	identity := renderunits.LocalizedRenderIdentityForPlacement(sceneID, lang, clipID, placementIndex, sourceInUS, sourceOutUS)
	r.localizedRenderMu.Lock()
	defer r.localizedRenderMu.Unlock()
	return renderunits.HasLocalizedRender(result.LocalizedRenders, identity)
}

// localizedRenderProgressLocked returns the number of certified render units
// and the expected total. The caller must hold localizedRenderMu.
func localizedRenderProgressLocked(result *contract.GenerateResult) (int, int) {
	snap := localizedRenderProgressSnapshotLocked(result)
	return snap.Completed + snap.Reused, snap.Total
}

// localizedRenderProgressSnapshotLocked splits the certified render units
// into fresh/cache/failed counters while preserving the fail-safe invariant.
// The caller must hold localizedRenderMu.
func localizedRenderProgressSnapshotLocked(result *contract.GenerateResult) renderProgressSnapshot {
	if result == nil {
		return renderProgressSnapshot{}
	}
	snap := renderProgressSnapshot{Total: result.ExpectedRenderCount}
	for _, rendered := range result.LocalizedRenders {
		if rendered.Reused {
			snap.Reused++
		} else {
			snap.Completed++
		}
	}
	snap.Failed = len(result.LocalizedRenderFailures)
	// Never emit `render 169/5`: a stale or under-counted expectation must
	// yield to the observed terminal unit count (SG-41).
	if snap.Terminal() > snap.Total {
		snap.Total = snap.Terminal()
	}
	return snap
}

// recordLocalizedRender records one certified produced video of the
// localized render fan-out onto the run result. It is the durable proof
// that "this run produced this final MP4" (asset id, sha256, Drive link)
// — the produced video is never orphaned from the run that produced it.
// Fail-closed: the recorder and the result append must both succeed, and
// concurrent fan-out workers are fenced by localizedRenderMu.
func (r *Runner) recordLocalizedRender(ctx context.Context, runID string, exec ExecutionContext, result *contract.GenerateResult, rendered contract.LocalizedRenderResult) error {
	// The localization artifact is certified by its Drive identity, while
	// older clip-render paths also provide a registry AssetID. Do not discard
	// a successfully uploaded MP4 merely because the localization adapter did
	// not mint a second registry id.
	if strings.TrimSpace(rendered.AssetID) == "" && strings.TrimSpace(rendered.DriveFileID) == "" && strings.TrimSpace(rendered.DriveLink) == "" {
		return nil
	}
	if strings.TrimSpace(rendered.AssetID) == "" {
		rendered.AssetID = "drive:" + strings.TrimSpace(rendered.DriveFileID)
	}
	// Snapshot in-memory mutation under lock, release before durable I/O.
	var snapshot *contract.GenerateResult
	renderProgress := renderProgressSnapshot{}
	if result != nil {
		r.localizedRenderMu.Lock()
		removeStagedLocalizedRenderLocked(result, rendered)
		// A durable run may resume after a partial render/upload failure. The
		// resumed attempt can certify the same scene/clip/language again; keep
		// the latest proof for that identity instead of inflating the final
		// render count with artifacts from an earlier attempt.
		replaced := false
		for i := range result.LocalizedRenders {
			existing := result.LocalizedRenders[i]
			if renderunits.LocalizedRenderIdentityForResult(existing) == renderunits.LocalizedRenderIdentityForResult(rendered) {
				result.LocalizedRenders[i] = rendered
				replaced = true
				break
			}
		}
		if !replaced {
			result.LocalizedRenders = append(result.LocalizedRenders, rendered)
		}
		accumulateLocalizedRenderMetrics(result, rendered)
		recordRenderStageProgress(result, rendered)
		renderProgress = localizedRenderProgressSnapshotLocked(result)
		snap := *result
		snapshot = &snap
		r.localizedRenderMu.Unlock()
	}
	r.writeRenderProgress(ctx, runID, renderProgress)
	// Durable lineage: the produced video is an OperationRender artifact
	// joinable on (scene_id, language, asset_id) like every other produced
	// artifact of the run. No lock held — recorder serialises internally.
	if err := r.recordArtifactOperation(ctx, exec, ArtifactOperation{
		// A fixed intro/outro can fan out several source clips under the
		// same scene and language. ClipID is part of the operation identity
		// so each produced MP4 has its own durable lineage row.
		OperationID: artifactOperationID(exec.Attempt, OperationRender, rendered.SceneID, string(rendered.Language), rendered.ClipID),
		Kind:        OperationRender,
		SceneID:     rendered.SceneID,
		Language:    rendered.Language,
		AssetID:     rendered.AssetID,
		Status:      "COMPLETED",
	}); err != nil {
		return err
	}
	if err := r.saveLocalizedRenderArtifactCheckpoint(ctx, runID, exec.Attempt, rendered); err != nil {
		return err
	}
	// Persist immediately after each certified unit, not only when the whole
	// fan-out joins. This makes a successful render/upload visible to resume
	// after a process crash in a later sibling. Uses snapshot so no lock held.
	if snapshot != nil {
		if err := r.saveLocalizedRenderUnitEnvelope(ctx, runID, snapshot); err != nil {
			return fmt.Errorf("localized render: checkpoint save: %w", err)
		}
	}
	return nil
}

func removeStagedLocalizedRenderLocked(result *contract.GenerateResult, rendered contract.LocalizedRenderResult) {
	if result == nil {
		return
	}
	for i := range result.LocalizedRenderStaged {
		v := result.LocalizedRenderStaged[i]
		if renderunits.LocalizedRenderIdentityForResult(v) == renderunits.LocalizedRenderIdentityForResult(rendered) {
			result.LocalizedRenderStaged = append(result.LocalizedRenderStaged[:i], result.LocalizedRenderStaged[i+1:]...)
			return
		}
	}
}

// accumulateLocalizedRenderMetrics records both child work and the enclosing
// fan-out wall span. Child durations are summed as WorkMS; the parent wall is
// first-start to last-finish and therefore remains correct under concurrency.
func accumulateLocalizedRenderMetrics(result *contract.GenerateResult, rendered contract.LocalizedRenderResult) {
	if result == nil || result.RenderMetrics == nil {
		return
	}
	if rendered.WallMS > 0 {
		result.RenderMetrics.WorkMS += rendered.WallMS
	}
	if rendered.QueueWaitMS > 0 {
		result.RenderMetrics.QueueWaitMS += rendered.QueueWaitMS
	}
	if !rendered.StartedAt.IsZero() && (result.RenderFirstStartedAt.IsZero() || rendered.StartedAt.Before(result.RenderFirstStartedAt)) {
		result.RenderFirstStartedAt = rendered.StartedAt
	}
	if !rendered.FinishedAt.IsZero() && rendered.FinishedAt.After(result.RenderLastFinishedAt) {
		result.RenderLastFinishedAt = rendered.FinishedAt
	}
	if !result.RenderFirstStartedAt.IsZero() && !result.RenderLastFinishedAt.IsZero() {
		result.RenderMetrics.WallMS = result.RenderLastFinishedAt.Sub(result.RenderFirstStartedAt).Milliseconds()
	}
}

// applyLocalizedRenderLinkLocked projects one certified render onto the shared
// scene clip reference, but ONLY when that render is the run's
// SOURCE-language variant of the clip.
//
// The scene clip reference IS the source clip: one video, one language. A run
// renders one variant per (clip, language), so the previous "the newest render
// wins" rule made this language-less field carry whichever language finished
// last — and every language's document that fell back to this field showed one
// arbitrary, usually foreign, video. The per-language links are carried by
// GenerateResult.LocalizedRenders and read per language by the document
// projection (localizedRenderLinksFor); only the source-language render
// legitimately replaces the source clip's own link.
//
// A run whose source language is unknown (restored legacy checkpoints) keeps
// the accept-any-render behaviour so those results are not silently dropped.
func applyLocalizedRenderLinkLocked(result *contract.GenerateResult, rendered contract.LocalizedRenderResult) {
	if result == nil || strings.TrimSpace(rendered.DriveLink) == "" {
		return
	}
	if source := strings.TrimSpace(string(result.SourceLanguage)); source != "" &&
		strings.TrimSpace(string(rendered.Language)) != source {
		// A translated variant of this clip is a different deliverable and
		// must never overwrite the source clip's identity in the scene graph.
		return
	}
	for _, scene := range result.Scenes {
		if scene.Clip != nil && scene.Clip.ID == rendered.ClipID {
			scene.Clip.DriveLink = rendered.DriveLink
		}
		for _, clip := range scene.Clips {
			if clip != nil && clip.ID == rendered.ClipID {
				clip.DriveLink = rendered.DriveLink
			}
		}
	}
}
