package indexevent

import (
	"context"
	"fmt"
)

// EnqueueOutcome is the part of an outbox enqueue result the index-request
// emitters need: whether the event was inserted and the existing terminal
// status when it collided with an idempotent duplicate.
type EnqueueOutcome struct {
	Inserted       bool
	ExistingStatus string
}

// EnqueueFunc performs the engine-specific outbox insert. Priority is the
// request priority (0 = plain enqueue). The closure owns the transaction and
// the box, so this package stays SQL-free.
type EnqueueFunc func(ctx context.Context, built Result, priority int) (EnqueueOutcome, error)

// Commit is the single sequence shared by the PostgreSQL and the legacy
// SQLite index-request emitters: derive the canonical event and enqueue it.
// Validation of asset_id/source_version lives in Build (SSOT).
func Commit(ctx context.Context, req Request, enqueue EnqueueFunc) (Result, EnqueueOutcome, error) {
	if enqueue == nil {
		return Result{}, EnqueueOutcome{}, fmt.Errorf("asset committer: index request outbox is required")
	}
	built, err := Build(req)
	if err != nil {
		return Result{}, EnqueueOutcome{}, fmt.Errorf("asset committer: %w", err)
	}
	out, err := enqueue(ctx, built, req.Priority)
	if err != nil {
		return Result{}, EnqueueOutcome{}, fmt.Errorf("asset committer: enqueue outbox event: %w", err)
	}
	return built, out, nil
}
