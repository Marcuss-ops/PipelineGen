// Package jobs — lifecycle_retry_cancelled_test.go
//
// The 2026-09-30 Milton incident: three service restarts in one afternoon
// (deploy + two operator-side investigations) cancelled two RUNNING
// script.generate jobs mid-flight. Retry rejected CANCELLED ("invalid
// status"), so the only way forward was a brand-new submission — a new
// idempotency key and a full TTS/overlay replay of work whose durable
// checkpoints were still intact. These pins hold the fix: CANCELLED is a
// retryable source (the retry is always a deliberate operator call, never an
// automatic sweep), while genuinely terminal and active states stay
// rejected.
package jobs

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// TestRetry_RequeuesCancelledJobAfterServiceRestart pins the incident fix: a
// CANCELLED job (restart casualty, retry budget intact) re-enters the queue
// as QUEUED with cleared lease fields and without spending a retry.
func TestRetry_RequeuesCancelledJobAfterServiceRestart(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	const jobID = "retry-cancelled-restart"

	now := time.Now().UTC()
	_, err := db.ExecContext(ctx,
		`INSERT INTO jobs (id, type, payload_json, status, worker_id, lease_id, lease_expiry, cancelled_at,
			created_at, updated_at, started_at, revision, max_retries, retry_count, progress, error, correlation_id)
		VALUES (?, 'p1b.test', '{}', 'CANCELLED', '', '', NULL, ?, ?, ?, ?, 1, 3, 0, 50, '', 'corr-retry-cancelled')`,
		jobID, now.Format(time.RFC3339), now.Format(time.RFC3339), now.Format(time.RFC3339), now.Format(time.RFC3339))
	require.NoError(t, err, "seed CANCELLED job")

	retried, err := store.Retry(ctx, jobID)
	require.NoError(t, err, "a restart-cancelled job MUST be retryable")
	require.NotNil(t, retried)
	require.Equal(t, job.StatusQueued, retried.Status, "retry must requeue the job")
	require.Equal(t, 0, retried.RetryCount, "requeue after cancel must NOT spend the retry budget")
	require.Empty(t, retried.WorkerID)
	require.Empty(t, retried.LeaseID)
	var cancelledAt *string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT cancelled_at FROM jobs WHERE id = ?`, jobID).Scan(&cancelledAt))
	require.Nil(t, cancelledAt, "retry must clear the cancellation signal or the next lease renewal cancels the resumed job")
}

// TestRetry_RequeuesFailedJobStillWorks pins the pre-existing contract the fix
// must not regress: FAILED jobs remain retryable.
func TestRetry_RequeuesFailedJobStillWorks(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	const jobID = "retry-failed-still-works"

	now := time.Now().UTC()
	_, err := db.ExecContext(ctx,
		`INSERT INTO jobs (id, type, payload_json, status, worker_id, lease_id, lease_expiry,
			created_at, updated_at, started_at, revision, max_retries, retry_count, progress, error, correlation_id)
		VALUES (?, 'p1b.test', '{}', 'FAILED', '', '', NULL, ?, ?, ?, 2, 3, 1, 50, 'boom', 'corr-retry-failed')`,
		jobID, now.Format(time.RFC3339), now.Format(time.RFC3339), now.Format(time.RFC3339))
	require.NoError(t, err, "seed FAILED job")

	retried, err := store.Retry(ctx, jobID)
	require.NoError(t, err, "a FAILED job MUST stay retryable")
	require.Equal(t, job.StatusQueued, retried.Status)
}

// TestRetry_RejectsActiveAndSucceededStates pins the guard rails: QUEUED,
// RUNNING and SUCCEEDED rows must never pass the retry gate — a retry is a
// deliberate operator call on a dead job, never a duplicate dispatch.
func TestRetry_RejectsActiveAndSucceededStates(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, tc := range []struct{ id, status string }{
		{"retry-reject-queued", "QUEUED"},
		{"retry-reject-running", "RUNNING"},
		{"retry-reject-succeeded", "SUCCEEDED"},
	} {
		_, err := db.ExecContext(ctx,
			`INSERT INTO jobs (id, type, payload_json, status, worker_id, lease_id, lease_expiry,
				created_at, updated_at, started_at, revision, max_retries, retry_count, progress, error, correlation_id)
			VALUES (?, 'p1b.test', '{}', ?, '', '', NULL, ?, ?, ?, 1, 3, 0, 50, '', ?)`,
			tc.id, tc.status, now, now, now, tc.id)
		require.NoError(t, err, "seed %s job", tc.status)

		_, retryErr := store.Retry(ctx, tc.id)
		require.Error(t, retryErr, "%s must stay retry-rejected", tc.status)
		require.Contains(t, retryErr.Error(), "invalid status")
	}
}

// TestRequeueDueRetries_ConcurrentSweepersAreSilentNoOps pins the 2026-12-16
// fix: concurrent sweeps over the same due RETRY_WAIT job transition it once
// and lose the race silently (0 errors), never "invalid status QUEUED/RUNNING".
func TestRequeueDueRetries_ConcurrentSweepersAreSilentNoOps(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	const jobID = "requeue-race-job"
	old := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339)
	_, err := db.ExecContext(ctx,
		`INSERT INTO jobs (id, type, payload_json, status, worker_id, lease_id, lease_expiry,
		 created_at, updated_at, started_at, revision, max_retries, retry_count, progress, error, correlation_id, deferred_until)
		 VALUES (?, 'script.generate', '{}', 'RETRY_WAIT', '', '', NULL, ?, ?, ?, 1, 3, 1, 0, '', 'corr-requeue-race', ?)`,
		jobID, old, old, old, old)
	require.NoError(t, err)

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	total := make(chan int, 8)
	now := time.Now().UTC()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := store.RequeueDueRetries(ctx, now, 100)
			if err != nil {
				errCh <- err
			}
			total <- n
		}()
	}
	wg.Wait()
	close(errCh)
	close(total)
	for err := range errCh {
		t.Fatalf("concurrent requeue returned error: %v", err)
	}
	sum := 0
	for n := range total {
		sum += n
	}
	require.Equal(t, 1, sum, "exactly one sweeper must transition the row")
	j, err := store.Get(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, job.StatusQueued, j.Status)
	require.Nil(t, j.DeferredUntil)
}
