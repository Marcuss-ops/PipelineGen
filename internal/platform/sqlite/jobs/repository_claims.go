package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	hashutil "github.com/Marcuss-ops/PipelineGen/internal/platform/filesystem"
	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
)

// ── ClaimNext ───────────────────────────────────────────────────────────

// claimOrderClause uses the persisted hourly aging score. refreshClaimAging
// catches up every elapsed full hour before a claim, preserving the historical
// priority + floor(queue_age_hours) order and its created_at/id tie-break while
// allowing the claim indexes to provide rows in order.
const claimOrderClause = `ORDER BY claim_effective_priority DESC, created_at ASC, id ASC`

// backgroundClaimDeferralSQL keeps the low-priority background jobs that share
// the CPU/Ollama/translator pools (asset.text.materialize, system.cleanup) out
// of the claim window while an interactive script.generate is RUNNING on this
// host. Measured on 2026-12-03: 177 materialize jobs (9-language fan-out each)
// ran beside a generate and stretched its TTS/scene_ready_wait to 6-14 min.
//
// The 45-minute bound is a starvation guard, not a policy: a generate that has
// been RUNNING for longer than a full long-form run no longer holds the
// background lanes hostage. The comparison uses julianday() so the RFC3339
// timestamps (with or without sub-second digits) are parsed, not string-sorted.
const backgroundClaimDeferralSQL = ` AND (
		type NOT IN ('asset.text.materialize', 'system.cleanup')
		OR NOT EXISTS (
			SELECT 1 FROM jobs AS active
			WHERE active.status = 'RUNNING'
			  AND active.type IN ('script.generate', 'script.generate_item')
			  AND (active.started_at IS NULL
			       OR julianday(active.started_at) >= julianday('now', '-45 minutes'))
		)
	)`

// ClaimNext atomically claims the best currently available queued job under
// the canonical persisted aging ordering, transitioning it to running (via
// Start). Returns (nil, nil) on empty queue. Implements Store.ClaimNext.
//
// Concurrency (post-PR-Polling design, ADR-0003 §Implementation-status #6
// supersession by PR-Queue-Split-claimMu cleanup, June 2026): the previous
// `claimMu` application-level mutex is REMOVED. Two workers racing the
// same row serialise on SQLite's WAL + the `AND revision = ?` CAS gate in
// Start() — the loser sees rows-affected=0 → job.ErrTransitionConflict,
// surfaced as an error to the caller (treated as "not claimed, retry
// next iteration"). Empty queue remains (nil, nil) for ErrNoRows on the
// initial SELECT.
func (r *SQLiteStore) ClaimNext(ctx context.Context, workerID string, leaseTTL time.Duration, types []string) (*job.Job, error) {
	now := time.Now()
	availableAt := timeutil.FormatRFC3339(now.UTC())
	if err := r.refreshClaimAging(ctx, now); err != nil {
		return nil, fmt.Errorf("ClaimNext: refresh aging: %w", err)
	}

	// Find the best candidate (queued only — ClaimNext in the domain interface
	// is the atomic claim + start, so we select from queued).
	query := `SELECT ` + jobColumns + ` FROM jobs
		WHERE status = 'QUEUED' AND (available_at IS NULL OR available_at <= ?) ` + claimOrderClause + ` LIMIT 1`
	args := []any{availableAt}
	if len(types) > 0 {
		placeholders := make([]string, len(types))
		args = []any{availableAt}
		for i, t := range types {
			placeholders[i] = "?"
			args = append(args, t)
		}
		query = `SELECT ` + jobColumns + ` FROM jobs
			WHERE status = 'QUEUED' AND (available_at IS NULL OR available_at <= ?) AND type IN (` + strings.Join(placeholders, ",") + `)
			` + backgroundClaimDeferralSQL + claimOrderClause + ` LIMIT 1`
	} else {
		query = `SELECT ` + jobColumns + ` FROM jobs
			WHERE status = 'QUEUED' AND (available_at IS NULL OR available_at <= ?)` +
			backgroundClaimDeferralSQL + claimOrderClause + ` LIMIT 1`
	}
	row := r.db.QueryRowContext(ctx, query, args...)
	j := &job.Job{}
	if err := scanJobColumns(row, j); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("ClaimNext: scan: %w", err)
	}
	if err := r.hydrateJob(ctx, j); err != nil {
		return nil, fmt.Errorf("ClaimNext: hydrate result: %w", err)
	}

	return r.claimCandidate(ctx, j, workerID, leaseTTL, now)
}

