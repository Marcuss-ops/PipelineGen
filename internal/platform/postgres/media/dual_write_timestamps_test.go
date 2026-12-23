// Package media_test — dual_write_timestamps_test.go pins the migration 026
// contract on the PostgreSQL media outbox: the legacy TEXT timestamp siblings
// were dropped, so claim/completion/retry/terminal paths must write the typed
// TIMESTAMPTZ columns directly.
package media_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

func readOutboxTimestamp(t *testing.T, db *sql.DB, eventID int64, column string) sql.NullTime {
	t.Helper()
	var ts sql.NullTime
	// The column name is test-controlled (never user input), so the format
	// splice cannot inject SQL.
	query := `SELECT ` + column + ` FROM outbox_events WHERE id = $1`
	if err := db.QueryRow(query, eventID).Scan(&ts); err != nil {
		t.Fatalf("read %s for event %d: %v", column, eventID, err)
	}
	return ts
}

func TestOutboxContractTimestampsAreTyped(t *testing.T) {
	db := newMediaTestDB(t)
	ctx := context.Background()
	repo := pgmedia.NewOutboxRepository(db)

	const (
		claimAsset = "yt_contract_claim_v1"
		retryAsset = "yt_contract_retry_v1"
		deadAsset  = "yt_contract_deadletter_v1"
		workerID   = "contract-worker"
	)

	for _, id := range []string{claimAsset, retryAsset, deadAsset} {
		seedIndexableAsset(t, db, id)
	}

	claimOne := func() *pgmedia.OutboxClaim {
		t.Helper()
		claim, err := repo.ClaimNext(ctx, workerID, time.Minute)
		if err != nil {
			t.Fatalf("ClaimNext: %v", err)
		}
		if claim == nil {
			t.Fatal("expected a pending asset.index.requested event")
		}
		return claim
	}

	claimed := claimOne()
	if ts := readOutboxTimestamp(t, db, claimed.Event.ID, "lease_expiry_ts"); !ts.Valid {
		t.Error("claim must stamp lease_expiry_ts")
	}
	if ts := readOutboxTimestamp(t, db, claimed.Event.ID, "updated_at_ts"); !ts.Valid {
		t.Error("claim must stamp updated_at_ts")
	}

	if err := repo.MarkCompleted(ctx, claimed.Event.ID, claimed.LeaseID); err != nil {
		t.Fatalf("MarkCompleted: %v", err)
	}
	if ts := readOutboxTimestamp(t, db, claimed.Event.ID, "completed_at_ts"); !ts.Valid {
		t.Error("MarkCompleted must stamp completed_at_ts")
	}
	if ts := readOutboxTimestamp(t, db, claimed.Event.ID, "updated_at_ts"); !ts.Valid {
		t.Error("MarkCompleted must stamp updated_at_ts")
	}

	retried := claimOne()
	if err := repo.MarkFailed(ctx, retried.Event.ID, retried.LeaseID, "transient", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	if ts := readOutboxTimestamp(t, db, retried.Event.ID, "next_attempt_at_ts"); !ts.Valid {
		t.Error("MarkFailed retry must stamp next_attempt_at_ts")
	}
	if ts := readOutboxTimestamp(t, db, retried.Event.ID, "lease_expiry_ts"); ts.Valid {
		t.Error("MarkFailed retry must clear lease_expiry_ts")
	}

	dead := claimOne()
	if err := repo.MarkDeadLetter(ctx, dead.Event.ID, dead.LeaseID, "terminal"); err != nil {
		t.Fatalf("MarkDeadLetter: %v", err)
	}
	if ts := readOutboxTimestamp(t, db, dead.Event.ID, "lease_expiry_ts"); ts.Valid {
		t.Error("MarkDeadLetter must clear lease_expiry_ts")
	}
	if ts := readOutboxTimestamp(t, db, dead.Event.ID, "updated_at_ts"); !ts.Valid {
		t.Error("MarkDeadLetter must stamp updated_at_ts")
	}
}
