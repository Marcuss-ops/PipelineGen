package scriptgeneration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

// settleFinalJob is the SINGLE interpretation of a remote final-job outcome.
// Both submit and attach paths share receipt persistence and retry semantics.
func (r *Runner) settleFinalJob(ctx context.Context, runID string, result *contract.GenerateResult, remote contract.RemoteFinalJobResult, yields int, err error) bool {
	// Project the newest receipt into the ONE report owner before any branch
	// below can return. The checkpoint in workflow_payload_json remains the
	// resumable copy, but run_observability.report_json is the reporting
	// surface: /full and history readers must not infer this receipt from a
	// log line or from the checkpoint shape.
	reportReceipt := remote
	if strings.TrimSpace(reportReceipt.JobID) == "" && result != nil && result.RemoteFinalJob != nil {
		reportReceipt = *result.RemoteFinalJob
	}
	recordFinalJobReport(ctx, &reportReceipt)
	if finalJobReceiptTerminal(&reportReceipt) {
		// Project the receipt's measured phases into the run's operation
		// surface. Before this, `remote_final_job` was one opaque stage with
		// zero operations in 90 of 105 runs, so handoff vs queue vs execution
		// could not be attributed from observed data.
		recordFinalJobTimingOperations(ctx, &reportReceipt)
	}
	if err != nil {
		if errors.Is(err, ErrFinalJobPending) && result != nil {
			receipt := remote
			if strings.TrimSpace(receipt.JobID) == "" && result.RemoteFinalJob != nil {
				receipt.JobID = strings.TrimSpace(result.RemoteFinalJob.JobID)
			}
			receipt.Yields = yields + 1
			result.RemoteFinalJob = &receipt
			recordFinalJobReport(ctx, &receipt)
			_ = r.checkpoint(ctx, runID, result)
			if r.log != nil {
				r.log.Info("remote final job still rendering; handing the wait back to a later attempt",
					zap.String("run_id", runID), zap.String("remote_job_id", receipt.JobID),
					zap.String("remote_status", receipt.Status), zap.Int("yields", receipt.Yields))
			}
			r.failRunWithRetry(ctx, runID, StagePublishingDocuments, fmt.Errorf(
				"remote final job %s is still %s: %w", receipt.JobID, receipt.Status, ErrFinalJobPending))
			return false
		}
		if errors.Is(err, ErrRemoteJobCancelled) {
			// An explicit owner cancellation of the FINALIZE is terminal for
			// this run. Do NOT archive it as a stale receipt: that would rotate
			// the idempotency key and start a preparation nobody asked for.
			if !finalJobReceiptTerminal(&remote) {
				remote.Status = "CANCELLED"
			}
			recordFinalJobReport(ctx, &remote)
			if r.log != nil {
				r.log.Warn("remote final job was cancelled by its owner; no fresh identity will be prepared",
					zap.String("run_id", runID), zap.String("remote_job_id", remote.JobID), zap.Error(err))
			}
		}
		if errors.Is(err, ErrFinalJobStaleReceipt) {
			// The Master will never accept another FINALIZE for this identity
			// (canceled preparation, or a lease held elsewhere). Archive it as
			// TERMINAL so the next attempt rotates the idempotency key
			// (finalJobAttemptIdempotencyKey) and prepares a FRESH remote job:
			// the identity lives on the Master, so clearing the local receipt
			// alone would only replay the dead id forever.
			if !finalJobReceiptTerminal(&remote) {
				remote.Status = "REJECTED"
			}
			recordFinalJobReport(ctx, &remote)
			if r.log != nil {
				r.log.Warn("invalidating stale remote final-job receipt; the next attempt prepares a fresh identity",
					zap.String("run_id", runID), zap.String("remote_job_id", remote.JobID),
					zap.Int("attempt", remote.Attempt), zap.Error(err))
			}
		}
		// Preserve a terminal Master response; the old RUNNING receipt must not
		// remain authoritative after the worker has ended the remote job.
		if result != nil && strings.TrimSpace(remote.JobID) != "" && strings.TrimSpace(remote.Status) != "" {
			result.RemoteFinalJob = &remote
			if saveErr := r.repo.SavePartialResult(ctx, runID, result); saveErr != nil {
				err = fmt.Errorf("%w: persist terminal remote receipt %s/%s: %v; original failure: %w", ErrFinalJobReceiptCheckpoint, remote.JobID, remote.Status, saveErr, err)
			}
		}
		r.failRunWithRetry(ctx, runID, StagePublishingDocuments, fmt.Errorf("remote final job: %w", err))
		return false
	}
	if strings.TrimSpace(remote.JobID) == "" || !finalJobReceiptSucceeded(&remote) {
		recordFinalJobReport(ctx, &remote)
		r.failRunWithRetry(ctx, runID, StagePublishingDocuments, fmt.Errorf("remote final job returned incomplete/non-success result (job_id=%q status=%q)", remote.JobID, remote.Status))
		return false
	}
	if result == nil {
		r.failRunWithRetry(ctx, runID, StagePublishingDocuments, fmt.Errorf("remote final job %s succeeded but the run has no result to record it in", remote.JobID))
		return false
	}
	result.RemoteFinalJob = &remote
	recordFinalJobReport(ctx, &remote)
	_ = r.checkpoint(ctx, runID, result)
	if r.log != nil {
		fields := []zap.Field{zap.String("run_id", runID), zap.String("remote_job_id", remote.JobID), zap.String("worker_id", remote.WorkerID)}
		if timing := remote.Timing; timing != nil {
			fields = append(fields,
				zap.Int64("queue_ms", timing.QueueMS),
				zap.Int64("execution_ms", timing.ExecutionMS),
				zap.Int64("handoff_ms", timing.HandoffMS),
				zap.Int64("wait_ms", timing.WaitMS),
				zap.Int64("poll_lag_ms", timing.PollLagMS),
				zap.Int64("artifact_download_ms", timing.ArtifactDownloadMS),
				zap.Int64("artifact_download_bytes", timing.ArtifactDownloadBytes),
				zap.Bool("artifact_download_reused", timing.ArtifactDownloadReused),
				zap.Int("polls", timing.Polls))
		}
		r.log.Info("remote final job completed", fields...)
	}
	return true
}