// claimPayloadMatchScan bounds each payload hydration page. claimNextScoped
// continues across pages until it finds a match or exhausts the queued rows;
// a matching job must not become invisible because it sorts behind this page.
const claimPayloadMatchScan = 64

// ClaimNextMatching is the payload-scoped form of ClaimNext: it claims the
// highest-priority QUEUED job of the requested types whose payload carries every
// key=value pair in match.
//
// It exists so ONE job type can be split across independently budgeted pools
// without a second job type (kernel/job.PayloadMatch). The payload is NOT part
// of the jobs-table projection (jobColumns reads an empty payload and the
// canonical bytes live in job_payloads with a legacy jobs.payload_json
// fallback), so the predicate runs in Go after hydration instead of in SQL.
//
// Correctness is unchanged where it matters: the winning row is still claimed by
// the same CAS Start() transition, so a racing unfiltered pool can only make
// this call return ErrTransitionConflict (treated by every claim loop as an
// empty poll), never a double claim.
func (r *SQLiteStore) ClaimNextMatching(ctx context.Context, workerID string, leaseTTL time.Duration, types []string, match job.PayloadMatch) (*job.Job, error) {
	if len(match) == 0 {
		return r.ClaimNext(ctx, workerID, leaseTTL, types)
	}
	return r.claimNextScoped(ctx, workerID, leaseTTL, types, match, nil)
}

// ClaimNextMatchingExcluding is the scoped claim with a payload EXCLUSION. It
// is what lets the DEFAULT pool stop claiming a phase that a dedicated pool
// owns: the general runner claims every type but excludes
// render_phase=settle, so a settle continuation can only be taken by the
// clip.render settle pool. An empty match AND empty exclude is the historical
// unscoped claim, so the method is a strict superset of ClaimNextMatching.
func (r *SQLiteStore) ClaimNextMatchingExcluding(ctx context.Context, workerID string, leaseTTL time.Duration, types []string, match job.PayloadMatch, exclude job.PayloadNotMatch) (*job.Job, error) {
	if len(match) == 0 && len(exclude) == 0 {
		return r.ClaimNext(ctx, workerID, leaseTTL, types)
	}
	return r.claimNextScoped(ctx, workerID, leaseTTL, types, match, exclude)
}

