package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestReleaseOwnedLeasesRequeuesOnlyOwnedActiveJobs pins the graceful-shutdown
// contract: a restarted service must not wait for the lease TTL to make its own
// orphaned job visible again, and must never reclaim another worker's row.
func TestReleaseOwnedLeasesRequeuesOnlyOwnedActiveJobs(t *testing.T) {
	store, db := setupLifecycleTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)

	seed := func(id, status, workerID string) {
		_, err := db.ExecContext(ctx,
			`INSERT INTO jobs (id, type, payload_json, status, worker_id, lease_id, lease_expiry,
				created_at, updated_at, started_at, revision, max_retries, retry_count, progress, error, correlation_id)
			 VALUES (?, 'p1b.test', '{}', ?, ?, 'lease', ?, ?, ?, ?, 3, 3, 0, 40, '', ?)`,
			id, status, workerID, now, now, now, now, "corr-"+id)
		require.NoError(t, err)
	}

	seed("owned-running", "RUNNING", "host_111_1")
	seed("owned-leased", "LEASED", "host_111_1")
	seed("other-running", "RUNNING", "host_222_1")
	seed("owned-completed", "COMPLETED", "host_111_1")

	released, err := store.ReleaseOwnedLeases(ctx, "host_111_1", time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, 2, released, "only the two active jobs owned by this worker are released")

	assertRow := func(id, wantStatus, wantWorker string) {
		var status, workerID string
		var leaseID *string
		var leaseExpiry *string
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT status, worker_id, lease_id, lease_expiry FROM jobs WHERE id = ?`, id).
			Scan(&status, &workerID, &leaseID, &leaseExpiry))
		require.Equal(t, wantStatus, status, "status of %s", id)
		require.Equal(t, wantWorker, workerID, "worker of %s", id)
		if wantStatus == "QUEUED" {
			// lease_id is NOT NULL with an empty-string default; expiry is nullable.
			require.NotNil(t, leaseID)
			require.Empty(t, *leaseID, "requeued %s must clear lease_id", id)
			require.Nil(t, leaseExpiry, "requeued %s must clear lease_expiry", id)
		}
	}

	assertRow("owned-running", "QUEUED", "")
	assertRow("owned-leased", "QUEUED", "")
	assertRow("other-running", "RUNNING", "host_222_1")
	assertRow("owned-completed", "COMPLETED", "host_111_1")

	// An empty worker id is never a wildcard.
	released, err = store.ReleaseOwnedLeases(ctx, "  ", time.Now().UTC())
	require.NoError(t, err)
	require.Zero(t, released)
}