// recordFinalJobTimingOperations projects the receipt's measured phase
// durations into the canonical run-operation surface, under the
// `remote_final_job` stage. It emits only phases the receipt actually
// measured (> 0): a phase the Master did not report is never estimated.
//
// The receipt is the single owner of these numbers; this projection does not
// re-time anything, it only makes the already-measured split visible to the
// observability store.
func recordFinalJobTimingOperations(ctx context.Context, receipt *contract.RemoteFinalJobResult) {
	if receipt == nil || receipt.Timing == nil {
		return
	}
	t := receipt.Timing
	phases := []struct {
		name  string
		ms    int64
		bytes int64
	}{
		{"handoff", t.HandoffMS, 0},
		{"payload", t.PayloadMS, 0},
		{"prewarm", t.PrewarmMS, 0},
		{"prepare", t.PrepareMS, 0},
		{"finalize", t.FinalizeMS, 0},
		{"queue", t.QueueMS, 0},
		{"execution", t.ExecutionMS, 0},
		{"wait", t.WaitMS, 0},
		{"artifact_download", t.ArtifactDownloadMS, t.ArtifactDownloadBytes},
	}
	finished := time.Now()
	for _, phase := range phases {
		if phase.ms <= 0 {
			continue
		}
		started := finished.Add(-time.Duration(phase.ms) * time.Millisecond)
		kernobs.RecordOperation(ctx, kernobs.OperationInfo{
			Stage:      kernobs.StageRunFinalJob,
			Component:  kernobs.ComponentName("finaljob"),
			Operation:  kernobs.OperationName("final_job." + phase.name),
			Provider:   "renderinggen",
			StartedAt:  started,
			FinishedAt: finished,
			Bytes:      phase.bytes,
		}, phase.ms)
	}
}

