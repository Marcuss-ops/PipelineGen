// Package jobs — worker terminal-state orchestration.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"
	domainremote "github.com/Marcuss-ops/PipelineGen/internal/capabilities/remote"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/outbox"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/Marcuss-ops/PipelineGen/pkg/retry"
	"go.uber.org/zap"
)

// finalizeJobFailure is the SINGLE worker-side writer of a terminal FAILED
// outcome. The status transition, the optional dead_letter_jobs archive and the
// canonical job.completed outbox event are ONE FinalizeAttempt transaction,
// fenced by (worker_id, lease_id, revision).
//
// Before this helper the worker issued Fail() and DeadLetter() as two
// independent statements. DeadLetter() carried NO lease, revision or terminal-
// state guard, and it ran even when Fail() had returned ErrLeaseLost — so a
// worker whose lease had been stolen could archive a job that a different
// worker was still running, leaving dead_letter_jobs and jobs describing two
// different executions of the same id. Folding both writes into one fenced
// transaction makes that state unreachable: the archive exists if and only if
// the transition that justifies it committed.
func (w *Worker) finalizeJobFailure(ctx context.Context, j *job.Job, workerID, leaseID string, finalRevision int, errMsg string, archiveDLQ bool) {
	// A job already cancelled in the ledger must not be overwritten with FAILED
	// (RJ-18). This shared entry point covers classified failures too.
	if w.repo != nil && w.jobLedgerCancelled(ctx, j.ID) {
		w.log.Info("job already cancelled in ledger; suppressing terminal failure write",
			zap.String("job_id", j.ID))
		return
	}
	cmd := job.FinalizeAttemptCommand{
		JobID:            j.ID,
		Outcome:          job.OutcomeFailedPermanent,
		WorkerID:         workerID,
		LeaseID:          leaseID,
		ExpectedRevision: finalRevision,
		ErrorMessage:     errMsg,
		// Parity with the retired Fail path: the FAILED flip carries the same
		// audit event and the same canonical job.completed outbox trigger, which
		// the derived performance projection rebuilds from.
		EventType: "job_failed",
		EventData: map[string]any{"error": errMsg},
		OutboxEvents: []job.OutboxEventSpec{{
			Type:     outbox.EventJobCompleted,
			EventKey: outbox.JobCompletedEventKey(j.ID),
			Payload:  json.RawMessage(`{"job_id":"` + j.ID + `"}`),
		}},
	}
	if archiveDLQ {
		payload := j.Payload
		if len(payload) == 0 {
			payload = json.RawMessage("{}")
		}
		cmd.DLQPayload = payload
	}

	result, err := w.repo.FinalizeAttempt(ctx, cmd)
	if err != nil {
		if errors.Is(err, job.ErrLeaseLost) || errors.Is(err, job.ErrTransitionConflict) {
			w.log.Warn("lease lost while failing — another worker owns this job; nothing was archived",
				zap.String("job_id", j.ID), zap.Error(err))
			return
		}
		w.log.Error("failed to persist terminal failure", zap.String("job_id", j.ID), zap.Error(err))
		return
	}
	if archiveDLQ {
		if result.DLQRecorded {
			w.log.Warn("job moved to dead letter queue", zap.String("job_id", j.ID),
				zap.Int("retry_count", j.RetryCount), zap.String("error", errMsg))
			return
		}
		// A committed FAILED transition without its archive used to be the
		// silent half of the split write; report it rather than let the DLQ
		// quietly disagree with the job row.
		w.log.Error("terminal failure committed without its DLQ archive", zap.String("job_id", j.ID))
	}
}

