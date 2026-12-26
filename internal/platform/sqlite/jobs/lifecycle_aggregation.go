package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
)

// ── ScheduleRetry ────────────────────────────────────────────────────────

// ScheduleRetry transitions a running job to retry_wait (or failed if retries exhausted).
func (r *SQLiteStore) ScheduleRetry(ctx context.Context, id string, workerID, leaseID string, expectedRevision int, errMsg string, backoff time.Duration) error {
	j, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	if j == nil {
		return ErrJobNotFound
	}
	if j.RetryCount >= j.MaxRetries {
		return r.Fail(ctx, id, workerID, leaseID, expectedRevision, "max retries exhausted")
	}

	now := time.Now().UTC()
	nowStr := timeutil.FormatRFC3339(now)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("scheduleRetry: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'RETRY_WAIT', error = ?,
		 retry_count = retry_count + 1, worker_id = '', lease_id = '',
		 lease_expiry = NULL, revision = revision + 1, updated_at = ?
		 WHERE id = ? AND status IN ('RUNNING', 'FINALIZING')
		 AND worker_id = ? AND lease_id = ? AND revision = ?`,
		errMsg, nowStr,
		id, workerID, leaseID, expectedRevision)
	if err != nil {
		return fmt.Errorf("scheduleRetry: update: %w", err)
	}
	if mustRowsAffected(res) == 0 {
		// PR-F: ScheduleRetry does NOT route through validateOwnership
		// (its fenced UPDATE carries the CAS check inline). Bump here on
		// the routed job.ErrTransitionConflict return. Distinct from the
		// err-typed branch above (which returns a wrapped error, not
		// job.ErrTransitionConflict) and from Retry's "max retries exhausted"
		// recursion into Fail (which uses method="fail" via the
		// validateOwnership path).
		observability.JobTransitionConflictTotal.WithLabelValues("schedule_retry").Inc()
		return job.ErrTransitionConflict
	}

	if err := insertJobTimelineEvent(ctx, tx, id, "job_retry_wait", "job scheduled for retry", map[string]any{"error": errMsg, "status": string(job.StatusRetryWait)}, now); err != nil {
		return fmt.Errorf("scheduleRetry: insert job event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("scheduleRetry: commit: %w", err)
	}
	job.NotifyJobChanged(id)
	return nil
}

// exhaustRetry is the terminal half of an exhausted retry budget: a CAS-fenced
// RETRY_WAIT → FAILED transition, a job_failed audit event and a
// dead_letter_jobs archive. It is idempotent by construction — a caller that
// lost the CAS race (rows affected == 0) archives nothing, because the winner
// already did.
func (r *SQLiteStore) exhaustRetry(ctx context.Context, j *job.Job) error {
	now := time.Now().UTC()
	nowStr := timeutil.FormatRFC3339(now)
	msg := fmt.Sprintf("retry exhausted (%d/%d)", j.RetryCount, j.MaxRetries)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("retry: exhaust begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'FAILED', error = ?, worker_id = '', lease_id = '',
		 lease_expiry = NULL, revision = revision + 1, updated_at = ?
		 WHERE id = ? AND status = 'RETRY_WAIT' AND revision = ?`,
		msg, nowStr, j.ID, j.Revision)
	if err != nil {
		return fmt.Errorf("retry: exhaust: %w", err)
	}
	if mustRowsAffected(res) == 0 {
		return nil
	}
	if err := insertJobTimelineEvent(ctx, tx, j.ID, "job_failed", msg, map[string]any{"error": msg}, now); err != nil {
		return fmt.Errorf("retry: exhaust event: %w", err)
	}
	payload := string(j.Payload)
	if payload == "" {
		payload = "{}"
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO dead_letter_jobs (job_id, job_type, correlation_id, error, payload_json, retry_count, failed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.Type, j.CorrelationID, msg, payload, j.RetryCount, nowStr); err != nil {
		return fmt.Errorf("retry: exhaust dead-letter: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("retry: exhaust commit: %w", err)
	}
	return nil
}

// ── Cancel ───────────────────────────────────────────────────────────────

// Cancel transitions a non-terminal job to cancelled. Idempotent.
func (r *SQLiteStore) Cancel(ctx context.Context, id string) error {
	now := time.Now().UTC()
	nowStr := timeutil.FormatRFC3339(now)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("cancel: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'CANCELLED', cancelled_at = ?, worker_id = '',
		 lease_id = '', lease_expiry = NULL, revision = revision + 1, updated_at = ?,
		 duration_ms = CASE WHEN started_at IS NULL OR started_at = '' THEN 0
		 ELSE CAST(MAX(0, (julianday(?) - julianday(started_at)) * 86400000.0) AS INTEGER) END
		 WHERE id = ? AND status IN ('SCHEDULED', 'QUEUED', 'LEASED', 'RUNNING', 'FINALIZING', 'RETRY_WAIT')`,
		nowStr, nowStr, nowStr, id)
	if err != nil {
		return fmt.Errorf("cancel: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		// Idempotent: check if already cancelled/completed/failed.
		_ = tx.Rollback()
		j, _ := r.Get(ctx, id)
		if j != nil && j.IsTerminal() {
			return nil
		}
		// PR-F: Cancel does not route through validateOwnership; bump
		// here before returning job.ErrTransitionConflict. The terminal-state
		// short-circuit above (return nil) is NOT a conflict and
		// intentionally not counted.
		observability.JobTransitionConflictTotal.WithLabelValues("cancel").Inc()
		return job.ErrTransitionConflict
	}

	if err := insertJobTimelineEvent(ctx, tx, id, "job_cancelled", "job cancelled", map[string]any{"status": string(job.StatusCancelled)}, now); err != nil {
		return fmt.Errorf("cancel: insert job event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("cancel: commit: %w", err)
	}
	job.NotifyJobChanged(id)
	return nil
}

// ── DeadLetter ───────────────────────────────────────────────────────────
//
// There is no unfenced DeadLetter writer. The archive is written by
// FinalizeAttempt inside the transaction that commits the terminal transition
// (FinalizeAttemptCommand.DLQPayload), so dead_letter_jobs can never describe a
// run that the jobs row does not agree with. The previous standalone method
// inserted a row without checking lease, revision or terminal state, which let
// a worker that had lost its lease archive a job another worker still held.

// ── Retry (transition retry_wait/failed → queued) ───────────────────────

// Retry re-enqueues a failed or retry_wait job.
//
// P0 (Sept 2026) — exhaustion is TERMINAL. The pre-fix code returned an
// untyped "retry: exhausted (n/m)" error WITHOUT touching the row, so an
// exhausted RETRY_WAIT job stayed RETRY_WAIT and the worker's requeue sweep
// re-listed and re-logged it on every tick, forever (19.360 of 20.388 lines in
// one job's master.log were the same warn). An exhausted RETRY_WAIT row is now
// driven to FAILED + dead_letter_jobs here, once, and the typed
// job.ErrRetryExhausted tells the caller the retry lifecycle is over.
func (r *SQLiteStore) Retry(ctx context.Context, id string) (*job.Job, error) {
	j, err := r.Get(ctx, id)
	if err != nil || j == nil {
		return nil, fmt.Errorf("retry: job %s not found", id)
	}
	// CANCELLED is a retryable source alongside RETRY_WAIT/FAILED: a service
	// restart (deploy, operator systemd action) cancels every RUNNING job mid-
	// flight without spending its retry budget, and the durable run keeps its
	// checkpoint — the retry must re-enter the queue instead of forcing a
	// brand-new submission (new idempotency key, full TTS/overlay replay).
	// An explicit operator cancel keeps the same exit: Retry is always a
	// deliberate call, never an automatic sweep.
	if j.Status != job.StatusRetryWait && j.Status != job.StatusFailed && j.Status != job.StatusCancelled {
		// Keep the historical message (existing callers/tests match on
		// "invalid status") while attaching ErrTransitionConflict so a manual
		// double-click or a busy lane race is classified as a conflict, not a
		// server error.
		if j.Status == job.StatusQueued || j.Status == job.StatusRunning {
			return nil, fmt.Errorf("retry: invalid status %q: %w", j.Status, job.ErrTransitionConflict)
		}
		return nil, fmt.Errorf("retry: invalid status %q", j.Status)
	}
	if j.RetryCount >= j.MaxRetries {
		if j.Status == job.StatusRetryWait {
			if exhaustErr := r.exhaustRetry(ctx, j); exhaustErr != nil {
				return nil, exhaustErr
			}
		}
		return nil, fmt.Errorf("retry: %w (%d/%d)", job.ErrRetryExhausted, j.RetryCount, j.MaxRetries)
	}

	now := time.Now().UTC()
	nowStr := timeutil.FormatRFC3339(now)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("retry: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// deferred_until is cleared on the way out of RETRY_WAIT: the wait it
	// recorded has ended, and a stale hint would otherwise sit on a QUEUED row
	// and mis-report the job's state to an operator.
	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'QUEUED', progress = 0, error = '', cancelled_at = NULL,
		 worker_id = '', lease_id = '', lease_expiry = NULL,
		 deferred_until = NULL, revision = revision + 1, updated_at = ?
		 WHERE id = ? AND status IN ('RETRY_WAIT', 'FAILED', 'CANCELLED') AND revision = ?`,
		nowStr, id, j.Revision)
	if err != nil {
		return nil, fmt.Errorf("retry: %w", err)
	}
	if mustRowsAffected(res) == 0 {
		_ = tx.Rollback()
		// PR-F: Retry does not route through validateOwnership; bump
		// here before returning job.ErrTransitionConflict. Distinct from
		// the inner c.ErrPath branches (retries-exhausted / invalid
		// status) which return pre-wrapped errors.
		observability.JobTransitionConflictTotal.WithLabelValues("retry").Inc()
		return nil, job.ErrTransitionConflict
	}

	if err := insertJobTimelineEvent(ctx, tx, id, "job_queued", "job retry activated", map[string]any{"status": string(job.StatusQueued)}, now); err != nil {
		return nil, fmt.Errorf("retry: insert job event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("retry: commit: %w", err)
	}
	job.NotifyJobChanged(id)
	r.invalidateClaimAgingGuard()

	// PR-Polling / ADR-0002 §D6.5 (June 2026): the requeued job
	// transitions back to QUEUED; wake every sleeping Worker so the
	// retry is picked up immediately. See repository.go::Create for
	// the canonical pattern.
	r.queueChanged()

	return r.Get(ctx, id)
}

// ── RequeueDueRetries (atomic automatic sweep) ───────────────────────────

// RequeueDueRetries transitions due RETRY_WAIT jobs back to QUEUED using a
// per-row CAS (WHERE status = 'RETRY_WAIT' AND revision = ?). Concurrent
// callers that race on the same row see RowsAffected == 0 and skip silently:
// a lost race is a normal no-op, never an "invalid status" warning.
//
// The previous sweep called Retry() in every worker goroutine, so an N-worker
// pool raced itself on every poll: 255.477 warnings/day (244.115 "QUEUED" +
// 11.362 "RUNNING") and 59 MB of journal noise. Exhausted rows go through
// exhaustRetry (itself CAS-fenced) and never consume a warning.
func (r *SQLiteStore) RequeueDueRetries(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	now = now.UTC()
	status := job.StatusRetryWait
	waiting, err := r.List(ctx, job.Filter{Status: &status, Limit: limit})
	if err != nil {
		return 0, fmt.Errorf("requeueDueRetries: list: %w", err)
	}
	requeued := 0
	for i := range waiting {
		j := &waiting[i]
		if !jobscheduling.RetryDue(j, now) {
			continue
		}
		if j.RetryCount >= j.MaxRetries {
			if err := r.exhaustRetry(ctx, j); err != nil && !errors.Is(err, job.ErrTransitionConflict) {
				return requeued, fmt.Errorf("requeueDueRetries: exhaust %s: %w", j.ID, err)
			}
			continue
		}
		nowStr := timeutil.FormatRFC3339(now)
		res, err := r.db.ExecContext(ctx,
			`UPDATE jobs SET status = 'QUEUED', progress = 0, error = '',
			 worker_id = '', lease_id = '', lease_expiry = NULL,
			 deferred_until = NULL, revision = revision + 1, updated_at = ?
			 WHERE id = ? AND status = 'RETRY_WAIT' AND revision = ?`,
			nowStr, j.ID, j.Revision)
		if err != nil {
			return requeued, fmt.Errorf("requeueDueRetries: update %s: %w", j.ID, err)
		}
		if mustRowsAffected(res) == 0 {
			// Lost the CAS race: another caller moved the row first.
			continue
		}
		job.NotifyJobChanged(j.ID)
		requeued++
	}
	if requeued > 0 {
		r.invalidateClaimAgingGuard()
		r.queueChanged()
	}
	return requeued, nil
}

// RequeueDeferredLongform wakes script.generate jobs that returned a
// longform-lane deferral (RETRY_WAIT whose error carries errorPrefix) as soon
// as the running longform releases its slot, instead of waiting for the retry
// cadence. One release wakes one job, oldest first, instead of making the
// entire backlog contend for a single slot. Selection and update are one
// statement, so concurrent releases cannot select the same parked row.
func (r *SQLiteStore) RequeueDeferredLongform(ctx context.Context, errorPrefix string) (int, error) {
	if errorPrefix == "" {
		errorPrefix = "script longform lane busy"
	}
	nowStr := timeutil.FormatRFC3339(time.Now().UTC())
	res, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status = 'QUEUED', progress = 0, error = '',
		 worker_id = '', lease_id = '', lease_expiry = NULL,
		 deferred_until = NULL, revision = revision + 1, updated_at = ?
		 WHERE status = 'RETRY_WAIT' AND id IN (
		 SELECT id FROM jobs WHERE status = 'RETRY_WAIT' AND type = 'script.generate'
		 AND error LIKE ? ORDER BY created_at ASC, id ASC LIMIT 1)`,
		nowStr, errorPrefix+"%")
	if err != nil {
		return 0, fmt.Errorf("requeueDeferredLongform: %w", err)
	}
	affected := mustRowsAffected(res)
	if affected > 0 {
		r.invalidateClaimAgingGuard()
		r.queueChanged()
	}
	return affected, nil
}