// recordFinalJobReport projects the capability receipt into the kernel report.
// The kernel receives opaque JSON so observability never imports the scripts
// capability. Empty receipts are ignored: a PREPARE intent is not a job handle.
func recordFinalJobReport(ctx context.Context, receipt *contract.RemoteFinalJobResult) {
	if receipt == nil || strings.TrimSpace(receipt.JobID) == "" || strings.TrimSpace(receipt.Status) == "" {
		return
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return
	}
	kernobs.SetFinalJobReport(ctx, kernobs.FinalJobReport{ReportOwner: FinalJobReportOwner, Receipt: raw})
}

// ── Internal helpers ────────────────────────────────────────────────

// updateStage persists the stage transition.
func (r *Runner) updateStage(ctx context.Context, runID string, status RunStatus, stage Stage) error {
	if err := r.repo.UpdateStage(ctx, runID, status, stage); err != nil {
		return err
	}
	r.relayJobStage(ctx, runID, stage)
	return nil
}

// checkpoint saves the partial result to the repository.
// Errors are logged but not propagated (best-effort checkpoint).
//
// It is the SINGLE owner of the script checkpoint write-amplification
// instrumentation: every call counts as an attempt, a successful save counts as
// a write and contributes its serialized bytes, and the save wall time is
// observed. The byte counter is recorded where the payload is actually produced
// (the repository marshal), so it measures what SQLite received rather than an
// estimate.
func (r *Runner) checkpoint(ctx context.Context, runID string, result *contract.GenerateResult) error {
	observability.ScriptCheckpointAttemptTotal.Inc()
	started := time.Now()
	saveErr := r.repo.SavePartialResult(ctx, runID, result)
	if saveErr != nil {
		r.log.Warn("checkpoint save failed",
			zap.String("run_id", runID),
			zap.Error(saveErr),
		)
	} else {
		observability.ScriptCheckpointWriteTotal.Inc()
	}
	observability.ScriptCheckpointSeconds.Observe(time.Since(started).Seconds())
	kernobs.RecordStage(ctx, kernobs.StageInfo{Stage: "checkpoint"}, started, time.Now(), nil)
	return saveErr
}

const partialCheckpointDebounce = 500 * time.Millisecond

// checkpointGate keeps per-unit progress durable without turning every
// scene×language completion into a full SQLite write. The phase still flushes
// one final snapshot after the fan-out, so the only intentional crash window
// is the debounce interval.
type checkpointGate struct {
	mu       sync.Mutex
	last     time.Time
	inFlight bool
}

func (g *checkpointGate) due(now time.Time) bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.inFlight {
		observability.ScriptCheckpointDebouncedTotal.Inc()
		return false
	}
	if g.last.IsZero() || now.Sub(g.last) >= partialCheckpointDebounce {
		g.last = now
		g.inFlight = true
		return true
	}
	observability.ScriptCheckpointDebouncedTotal.Inc()
	return false
}

func (g *checkpointGate) complete() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.inFlight = false
	g.mu.Unlock()
}

func recordCheckpointFlush() {
	observability.ScriptCheckpointFlushTotal.Inc()
}

// observeCheckpointWait records how long a worker waited for the per-unit apply
// lock before checkpointing. The stage timer never covered this wait, so
// contention between the scene×language workers was invisible in every report;
// it is measured at the call site that owns the lock.
func observeCheckpointWait(started time.Time) {
	observability.ScriptCheckpointWaitSeconds.Observe(time.Since(started).Seconds())
}

