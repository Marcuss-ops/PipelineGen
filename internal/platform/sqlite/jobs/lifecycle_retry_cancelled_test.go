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
	"fmt"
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

// One slot release must not wake every parked job and recreate a retry storm.
func TestRequeueDeferredLongformOnePerRelease(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	for _, row := range []struct{ id, kind, status, reason string }{
		{"a", "script.generate", "RETRY_WAIT", "script longform lane busy: wait"},
		{"b", "script.generate", "RETRY_WAIT", "script longform lane busy: wait"},
		{"c", "script.generate", "CANCELLED", "script longform lane busy"},
		{"d", "script.generate", "RUNNING", "script longform lane busy"},
		{"e", "script.generate", "RETRY_WAIT", "remote unavailable"},
		{"f", "other", "RETRY_WAIT", "script longform lane busy"},
	} {
		_, err := db.ExecContext(ctx, `INSERT INTO jobs (id,type,payload_json,status,created_at,updated_at,revision,max_retries,retry_count,progress,error,correlation_id,deferred_until)
   VALUES (?,?,'{}',?,'2026-12-18T00:00:00Z','2026-12-18T00:00:00Z',1,3,0,0,?,?,'2099-01-01T00:00:00Z')`, row.id, row.kind, row.status, row.reason, row.id)
		require.NoError(t, err)
	}
	n, err := store.RequeueDeferredLongform(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM jobs WHERE id='a'`).Scan(&status))
	require.Equal(t, "QUEUED", status)
	require.NoError(t, db.QueryRow(`SELECT status FROM jobs WHERE id='b'`).Scan(&status))
	require.Equal(t, "RETRY_WAIT", status)
	n, err = store.RequeueDeferredLongform(ctx, "")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	n, err = store.RequeueDeferredLongform(ctx, "")
	require.NoError(t, err)
	require.Zero(t, n)
	for _, id := range []string{"c", "d", "e", "f"} {
		var revision int
		require.NoError(t, db.QueryRow(`SELECT revision FROM jobs WHERE id=?`, id).Scan(&revision))
		require.Equal(t, 1, revision, "ineligible job %s changed", id)
	}
}

// Concurrent slot releases must consume distinct oldest deferred jobs exactly
// once. This verifies the single-statement selection/update under real SQLite
// writer contention rather than only sequential calls.
func TestRequeueDeferredLongformConcurrentReleasesAreDistinct(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	const releases = 12
	for i := 0; i < releases; i++ {
		id := fmt.Sprintf("deferred-%02d", i)
		created := time.Date(2026, 12, 18, 0, i, 0, 0, time.UTC).Format(time.RFC3339)
		_, err := db.ExecContext(ctx, `INSERT INTO jobs (id,type,payload_json,status,created_at,updated_at,revision,max_retries,retry_count,progress,error,correlation_id,deferred_until)
   VALUES (?, 'script.generate', '{}', 'RETRY_WAIT', ?, ?, 1, 3, 0, 0, 'script longform lane busy: wait', ?, '2099-01-01T00:00:00Z')`, id, created, created, id)
		require.NoError(t, err)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	counts := make(chan int, releases)
	errs := make(chan error, releases)
	for i := 0; i < releases; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			n, err := store.RequeueDeferredLongform(ctx, "")
			counts <- n
			if err != nil {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(counts)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	total := 0
	for n := range counts {
		total += n
	}
	require.Equal(t, releases, total, "each slot release should wake one distinct job")

	var queued, maxRevision int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE status='QUEUED' AND error=''`).Scan(&queued))
	require.Equal(t, releases, queued)
	require.NoError(t, db.QueryRow(`SELECT MAX(revision) FROM jobs WHERE type='script.generate'`).Scan(&maxRevision))
	require.Equal(t, 2, maxRevision)
}