func (w *Worker) finalizeJobDispatchError(ctx context.Context, j *job.Job, workerID, leaseID string, finalRevision int, dispatchErr error) {
	// A cancellation that is already terminal in the ledger is not a failure:
	// writing a second outcome would overwrite job_cancelled with FAILED
	// (RJ-18). Check with a detached bounded read because the job ctx may be the
	// very context that was cancelled.
	if errors.Is(dispatchErr, context.Canceled) && w.repo != nil && w.jobLedgerCancelled(ctx, j.ID) {
		w.log.Info("job already cancelled in ledger; suppressing failure classification",
			zap.String("job_id", j.ID))
		return
	}
	// A DEFERRAL is checked FIRST, before any failure logging or retry
	// classification: the handler is not reporting a failure, it is reporting a
	// WAIT (job.DeferredAfter — a remote render still running, a provider
	// window not open). Classifying it as a failure is what turns a long
	// external wait into a terminal FAILED job, and what spends a retry on work
	// that never failed. The canonical finalize outcome keeps the row
	// non-terminal and leaves retry_count untouched; the row's deferred_until
	// carries when it may come back (honoured by the requeue sweep).
	if deferral, ok := job.AsDeferral(dispatchErr); ok {
		w.finalizeJobDeferral(ctx, j, workerID, leaseID, finalRevision, deferral)
		return
	}

	// Count the failure by its canonical class BEFORE the retry decision: a
	// retryable failure is still a failure for the taxonomy, and the class is
	// the only field that separates "no retry can help" from "retry is the
	// correct response".
	if classified, ok := job.ClassifiedFailureFrom(dispatchErr); ok {
		observability.WorkerJobFailuresTotal.WithLabelValues(
			j.Type, string(classified.Class), classified.Stage, classified.Code).Inc()
	} else {
		observability.WorkerJobFailuresTotal.WithLabelValues(
			j.Type, string(job.FailureUnknown), "UNKNOWN_STAGE", "NO_ERROR_CODE").Inc()
	}

	w.log.Error("job failed", zap.String("job_id", j.ID), zap.Error(dispatchErr))

	if retry.IsTransient(dispatchErr) && jobscheduling.DecideRetry(j) == jobscheduling.RetryScheduled {
		backoff := jobscheduling.RetryBackoff(j.RetryCount, jobscheduling.DefaultRetryPolicy)
		w.log.Info("scheduling job for retry", zap.String("job_id", j.ID), zap.Duration("backoff", backoff))
		if retryErr := w.repo.ScheduleRetry(ctx, j.ID, workerID, leaseID, finalRevision, dispatchErr.Error(), backoff); retryErr != nil {
			if errors.Is(retryErr, job.ErrLeaseLost) {
				w.log.Warn("lease lost during ScheduleRetry — another worker claimed this job", zap.String("job_id", j.ID))
			} else {
				w.log.Error("failed to schedule retry", zap.String("job_id", j.ID), zap.Error(retryErr))
			}
		}
		return
	}

	w.finalizeJobFailure(ctx, j, workerID, leaseID, finalRevision, dispatchErr.Error(), true)
}