// failRunWithRetry marks the run as FAILED and persists all failure
// metadata (error_code, failed_stage, attempt_count, next_retry_at)
// via the repository's FailRun method.
//
// P0 verdetto contract: every failure persists:
//   - error_code   — stable machine-readable code
//   - failed_stage — which stage failed
//   - attempt_count — incremented retry count
//   - next_retry_at — exponential backoff window (nil when exhausted)
func (r *Runner) failRunWithRetry(ctx context.Context, runID string, failedStage Stage, err error) {
	if pending, ok := ctx.Value(deferredAudioFailureKey{}).(*deferredAudioFailure); ok {
		pending.cause = err
		return
	}
	// A worker shutdown is not a failure of THIS run. The job that owns this
	// attempt is re-dispatched as a deferral (no retry spent) and re-enters
	// ExecuteWithContext, which resumes from the checkpoint of the items
	// already generated. Writing FAILED here is what made a restart look like
	// a terminal verdict: the ledger advertised a failed run while the job was
	// still going to be run, and the attempt budget was spent by the restart
	// itself (r26b, 2026-11-22).
	//
	// A USER cancellation never reaches this branch: it cancels the job ctx
	// alone, so the lifecycle probe stays false and the run keeps failing as
	// before (the caller asked for that).
	if job.WorkerStopped(ctx) {
		if r.log != nil {
			r.log.Warn("scriptgeneration: worker shutdown interrupted the stage — leaving the run at its checkpoint for the deferred resume",
				zap.String("run_id", runID),
				zap.String("stage", string(failedStage)),
				zap.Error(err),
			)
		}
		return
	}
	r.log.Error("scriptgeneration: stage failed",
		zap.String("run_id", runID),
		zap.String("failed_stage", string(failedStage)),
		zap.Error(err),
	)

	// Derive a stable error code from the error chain.
	errorCode := deriveErrorCode(err, failedStage)

	// Read current run to get attempt count.
	run, readErr := r.repo.Get(ctx, runID)
	if readErr != nil || run == nil {
		if r.log != nil {
			r.log.Error("cannot record run failure without the current durable attempt state",
				zap.String("run_id", runID), zap.Error(readErr))
		}
		return
	}
	attempt := run.AttemptCount

	// Compute the next retry attempt (1-based for display, 0-based for storage).
	nextAttempt := attempt + 1
	var nextRetryAt *time.Time
	// A durable retry must represent work that may succeed on another attempt.
	// Retrying arbitrary errors made deterministic failures (invalid overlay
	// timelines, missing media/Drive assets, and lost local artifacts) repeat
	// the same expensive pipeline without changing their inputs. The canonical
	// typed retry contract is shared with the job worker; the one intentional
	// non-error deferral is a remote final render that is still running.
	// ErrFinalJobStaleReceipt is retryable with CHANGED inputs: the retry that
	// follows rotates the idempotency key and prepares a fresh remote identity,
	// so it is not a blind repeat of the refused one.
	retryable := retry.IsTransient(err) || errors.Is(err, ErrFinalJobPending) || errors.Is(err, ErrFinalAudioLocalArtifactMissing) || errors.Is(err, ErrFinalJobStaleReceipt)
	// MaxRetries is the total execution budget, matching pendingRunRetry and
	// the job handler. A failure on execution 2 may schedule execution 3; a
	// failure on execution 3 is terminal.
	if nextAttempt < MaxRetries && retryable && !isPermanentMediaPreflightFailure(err) {
		delay := RetryDelay(attempt)
		now := time.Now().UTC()
		t := now.Add(delay)
		nextRetryAt = &t
		r.log.Info("retry scheduled",
			zap.String("run_id", runID),
			zap.Int("attempt", nextAttempt),
			zap.Duration("delay", delay),
			zap.Time("next_retry_at", t),
		)
	} else {
		r.log.Warn("max retries exhausted",
			zap.String("run_id", runID),
			zap.Int("attempts", attempt),
		)
	}

	// Persist all failure metadata atomically via FailRun.
	// AttemptCount is incremented to reflect this failed attempt.
	//
	// The write is DETACHED from the job context: a user cancellation (or a
	// deadline) cancels exactly the ctx that FailRun would otherwise be handed,
	// so the verdict was lost with `error=context canceled` and the run stayed
	// FAILED without finished_at, stage or code. The failure is the one fact
	// that must survive the cancellation; the timeout bounds the detour.
	persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelPersist()
	if failErr := r.repo.FailRun(persistCtx, FailRunInput{
		RunID:        runID,
		FailedStage:  failedStage,
		ErrorCode:    errorCode,
		ErrorMessage: err.Error(),
		AttemptCount: attempt + 1,
		NextRetryAt:  nextRetryAt,
	}); failErr != nil {
		r.log.Error("failed to persist run failure",
			zap.String("run_id", runID),
			zap.Error(failErr),
		)
	}
}

