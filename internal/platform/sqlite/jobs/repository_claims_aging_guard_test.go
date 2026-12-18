package jobs

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"

	timeutil "github.com/Marcuss-ops/PipelineGen/pkg/timeutil"
)

// TestRefreshClaimAgingSkipsUntilCachedBoundary pins the 2026-12-16 audit fix:
// ClaimNext from ~42 polling workers must not take SQLite's write lock for the
// hourly aging UPDATE on every claim while no queued row is due. A transition
// back to QUEUED invalidates the guard.
func TestRefreshClaimAgingSkipsUntilCachedBoundary(t *testing.T) {
	db := newBrokerTestDB(t)
	store := NewSQLiteStore(db, zap.NewNop())
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	seedClaimQueuedJob(t, db, "aged", "clip.render", 4, `{}`)
	if _, err := db.ExecContext(ctx,
		`UPDATE jobs SET created_at = ?, claim_next_age_millis = 0 WHERE id = ?`,
		// One minute past the two-hour boundary: a bare -2h can land on the
		// truncate/format boundary and flake between 1 and 2 aged hours.
		timeutil.FormatRFC3339(now.Add(-2*time.Hour-time.Minute)), "aged"); err != nil {
		t.Fatal(err)
	}

	if err := store.refreshClaimAging(ctx, now); err != nil {
		t.Fatalf("first refreshClaimAging: %v", err)
	}
	var priority int
	if err := db.QueryRowContext(ctx, `SELECT claim_effective_priority FROM jobs WHERE id = ?`, "aged").Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 6 {
		t.Fatalf("claim_effective_priority = %d, want 6 (priority 4 + 2 aged hours)", priority)
	}

	// A row that becomes due inside the cached window must wait for the cached
	// boundary: the guard skips the UPDATE instead of writing on every claim.
	if _, err := db.ExecContext(ctx,
		`UPDATE jobs SET claim_effective_priority = 123, claim_next_age_millis = 0 WHERE id = ?`, "aged"); err != nil {
		t.Fatal(err)
	}
	if err := store.refreshClaimAging(ctx, now.Add(time.Second)); err != nil {
		t.Fatalf("guarded refreshClaimAging: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT claim_effective_priority FROM jobs WHERE id = ?`, "aged").Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 123 {
		t.Fatalf("claim_effective_priority = %d, want 123 (guard must skip the UPDATE until the boundary)", priority)
	}

	// Create/retry/requeue invalidate the guard so the next claim refreshes.
	store.invalidateClaimAgingGuard()
	if err := store.refreshClaimAging(ctx, now.Add(2*time.Second)); err != nil {
		t.Fatalf("refreshClaimAging after invalidation: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT claim_effective_priority FROM jobs WHERE id = ?`, "aged").Scan(&priority); err != nil {
		t.Fatal(err)
	}
	if priority != 6 {
		t.Fatalf("claim_effective_priority = %d, want 6 after invalidation", priority)
	}
}