// claimNextScoped is the shared body of the payload-scoped claims: it buffers a
// bounded QUEUED candidate window, hydrates each payload (the payload is not
// part of the jobs-table projection), and claims the first candidate that
// satisfies the positive match AND is not excluded. The loser of a race is
// surfaced by the CAS Start() as ErrTransitionConflict, exactly like
// ClaimNext.
func (r *SQLiteStore) claimNextScoped(ctx context.Context, workerID string, leaseTTL time.Duration, types []string, match job.PayloadMatch, exclude job.PayloadNotMatch) (*job.Job, error) {
	now := time.Now()
	if err := r.refreshClaimAging(ctx, now); err != nil {
		return nil, fmt.Errorf("ClaimNextMatching: refresh aging: %w", err)
	}
	if phase, ok := match["render_phase"]; ok && phase != "" && len(match) == 1 && len(exclude) == 0 {
		return r.claimNextRenderPhase(ctx, workerID, leaseTTL, types, phase, now)
	}
	query := `WITH queued AS (SELECT ` + jobColumns + `,
		claim_effective_priority AS claim_effective_priority,
		created_at AS claim_cursor_created_at FROM jobs WHERE status = 'QUEUED'
		AND (available_at IS NULL OR available_at <= ?)` + backgroundClaimDeferralSQL
	args := []any{timeutil.FormatRFC3339(now.UTC())}
	if len(types) > 0 {
		placeholders := make([]string, len(types))
		for i, t := range types {
			placeholders[i] = "?"
			args = append(args, t)
		}
		query += ` AND type IN (` + strings.Join(placeholders, ", ") + `)`
	}
	// render_phase is the one payload scope used for the hot dedicated clip
	// render lane. New rows carry the same value in the indexed projection;
	// empty values remain eligible for legacy rows and are checked after
	// payload hydration below.
	if phase, ok := match["render_phase"]; ok && phase != "" {
		query += ` AND execution_lane IN (?, '')`
		args = append(args, phase)
	}
	if phase, ok := exclude["render_phase"]; ok && phase != "" {
		query += ` AND (execution_lane != ? OR execution_lane = '')`
		args = append(args, phase)
	}
	query += `) SELECT * FROM queued WHERE 1 = 1`
	baseArgs := append([]any(nil), args...)
	var cursor *claimCandidateCursor
	for {
		pageQuery := query
		pageArgs := append([]any(nil), baseArgs...)
		if cursor != nil {
			pageQuery += ` AND (claim_effective_priority < ? OR
				(claim_effective_priority = ? AND (claim_cursor_created_at > ? OR
				(claim_cursor_created_at = ? AND id > ?))))`
			pageArgs = append(pageArgs, cursor.effectivePriority, cursor.effectivePriority,
				cursor.createdAt, cursor.createdAt, cursor.jobID)
		}
		pageQuery += ` ORDER BY claim_effective_priority DESC, claim_cursor_created_at ASC, id ASC LIMIT ?`
		pageArgs = append(pageArgs, claimPayloadMatchScan)
		// Buffer one candidate page and CLOSE the cursor BEFORE hydrating it:
		// hydration issues its own queries, and a nested query inside an open
		// rows cursor deadlocks under a single-connection pool.
		rows, err := r.db.QueryContext(ctx, pageQuery, pageArgs...)
		if err != nil {
			return nil, fmt.Errorf("ClaimNextMatching: select: %w", err)
		}
		candidates := make([]*job.Job, 0, claimPayloadMatchScan)
		var lastCursor *claimCandidateCursor
		for rows.Next() {
			candidate := &job.Job{}
			var effectivePriority int64
			var createdAt string
			if scanErr := scanJobColumns(claimCandidateScanner{scanner: rows, effectivePriority: &effectivePriority, createdAt: &createdAt}, candidate); scanErr != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("ClaimNextMatching: scan: %w", scanErr)
			}
			candidates = append(candidates, candidate)
			lastCursor = &claimCandidateCursor{effectivePriority: effectivePriority, createdAt: createdAt, jobID: candidate.ID}
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("ClaimNextMatching: rows: %w", rowsErr)
		}
		_ = rows.Close()
		if len(candidates) == 0 {
			return nil, nil
		}
		cursor = lastCursor

		for _, candidate := range candidates {
			if handled, matches := schedulingProjectionMatches(candidate, match, exclude); handled {
				if !matches {
					continue
				}
				return r.claimCandidate(ctx, candidate, workerID, leaseTTL, now)
			}
			if hydrateErr := r.hydrateLatestPayload(ctx, candidate); hydrateErr != nil {
				return nil, fmt.Errorf("ClaimNextMatching: hydrate payload: %w", hydrateErr)
			}
			if len(match) > 0 && !job.MatchesPayload(candidate.Payload, match) {
				continue
			}
			if !job.ExcludesPayload(candidate.Payload, exclude) {
				continue
			}
			return r.claimCandidate(ctx, candidate, workerID, leaseTTL, now)
		}
	}
}