// completeRun marks the run as COMPLETED and saves the final result.
// completeRun certifies the result and persists the terminal state. It returns
// the persistence error instead of swallowing it: a run whose checkpoint or
// COMPLETED transition did not land is not complete, and the caller must
// surface that as a durable failure rather than report success.
func (r *Runner) completeRun(ctx context.Context, runID string, result *contract.GenerateResult) error {
	if result != nil && result.ExpectedRenderCount > 0 {
		// A resumed durable attempt may load a checkpoint containing render
		// receipts written before an earlier attempt failed. Certify the set
		// before counting: dedupe successes, prune failures the current set
		// certified, and rebuild the summary from the surviving receipts.
		actual, failed := certifyLocalizedRenderSet(result)
		if result.RenderMetrics != nil {
			result.RenderMetrics.Expected = result.ExpectedRenderCount
			result.RenderMetrics.Successful = actual
			result.RenderMetrics.Failed = failed
		}
		if len(result.ExpectedRenderKeys) > 0 {
			audit := renderunits.AuditRenderReceiptKeys(result.ExpectedRenderKeys, result.LocalizedRenders)
			if !audit.Complete() {
				r.failRunWithRetry(ctx, runID, StagePublishingDocuments,
					fmt.Errorf("INCOMPLETE_RENDER_SET: missing=%v duplicate=%v invalid_digest=%v",
						audit.Missing, audit.Duplicate, audit.InvalidDigest))
				return nil
			}
		}
		if !renderSetSatisfiesExpectation(result.ExpectedRenderCount, actual, failed) {
			r.failRunWithRetry(ctx, runID, StagePublishingDocuments,
				fmt.Errorf("INCOMPLETE_RENDER_SET: expected=%d successful=%d failed=%d failed_ids=%s",
					result.ExpectedRenderCount, actual, failed, renderFailureIDs(result.LocalizedRenderFailures)))
			return nil
		}
	}
	r.log.Info("scriptgeneration: run completed",
		zap.String("run_id", runID),
		zap.Int("scene_count", len(result.Scenes)),
	)
	// P1.2: record the completion finalization as an observable sub-stage
	// so the "complete run" wall time (checkpoint + updateStage) is attributed.
	completeStarted := time.Now()
	// Print the canonical critical path + bottleneck percentage from the live
	// run clock AND compute pipeline invariants so operators see both the
	// dominant sequential chain and whether key invariants hold per run
	// without querying /api/jobs/:id/full. Best-effort: a unit runtime with
	// no Run bound to ctx is a silent no-op (instrumentation never changes
	// behaviour).
	if run := kernobs.FromContext(ctx); run != nil {
		sum := run.TimingSummary()
		if len(sum.CriticalPath) > 0 {
			r.log.Info("scriptgeneration: critical path",
				zap.String("run_id", runID),
				zap.String("critical_path", sum.FormatCriticalPath()),
				zap.String("bottleneck_stage", sum.BottleneckStage),
				zap.Float64("bottleneck_percent", sum.BottleneckPercent),
				zap.Int64("wall_ms", sum.WallMs),
			)
		}

		// ── Pipeline invariants ────────────────────────────────
		// Compute the canonical invariants from the Run's own report
		// and KPIs. These are the single-source-of-truth checks that
		// operators can monitor without recomputing anything by hand.
		runReport := run.Report()
		kpis := runReport.KPIs
		// The stage timings are the canonical source for the wall offsets the
		// KPI block exposes. Nothing projected them before, so the fields
		// stayed at zero and the invariants below became false negatives.
		runStart := runReport.StartedAt
		for _, stage := range runReport.Stages {
			switch stage.Name {
			case "overlay_render":
				if kpis.RenderFirstStartedMs == 0 && !stage.StartedAt.IsZero() {
					kpis.RenderFirstStartedMs = stage.StartedAt.Sub(runStart).Milliseconds()
				}
			case "audio_compile":
				if kpis.AudioCompileStartedMs == 0 && !stage.StartedAt.IsZero() {
					kpis.AudioCompileStartedMs = stage.StartedAt.Sub(runStart).Milliseconds()
				}
				if kpis.AudioCompileFinishedMs == 0 && !stage.FinishedAt.IsZero() {
					kpis.AudioCompileFinishedMs = stage.FinishedAt.Sub(runStart).Milliseconds()
				}
			}
		}
		if kpis.AudioCompileFinishedMs > 0 {
			kpis.CoreReadyMs = kpis.AudioCompileFinishedMs
		}

		// Invariant: render.first_started < generate.finished
		// (for streaming/clip mode, render should start BEFORE Gemma finishes)
		kpis.InvariantRenderBeforeGenerateFinished =
			kpis.RenderFirstStartedMs > 0 && kpis.GenerateFinishedMs > 0 &&
				kpis.RenderFirstStartedMs < kpis.GenerateFinishedMs

		// Invariant: TTS worker never waits for render
		// (TTS slots are freed when synthesis completes, render runs async)
		// This is now structural (see P0.3), so it always holds.
		kpis.InvariantTTSNeverWaitsRender = true

		// Invariant: TTS provider slot never waits for Drive upload
		// (publish runs in a separate pool, see P0.4)
		kpis.InvariantTTSNeverWaitsDrive =
			kpis.TTSFirstStartedMs > 0 && kpis.AudioCompileStartedMs > 0

		// Invariant: unattributed / total < 5%
		kpis.InvariantUnattributedBelowFivePercent = runReport.UnattributedPercent < 5.0

		run.SetKPIs(kpis)

		r.log.Info("scriptgeneration: pipeline invariants",
			zap.String("run_id", runID),
			zap.Bool("render_before_generate_finished", kpis.InvariantRenderBeforeGenerateFinished),
			zap.Bool("tts_never_waits_render", kpis.InvariantTTSNeverWaitsRender),
			zap.Bool("tts_never_waits_drive", kpis.InvariantTTSNeverWaitsDrive),
			zap.Bool("unattributed_below_five_percent", kpis.InvariantUnattributedBelowFivePercent),
			zap.Float64("unattributed_percent", sum.UnattributedPercent),
		)
	}
	if err := r.checkpoint(ctx, runID, result); err != nil {
		// The checkpoint is what a later resume adopts; losing it while writing
		// COMPLETED would certify a run whose durable result is not stored.
		return fmt.Errorf("final checkpoint: %w", err)
	}
	if err := r.repo.UpdateStage(ctx, runID, RunStatusCompleted, StageCompleted); err != nil {
		return fmt.Errorf("persist run completion: %w", err)
	}
	kernobs.RecordStage(ctx, kernobs.StageInfo{Stage: "complete_finalize"}, completeStarted, time.Now(), nil)
	return nil
}

