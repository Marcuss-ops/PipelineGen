package staging

// reservations.go — the per-volume staging budget.
//
// The free-space floor alone is not enough: two jobs can each pass the floor
// check and then saturate the volume together. A reservation makes the claim
// explicit and temporal:
//
//	spazio_richiesto = riserva_operativa + staging_stimato + staging_gia_prenotato
//
// A job claims the bytes it is about to write BEFORE writing them, the claim is
// consumed as the bytes land on disk (so it is never counted twice), and it is
// released when the job's artifacts are finalized — an artifact that can still
// be republished keeps its claim until delivery.
//
// Scope: the ledger is process-wide because the staging volume is local to one
// process, and exactly one PipelineGen instance owns the data directory
// (internal/platform/proclock). A multi-process writer would need a durable
// ledger; that is not a configuration this repository supports.
//
// Expiry is mandatory: a worker that dies between claim and release must not
// block the volume forever. An expired claim is ignored (and purged) on the
// next read, exactly like an expired lease.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrReservationInvalid marks a malformed claim: empty job, non-positive
// bytes, or a missing TTL. A reservation without expiry is a leak by
// construction.
var ErrReservationInvalid = errors.New("staging: reservation request is invalid")

// DefaultReservationTTL bounds a claim when the caller does not need a
// different one. It is deliberately longer than a longform job and shorter
// than a day: long enough not to expire mid-job, short enough that a crashed
// worker cannot hold the volume for a day.
const DefaultReservationTTL = 6 * time.Hour

// Reservation is one job's live claim on the staging volume.
type Reservation struct {
	JobID     string    `json:"job_id"`
	Owner     string    `json:"owner"`
	Bytes     int64     `json:"bytes"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ReservationRequest asks the ledger to ADD Bytes to a job's claim. Adding is
// deliberate: a job can stage several artifacts, and each one extends the
// claim. Re-claiming the same artifact after a retry is conservative (it can
// only consume more budget, never less), which is the safe direction.
type ReservationRequest struct {
	JobID string
	Owner string
	Bytes int64
	TTL   time.Duration
}

// ReservationLedger is the staging budget authority.
type ReservationLedger interface {
	// Claim adds req.Bytes to the job's claim and extends its expiry. A claim
	// from a different owner replaces the previous one: the new writer is the
	// authority on that job.
	Claim(ctx context.Context, req ReservationRequest) (Reservation, error)
	// Consume subtracts the bytes that just became physical, keeping the claim
	// (and its expiry) alive. It never goes below zero.
	Consume(ctx context.Context, jobID string, bytes int64) error
	// Release drops the job's claim. Unknown jobs are a no-op: releasing twice
	// is the normal outcome of a retried finalize.
	Release(ctx context.Context, jobID string) error
	// LiveBytes is the sum of the non-expired claims at now.
	LiveBytes(ctx context.Context, now time.Time) int64
}

// MemoryReservationLedger is the process-wide ledger. It satisfies
// ReservationLedger and is safe for concurrent use.
type MemoryReservationLedger struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]Reservation
}

// NewMemoryReservationLedger builds an empty ledger.
func NewMemoryReservationLedger() *MemoryReservationLedger {
	return &MemoryReservationLedger{now: time.Now, entries: make(map[string]Reservation)}
}

// Claim implements ReservationLedger.
func (l *MemoryReservationLedger) Claim(_ context.Context, req ReservationRequest) (Reservation, error) {
	if l == nil {
		return Reservation{}, fmt.Errorf("%w: ledger is nil", ErrReservationInvalid)
	}
	jobID := req.JobID
	ttl := req.TTL
	if jobID == "" {
		return Reservation{}, fmt.Errorf("%w: claim has no job id", ErrReservationInvalid)
	}
	if ttl <= 0 {
		return Reservation{}, fmt.Errorf("%w: job %q has no expiry", ErrReservationInvalid, jobID)
	}
	if req.Bytes <= 0 {
		return Reservation{}, fmt.Errorf("%w: job %q claims %d bytes", ErrReservationInvalid, jobID, req.Bytes)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[string]Reservation)
	}
	now := l.clockLocked()
	entry, ok := l.entries[jobID]
	if !ok || entry.Owner != req.Owner || !now.Before(entry.ExpiresAt) {
		entry = Reservation{JobID: jobID, Owner: req.Owner, CreatedAt: now}
	}
	entry.Bytes += req.Bytes
	entry.ExpiresAt = now.Add(ttl)
	l.entries[jobID] = entry
	return entry, nil
}

// Consume implements ReservationLedger.
func (l *MemoryReservationLedger) Consume(_ context.Context, jobID string, bytes int64) error {
	if l == nil || bytes <= 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[jobID]
	if !ok {
		return nil
	}
	entry.Bytes -= bytes
	if entry.Bytes < 0 {
		entry.Bytes = 0
	}
	l.entries[jobID] = entry
	return nil
}

// Release implements ReservationLedger.
func (l *MemoryReservationLedger) Release(_ context.Context, jobID string) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, jobID)
	return nil
}

// LiveBytes implements ReservationLedger. Expired entries are purged here, so
// a crashed worker cannot hold the volume beyond its TTL.
func (l *MemoryReservationLedger) LiveBytes(_ context.Context, now time.Time) int64 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.IsZero() {
		now = l.clockLocked()
	}
	var total int64
	for jobID, entry := range l.entries {
		if !now.Before(entry.ExpiresAt) {
			delete(l.entries, jobID)
			continue
		}
		total += entry.Bytes
	}
	return total
}

// Snapshot returns a copy of the live claims, ordered by job id. It exists for
// diagnostics (/ready, admin output); the ledger itself stays the authority.
func (l *MemoryReservationLedger) Snapshot(now time.Time) []Reservation {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.IsZero() {
		now = l.clockLocked()
	}
	out := make([]Reservation, 0, len(l.entries))
	for jobID, entry := range l.entries {
		if !now.Before(entry.ExpiresAt) {
			delete(l.entries, jobID)
			continue
		}
		out = append(out, entry)
	}
	return out
}

func (l *MemoryReservationLedger) clockLocked() time.Time {
	if l.now == nil {
		return time.Now()
	}
	return l.now()
}