func (s claimCandidateScanner) Scan(dest ...any) error {
	dest = append(dest, s.effectivePriority, s.createdAt)
	return s.scanner.Scan(dest...)
}

// claimCandidate performs the atomic claim (CAS Start) for one chosen candidate
// and stamps the lease identity onto the returned snapshot.
func (r *SQLiteStore) claimCandidate(ctx context.Context, j *job.Job, workerID string, leaseTTL time.Duration, now time.Time) (*job.Job, error) {
	leaseID := fmt.Sprintf("lease_%d_%s", now.UnixNano(), hashutil.RandomString(8))
	leaseExpiry := now.Add(leaseTTL)
	startCmd := StartJob{
		JobID:    j.ID,
		WorkerID: workerID,
		LeaseID:  leaseID,
		LeaseTTL: leaseTTL,
		Revision: int64(j.Revision),
	}
	startedJob, err := r.Start(ctx, startCmd)
	if err != nil {
		return nil, fmt.Errorf("ClaimNext: start job %s: %w", j.ID, err)
	}
	startedJob.LeaseID = leaseID
	startedJob.LeaseExpiry = &leaseExpiry
	return startedJob, nil
}

// ── Start (internal, used by ClaimNext) ──────────────────────────────────

// Start transitions a queued or leased job to running.
func (r *SQLiteStore) Start(ctx context.Context, cmd StartJob) (*job.Job, error) {
	now := time.Now().UTC()
	leaseExpiry := now.Add(cmd.LeaseTTL)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("start: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'RUNNING', started_at = ?,
		 lease_expiry = ?, lease_id = ?, worker_id = ?,
		 revision = revision + 1, updated_at = ?
		 WHERE id = ? AND status IN ('QUEUED', 'LEASED')
		 AND revision = ?`,
		timeutil.FormatRFC3339(now), timeutil.FormatRFC3339(leaseExpiry),
		cmd.LeaseID, cmd.WorkerID,
		timeutil.FormatRFC3339(now),
		cmd.JobID, cmd.Revision,
	)
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, job.ErrTransitionConflict
	}
	if err := insertJobTimelineEvent(ctx, tx, cmd.JobID, "job_running", "job started", map[string]any{
		"status": string(job.StatusRunning), "worker_id": cmd.WorkerID, "lease_id": cmd.LeaseID,
		"revision": cmd.Revision + 1,
	}, now); err != nil {
		return nil, fmt.Errorf("start: insert job event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("start: commit: %w", err)
	}
	return r.Get(ctx, cmd.JobID)
}

// ── RenewLease ───────────────────────────────────────────────────────────

// RenewLease extends an existing lease for a running or finalizing job
// and atomically reports the post-renewal lease state (Fase 4(b),
// July 2026). The single SQL UPDATE + RETURNING clause composes the
// lease extension with the cancellation check in ONE round-trip,
// eliminating the pre-Fase-4 per-job 2-second IsCancelled-poll
// goroutine at worker_execution.go::startCancelWatcher.
//
// JOBS-T01-SQLITE-REPO (P0, 2026-07-15) signature-drift fix: the
// previous UPDATE silently bumped `revision = revision + 1`, which
// invalidated the worker's expectedRevision for subsequent Complete /
// Fail CAS checks (the kernel/job.Store::RenewLease signature has NO
// return channel for the new revision). Result: stale expectedRevision
// → CAS mismatch → tx rollback → RUNNING-state job orphaned in the
// broker. The fix removes the silent revision bump; the canonical
// invariant is that revision is bumped ONLY on fenced state
// transitions (Complete / Fail / ScheduleRetry / Cancel / Retry /
// FinalizeAggregateParent), NOT on lease extensions.
//
// LeaseState routing (godlike/06 SSOT, three-way filter):
//   - 0 rows updated → LeaseStateLeaseLost (lease stolen / expired /
//     reaped; no longer matches the worker_id fence). Companion
//     error returns the canonical job.ErrLeaseLost so callers can
//     errors.Is probe the pre-Fase-4 sentinel symmetrically.
//   - 1 row updated AND cancelled_at IS NOT NULL → LeaseStateCancelRequested.
//     The cancelled_at column is set by Cancel() at the canonical
//     Cancel primitive (kernel/job/store.go::Cancel); the renew-loop
//     picks it up here WITHOUT a separate SELECT (no lost-update race
//     between the renewal transaction and the operator-set
//     cancelled_at column).
//   - 1 row updated AND cancelled_at IS NULL → LeaseStateContinue.
//     The post-renewal lease_expiry + revision are surfaced via the
//     RETURNING clause for the worker's "must renew by" snapshot.
//
// godlike/07 fail-closed: the three-way filter runs INSIDE a single
// SQL statement so the row state observed here is the same as the
// row state used for the UPDATE — no SELECT-then-UPDATE race window
// where a concurrent Cancel could land between the two statements.
func (r *SQLiteStore) RenewLease(ctx context.Context, id string, workerID string, leaseTTL time.Duration) (job.RenewLeaseResult, error) {
	newExpiry := time.Now().Add(leaseTTL)
	// Use QueryRowContext (not ExecContext) so we can read the
	// RETURNING columns; rows-affected comes from the same row.
	var (
		stateW    string
		revisionW int
		expiryStr string
	)
	err := r.db.QueryRowContext(ctx,
		`UPDATE jobs SET lease_expiry = ?, updated_at = ?
		 WHERE id = ? AND status IN ('RUNNING', 'FINALIZING')
		 AND worker_id = ?
		 RETURNING
		   CASE WHEN cancelled_at IS NOT NULL THEN 'cancel_requested' ELSE 'continue' END,
		   revision,
		   lease_expiry`,
		timeutil.FormatRFC3339(newExpiry), timeutil.FormatRFC3339(time.Now()),
		id, workerID,
	).Scan(&stateW, &revisionW, &expiryStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 0 rows updated — lease stolen, expired, or reaped.
			return job.RenewLeaseResult{
				State: job.LeaseStateLeaseLost,
			}, fmt.Errorf("%w: renew lease", job.ErrLeaseLost)
		}
		return job.RenewLeaseResult{}, fmt.Errorf("RenewLease: %w", err)
	}
	// Decode the state.
	state := job.LeaseState(stateW)
	if !state.IsValid() {
		// Defensive: the SQL CASE expression can only emit
		// 'cancel_requested' or 'continue' (or omit the row for
		// lease_lost). An unknown value would be a SQL adapter
		// regression; surface it as a typed error so operators
		// see the diagnostic instead of a silent LeaseStateContinue
		// default that would mask cancellation.
		return job.RenewLeaseResult{}, fmt.Errorf("RenewLease: unknown lease state %q from SQL RETURNING", stateW)
	}
	// Decode the post-renewal expiry for the Continue branch.
	var newExpiryPtr *time.Time
	if state == job.LeaseStateContinue {
		// Use ParseRFC3339Ptr (the canonical timeutil helper that
		// returns *time.Time for the lease_expiry column; the
		// previous code called timeutil.ParseRFC3339 which does
		// not exist — the canonical surface is ParseRFC3339Ptr
		// for nullable + ParseRFC3339 for non-nullable; the
		// expiryStr from SQL RETURNING is never NULL, so either
		// is safe. ParseRFC3339Ptr returns nil on parse error
		// (no error return) so the nil-check below surfaces the
		// diagnostic.
		t := timeutil.ParseRFC3339Ptr(expiryStr)
		if t == nil {
			return job.RenewLeaseResult{}, fmt.Errorf("RenewLease: parse lease_expiry %q: invalid RFC3339", expiryStr)
		}
		newExpiryPtr = t
	}
	return job.RenewLeaseResult{
		State:          state,
		NewLeaseExpiry: newExpiryPtr,
		JobRevision:    revisionW,
	}, nil
}

// ── RequeueExpiredLeases ────────────────────────────────────────────────

// RequeueExpiredLeases reclaims leased/running jobs with expired leases.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5.b (July 2026, surfaced by
// lifecycle_p1b_test.go): the previous implementation iterated over
// the SELECT rows handle WHILE calling requeueSingle → BeginTx, which
// held a SQLite SHARED read lock on the database for the entire loop.
// The subsequent BeginTx (for the per-row UPDATE) needed a RESERVED
// write lock; in non-WAL deployments (and in the P1.B test fixture,
// which uses a tempfile without WAL) this deadlocked with rows-affected=0.
//
// godlike/07 fail-closed: the fix drains the SELECT into a local slice
// and CLOSES the rows handle BEFORE invoking requeueSingle. This
// releases the SHARED lock so each per-row BeginTx can acquire its
// RESERVED lock without contention. The fix is correctness-preserving
// in WAL mode (the per-row requeue semantics are unchanged) and is
// the only configuration that works in non-WAL deployments.
// ReleaseOwnedLeases returns every active job owned by workerID to the queue.
//
// It is the graceful-shutdown half of the lease contract. RequeueExpiredLeases
// remains the hard-crash safety net, but waiting for the TTL after a clean
// restart leaves a job RUNNING with no worker for the whole lease window — the
// 2026-12-05 incident, where the operator had to cancel and re-enqueue by hand.
// Only rows owned by THIS worker are touched, so a concurrent worker (or a
// different process on a shared database) can never be reclaimed.
func (r *SQLiteStore) ReleaseOwnedLeases(ctx context.Context, workerID string, now time.Time) (int, error) {
	workerID = strings.TrimSpace(workerID)
	if workerID == "" {
		return 0, nil
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET status = 'QUEUED', worker_id = '', lease_id = '', lease_expiry = NULL,
		 revision = revision + 1, updated_at = ?
		 WHERE worker_id = ? AND status IN ('LEASED', 'RUNNING', 'FINALIZING')`,
		timeutil.FormatRFC3339(now), workerID)
	if err != nil {
		return 0, fmt.Errorf("releaseOwnedLeases: update: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("releaseOwnedLeases: rows affected: %w", err)
	}
	return int(n), nil
}

func (r *SQLiteStore) RequeueExpiredLeases(ctx context.Context, now time.Time, limit int) ([]RequeueResult, error) {
	nowStr := timeutil.FormatRFC3339(now)
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, retry_count, max_retries, revision
		 FROM jobs WHERE status IN ('LEASED', 'RUNNING', 'FINALIZING') AND lease_expiry < ?
		 ORDER BY lease_expiry LIMIT ?`, nowStr, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("requeueExpired: select: %w", err)
	}

	// Buffer the targets to memory and close the rows handle BEFORE
	// invoking requeueSingle. This releases the SQLite SHARED read
	// lock so the per-row BeginTx in requeueSingle can acquire its
	// RESERVED write lock without contention.
	type reqItem struct {
		jobID      string
		retryCount int
		maxRetries int
		revision   int
	}
	var items []reqItem
	for rows.Next() {
		var item reqItem
		if err := rows.Scan(&item.jobID, &item.retryCount, &item.maxRetries, &item.revision); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("requeueExpired: scan: %w", err)
		}
		items = append(items, item)
	}
	_ = rows.Close()

	var results []RequeueResult
	for _, item := range items {
		results = append(results, r.requeueSingle(ctx, item.jobID, item.retryCount, item.maxRetries, item.revision, now))
	}
	return results, nil
}

func (r *SQLiteStore) requeueSingle(ctx context.Context, jobID string, retryCount, maxRetries, revision int, now time.Time) RequeueResult {
	nowStr := timeutil.FormatRFC3339(now)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return RequeueResult{JobID: jobID, Error: fmt.Sprintf("begin tx: %v", err)}
	}
	defer func() { _ = tx.Rollback() }()

	// Determine current status.
	var currentStatus job.Status
	err = tx.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, jobID).Scan(&currentStatus)
	if err != nil {
		return RequeueResult{JobID: jobID, Error: fmt.Sprintf("select status: %v", err)}
	}
	if retryCount < maxRetries {
		// leased → queued (claimed but never started), running → retry_wait (was executing)
		targetStatus := job.StatusRetryWait
		eventType := "job_retry_wait"
		eventMsg := "Lease expired, retrying"
		if currentStatus == job.StatusLeased {
			targetStatus = job.StatusQueued
			eventType = "job_queued"
			eventMsg = "Lease expired, re-queued"
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE jobs SET status = ?, worker_id = '',
			 lease_id = '', lease_expiry = NULL, revision = revision + 1, updated_at = ?
			 WHERE id = ? AND status = ? AND lease_expiry < ? AND revision = ?`,
			targetStatus, nowStr, jobID, currentStatus, nowStr, revision)
		// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5.b (July 2026, surfaced by
		// lifecycle_p1b_test.go): split the error check so a SQL exec
		// error (e.g. "database is locked") is surfaced verbatim in
		// RequeueResult.Error instead of being masked as the generic
		// "rows affected 0". Operators need the actual error to
		// diagnose reclaim failures; the previous one-line check
		// collapsed both cases and made lock-contention debugging
		// impossible.
		if err != nil {
			return RequeueResult{JobID: jobID, Error: fmt.Sprintf("requeue update: %v", err)}
		}
		if mustRowsAffected(res) == 0 {
			return RequeueResult{JobID: jobID, Error: "rows affected 0 (CAS fence: status/lease_expiry/revision mismatch)"}
		}
		if err := insertJobTimelineEvent(ctx, tx, jobID, eventType, eventMsg, map[string]any{"status": string(targetStatus)}, now); err != nil {
			return RequeueResult{JobID: jobID, Error: fmt.Sprintf("insert job event: %v", err)}
		}
		if err := tx.Commit(); err != nil {
			return RequeueResult{JobID: jobID, Error: fmt.Sprintf("commit: %v", err)}
		}
		return RequeueResult{JobID: jobID, NewStatus: targetStatus}
	}
	// Exhausted → failed
	res, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'FAILED', completed_at = ?, error = ?,
		 worker_id = '', lease_id = '', lease_expiry = NULL, revision = revision + 1, updated_at = ?
		 WHERE id = ? AND status = ? AND lease_expiry < ? AND revision = ?`,
		nowStr, "max retries exhausted (reaper)", nowStr, jobID, currentStatus, nowStr, revision)
	// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 5.b (July 2026): same split as
	// the under-max-retries block above — surface the SQL error verbatim
	// instead of masking it as the generic "rows affected 0".
	if err != nil {
		return RequeueResult{JobID: jobID, Error: fmt.Sprintf("requeue exhausted update: %v", err)}
	}
	if mustRowsAffected(res) == 0 {
		return RequeueResult{JobID: jobID, Error: "rows affected 0 (CAS fence: status/lease_expiry/revision mismatch)"}
	}
	if err := insertJobTimelineEvent(ctx, tx, jobID, "job_failed", "max retries exhausted", map[string]any{
		"status": string(job.StatusFailed), "error": "max retries exhausted (reaper)",
	}, now); err != nil {
		return RequeueResult{JobID: jobID, Error: fmt.Sprintf("insert job event: %v", err)}
	}
	if err := tx.Commit(); err != nil {
		return RequeueResult{JobID: jobID, Error: fmt.Sprintf("commit: %v", err)}
	}
	return RequeueResult{JobID: jobID, NewStatus: job.StatusFailed}
}

func mustRowsAffected(res sql.Result) int {
	n, _ := res.RowsAffected()
	return int(n)
}