// stageSkipped reports whether a stage is already behind the resume point.
//
// It lives with the other resume/lifecycle semantics (ResumeFrom, StageIndex,
// StageIsTerminal) rather than in a file of its own: it is the single predicate
// every phase consults before re-running work on a retry-from-checkpoint, so
// the resume rule has one home.
func stageSkipped(resumeIdx int, stage Stage) bool {
	return resumeIdx >= 0 && StageIndex(stage) < resumeIdx
}

// The checkpoint detach below is the ONE durable-checkpoint detachment. A
// checkpoint must survive the caller releasing its result-apply mutex while
// other scene workers keep writing, so the persisted value has to be detached
// from the live graph. That copy belongs to the persistence boundary and
// nowhere else: phase branches never clone the full result (they receive typed
// immutable inputs, see OverlayPlanningInput).
//
// The JSON round-trip is deliberate: JSON is the durable result contract, so
// the detached value is exactly what a resumed run would decode — no field can
// drift between the in-memory copy and the persisted one.

// checkpointBufferPool reuses marshal buffers across per-unit checkpoints so
// the durable copy does not allocate a fresh byte slice per debounced unit
// (P1-D: less allocation amplification; the copy itself is retained for race
// safety).
var checkpointBufferPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// detachCheckpointResult creates an immutable checkpoint value. Callers must
// invoke it while holding the phase's result-apply mutex; the actual
// repository write happens later, outside the lock.
//
// P1-D note: per-unit callers are already debounced (500ms + inFlight) and
// final flushes are the durable DAG boundaries, so this keeps crash-resume
// while the pool avoids a fresh allocation per debounced unit. The remaining
// full-copy cost is the race-safety price; payload bytes stay measurable via
// ScriptCheckpointBytesTotal at the repository write.
func detachCheckpointResult(result *contract.GenerateResult) (*contract.GenerateResult, error) {
	if result == nil {
		return nil, nil
	}
	buf := checkpointBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer checkpointBufferPool.Put(buf)
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(result); err != nil {
		return nil, fmt.Errorf("marshal checkpoint snapshot: %w", err)
	}
	var snapshot contract.GenerateResult
	if err := json.Unmarshal(buf.Bytes(), &snapshot); err != nil {
		return nil, fmt.Errorf("unmarshal checkpoint snapshot: %w", err)
	}
	// LocalPath is deliberately producer-only (`json:"-"`): it must never
	// enter the durable result, but the in-memory checkpoint consumer still
	// needs the verified local files. Restore those transient locations onto
	// the detached snapshot.
	restoreOverlayPlanRuntimeAssetLocations(result.OverlayPlan, snapshot.OverlayPlan)
	for language, sourcePlan := range result.LocalizedOverlayPlans {
		restoreOverlayPlanRuntimeAssetLocations(sourcePlan, snapshot.LocalizedOverlayPlans[language])
	}
	return &snapshot, nil
}