// finalizeJobDeferral persists a WAIT as the canonical deferred outcome: the
// row returns to RETRY_WAIT with retry_count UNCHANGED and deferred_until set,
// so the requeue sweep re-dispatches it when the wait is over. It is a single
// place by construction — every deferral the worker ever persists goes through
// here, so the outcome, the delay and the audit event cannot drift apart.
//
// Failure to persist is LOUD and terminal-by-omission-free: the job keeps its
// lease until it expires, the reaper requeues it, and the next attempt re-runs
// the handler (for a settle that re-reads the same durable render handle, that
// is a harmless re-poll). It is never silently reported as completed.
func (w *Worker) finalizeJobDeferral(ctx context.Context, j *job.Job, workerID, leaseID string, finalRevision int, deferral *job.Deferral) {
	// The row MUST carry the instant it may come back (the store rejects a
	// deferral without one), so the deployment default lives here where the
	// scheduling policy already lives — a handler states the FACT (I am
	// waiting), never the cadence.
	delay := jobscheduling.DefaultDeferralDelay
	reason := "handler deferred its attempt"
	if deferral != nil {
		if deferral.Delay > 0 {
			delay = deferral.Delay
		}
		if strings.TrimSpace(deferral.Reason) != "" {
			reason = deferral.Reason
		}
	}
	w.log.Debug("job deferred — handing the attempt back without spending a retry",
		zap.String("job_id", j.ID), zap.String("job_type", j.Type),
		zap.Duration("delay", delay), zap.String("reason", reason))

	result, err := w.repo.FinalizeAttempt(ctx, job.FinalizeAttemptCommand{
		JobID:            j.ID,
		Outcome:          job.OutcomeDeferred,
		WorkerID:         workerID,
		LeaseID:          leaseID,
		ExpectedRevision: finalRevision,
		ErrorMessage:     reason,
		Backoff:          delay,
		EventType:        "job_deferred",
		EventData: map[string]any{
			"kind":        j.Type,
			"sub_kind":    "job.defer",
			"reason":      reason,
			"delay_ms":    delay.Milliseconds(),
			"retry_count": j.RetryCount,
		},
	})
	if err != nil {
		if errors.Is(err, job.ErrLeaseLost) || errors.Is(err, job.ErrTransitionConflict) {
			w.log.Warn("lease lost while deferring — another worker owns this job",
				zap.String("job_id", j.ID), zap.Error(err))
			return
		}
		w.log.Error("failed to persist job deferral — the job stays leased until the reaper requeues it",
			zap.String("job_id", j.ID), zap.Error(err))
		return
	}
	// A deferred job is still RUNNING from the operator's point of view (it is
	// non-terminal and the Master keeps working on the remote side), so the
	// calendar card keeps its RUNNING status and only the phase changes. The
	// deferral is deliberately NOT reported as a failure: a wait that looks like
	// an incident is how real incidents get ignored.
	w.reportCalendar(j.ID, j.Type, "RUNNING", "deferred", nil, nil)
	observability.WorkerJobDeferredTotal.WithLabelValues(j.Type, string(result.FinalStatus)).Inc()
}

func (w *Worker) finalizeJobArtifactPath(ctx context.Context, j *job.Job, workerID, leaseID string, finalRevision int, result map[string]any) []string {
	if w.broker == nil {
		w.log.Error("artifact-producing job encountered without CompletionPort wired — failing job",
			zap.String("job_id", j.ID), zap.String("job_type", j.Type),
			zap.Error(fmt.Errorf("worker.CompletionPort unset (call WithBroker(cp) at composition time)")))
		w.finalizeJobFailure(ctx, j, workerID, leaseID, finalRevision,
			fmt.Sprintf("worker.CompletionPort not wired for artifact-producing job %q; call WithBroker(cp) on the Worker constructor", j.Type), false)
		return nil
	}

	stagedArtifacts, extractErr := extractStagedArtifacts(result, j.Type)
	if extractErr != nil {
		manifestErr := fmt.Sprintf("artifact manifest extract failed for artifact-producing job %q: %v", j.Type, extractErr)
		w.log.Error("worker: artifact manifest extract failed — failing job (FASE 1 c typed-error contract)",
			zap.String("job_id", j.ID), zap.String("job_type", j.Type), zap.Error(extractErr))
		w.finalizeJobFailure(ctx, j, workerID, leaseID, finalRevision, manifestErr, true)
		return nil
	}

	cmd := CompleteWithArtifactsCommand{
		WorkerID:         w.id,
		WorkerSessionID:  "",
		JobID:            j.ID,
		LeaseID:          leaseID,
		ExpectedRevision: finalRevision,
		CorrelationID:    j.CorrelationID,
		ResultData:       mapToRawMessage(result),
		StagedArtifacts:  stagedArtifacts,
		OutboxEvents:     nil,
	}

	// Storage-specific contention is classified before crossing the CompletionPort
	// boundary. The worker retries only the canonical typed transient contract.
	var canonicalAssetIDs []string
	completionErr := retry.Do(ctx, func() error {
		ids, err := w.broker.CompleteWithArtifacts(ctx, cmd)
		if err == nil {
			canonicalAssetIDs = ids
			return nil
		}
		if retry.IsTransient(err) {
			observability.WorkerFinalizationDBLockedTotal.WithLabelValues(j.Type, "retried").Inc()
		}
		return err
	}, retry.Options{
		MaxAttempts:    5,
		InitialBackoff: 200 * time.Millisecond,
		MaxBackoff:     2 * time.Second,
		BackoffFactor:  2.0,
		// This path is contended by every worker finalizing a job against the
		// same store; jitter keeps the retries from landing in lockstep.
		JitterFraction: 0.3,
		DisableJitter:  false,
		IsRetryable:    retry.IsTransient,
		OnRetry: func(attempt int, err error) {
			w.log.Warn("finalization: transient storage contention — retrying CompleteWithArtifacts",
				zap.String("job_id", j.ID), zap.String("job_type", j.Type),
				zap.Int("retry_attempt", attempt+1), zap.Error(err))
		},
	})
	if completionErr != nil {
		if deferral, ok := FinalizeDeliveryDeferralFrom(completionErr); ok {
			// The render is already certified. Re-running the handler rebuilds
			// the result and pays for another mux; the deferral keeps the job
			// non-terminal and retries only the Drive publication.
			w.finalizeJobDeferral(ctx, j, workerID, leaseID, finalRevision, deferral)
			return nil
		}
		if retry.IsTransient(completionErr) {
			observability.WorkerFinalizationDBLockedTotal.WithLabelValues(j.Type, "terminal").Inc()
		}
		diagnostic := fmt.Sprintf("CompletionPort.CompleteWithArtifacts failed for artifact-producing job %q: %v", j.Type, completionErr)
		w.log.Error("failed to mark artifact-producing job as completed via CompletionPort — failing job",
			zap.String("job_id", j.ID), zap.String("job_type", j.Type), zap.Error(completionErr))
		w.finalizeJobFailure(ctx, j, workerID, leaseID, finalRevision, diagnostic, true)
	} else {
		w.log.Info("job completed with artifacts", zap.String("job_id", j.ID), zap.String("job_type", j.Type))
		// The child is durable and terminal — the only moment its parent can
		// become eligible. Finalise it now instead of waiting for the sweep.
		w.notifyParentCompletion(ctx, j)
	}
	return canonicalAssetIDs
}

