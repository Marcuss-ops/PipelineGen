package staging

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestReservationClaimAccumulatesAndConsumes(t *testing.T) {
	ledger := NewMemoryReservationLedger()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	ledger.now = func() time.Time { return now }
	ctx := context.Background()

	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "w", Bytes: 100, TTL: time.Hour}); err != nil {
		t.Fatalf("claim: %v", err)
	}
	// A second artifact of the same job extends the claim.
	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "w", Bytes: 50, TTL: time.Hour}); err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if live := ledger.LiveBytes(ctx, now); live != 150 {
		t.Fatalf("live bytes = %d, want 150", live)
	}
	// Consuming the bytes that became physical stops them counting twice.
	if err := ledger.Consume(ctx, "job-1", 100); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if live := ledger.LiveBytes(ctx, now); live != 50 {
		t.Fatalf("live bytes after consume = %d, want 50", live)
	}
	// Consuming more than the claim clamps at zero, never negative.
	if err := ledger.Consume(ctx, "job-1", 1000); err != nil {
		t.Fatalf("over-consume: %v", err)
	}
	if live := ledger.LiveBytes(ctx, now); live != 0 {
		t.Fatalf("live bytes after over-consume = %d, want 0", live)
	}
}

func TestReservationExpiryReleasesTheVolume(t *testing.T) {
	ledger := NewMemoryReservationLedger()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	ledger.now = func() time.Time { return now }
	ctx := context.Background()

	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "w", Bytes: 100, TTL: time.Minute}); err != nil {
		t.Fatalf("claim: %v", err)
	}
	now = now.Add(2 * time.Minute)
	// A crashed worker must not hold the volume beyond its TTL.
	if live := ledger.LiveBytes(ctx, now); live != 0 {
		t.Fatalf("expired claim still counted: %d", live)
	}
	if snap := ledger.Snapshot(now); len(snap) != 0 {
		t.Fatalf("expired claim still listed: %+v", snap)
	}
}

func TestReservationReleaseIsIdempotentAndReplacesOwner(t *testing.T) {
	ledger := NewMemoryReservationLedger()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	ledger.now = func() time.Time { return now }
	ctx := context.Background()

	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "worker-a", Bytes: 100, TTL: time.Hour}); err != nil {
		t.Fatalf("claim: %v", err)
	}
	// A resumed job on another worker takes over the claim instead of adding
	// to a stale estimate from the dead one.
	entry, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "worker-b", Bytes: 40, TTL: time.Hour})
	if err != nil {
		t.Fatalf("takeover claim: %v", err)
	}
	if entry.Bytes != 40 || entry.Owner != "worker-b" {
		t.Fatalf("takeover entry = %+v, want 40 bytes owned by worker-b", entry)
	}
	if err := ledger.Release(ctx, "job-1"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := ledger.Release(ctx, "job-1"); err != nil {
		t.Fatalf("second release must be a no-op: %v", err)
	}
	if live := ledger.LiveBytes(ctx, now); live != 0 {
		t.Fatalf("live bytes after release = %d, want 0", live)
	}
}

func TestReservationRejectsAClaimWithoutExpiryOrBytes(t *testing.T) {
	ledger := NewMemoryReservationLedger()
	ctx := context.Background()
	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "w", Bytes: 10}); !errors.Is(err, ErrReservationInvalid) {
		t.Fatalf("missing TTL error = %v, want ErrReservationInvalid", err)
	}
	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "job-1", Owner: "w", Bytes: 0, TTL: time.Hour}); !errors.Is(err, ErrReservationInvalid) {
		t.Fatalf("zero bytes error = %v, want ErrReservationInvalid", err)
	}
	if _, err := ledger.Claim(ctx, ReservationRequest{JobID: "", Owner: "w", Bytes: 10, TTL: time.Hour}); !errors.Is(err, ErrReservationInvalid) {
		t.Fatalf("empty job error = %v, want ErrReservationInvalid", err)
	}
}