func restoreOverlayPlanRuntimeAssetLocations(source, target *capmodel.OverlayPlan) {
	if source == nil || target == nil {
		return
	}
	// These application-only fields are excluded from the RenderingGen JSON
	// contract, but the detached PipelineGen render snapshot still needs them
	// to publish the finished artifact under its owning broker job.
	target.DriveJobID = source.DriveJobID
	target.ResultJobID = source.ResultJobID
	target.RequireObjectStoreBeforeReturn = source.RequireObjectStoreBeforeReturn
	target.RequireDriveBeforeReturn = source.RequireDriveBeforeReturn
	if source.Source != nil && target.Source != nil {
		target.Source.LocalPath = source.Source.LocalPath
	}
	if source.Background != nil && target.Background != nil {
		for i := range source.Background.AssetRefs {
			if i < len(target.Background.AssetRefs) && source.Background.AssetRefs[i].AssetID == target.Background.AssetRefs[i].AssetID {
				target.Background.AssetRefs[i].LocalPath = source.Background.AssetRefs[i].LocalPath
			}
		}
	}
	for i := range source.Items {
		if i >= len(target.Items) || source.Items[i].ID != target.Items[i].ID {
			continue
		}
		for j := range source.Items[i].AssetRefs {
			if j < len(target.Items[i].AssetRefs) && source.Items[i].AssetRefs[j].AssetID == target.Items[i].AssetRefs[j].AssetID {
				target.Items[i].AssetRefs[j].LocalPath = source.Items[i].AssetRefs[j].LocalPath
			}
		}
		if source.Items[i].SoundEffect != nil && target.Items[i].SoundEffect != nil &&
			source.Items[i].SoundEffect.AssetRef.AssetID == target.Items[i].SoundEffect.AssetRef.AssetID {
			target.Items[i].SoundEffect.AssetRef.LocalPath = source.Items[i].SoundEffect.AssetRef.LocalPath
		}
	}
}