func (w *Worker) finalizeJobLegacyComplete(ctx context.Context, j *job.Job, workerID, leaseID string, finalRevision int, result map[string]any) {
	if completeErr := w.repo.Complete(ctx, j.ID, workerID, leaseID, finalRevision, mapToRawMessage(result)); completeErr != nil {
		if errors.Is(completeErr, job.ErrLeaseLost) {
			w.log.Warn("lease lost during complete — another worker claimed this job", zap.String("job_id", j.ID))
		} else if errors.Is(completeErr, domainremote.ErrCompleteJobPathViolation) {
			w.log.Error("artifact-producing job cannot complete via legacy Worker path — failing job",
				zap.String("job_id", j.ID), zap.String("job_type", j.Type), zap.Error(completeErr))
			w.finalizeJobFailure(ctx, j, workerID, leaseID, finalRevision,
				fmt.Sprintf("legacy Worker cannot complete artifact-producing job %q: %v", j.Type, completeErr), false)
		} else {
			w.log.Error("failed to mark job as completed", zap.String("job_id", j.ID), zap.Error(completeErr))
		}
	} else {
		w.log.Info("job completed", zap.String("job_id", j.ID))
		// The child is durable and terminal — the only moment its parent can
		// become eligible. Finalise it now instead of waiting for the sweep.
		w.notifyParentCompletion(ctx, j)
	}
}

// jobLedgerCancelled reads the job state safely even when the job context was
// cancelled. A minimal test double may not implement Get; that is treated as
// "not proven cancelled" so the historic failure path still runs.
func (w *Worker) jobLedgerCancelled(ctx context.Context, jobID string) (cancelled bool) {
	defer func() {
		if recover() != nil {
			cancelled = false
		}
	}()
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	current, err := w.repo.Get(readCtx, jobID)
	return err == nil && current != nil && current.Status == job.StatusCancelled
}
