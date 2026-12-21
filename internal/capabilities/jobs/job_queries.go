// Package jobs — job_queries.go: read-side job query surface.
//
// PR-GODOBJ-6 (July 2026): mechanically extracted from service.go
// per the god-object decomposition plan. Zero behavior changes.
//
// GetStats returns the canonical kernel job.JobStats DTO, keeping the
// application query surface independent from a persistence adapter.
package jobs

import (
	"context"
	"fmt"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

type requeueExpiredLeaser interface {
	RequeueExpiredLeasesNoArg(context.Context) error
}

type statsProvider interface {
	GetStats(context.Context) (*job.JobStats, error)
}

// awaitingAggregationLister is the narrow Pattern-0 port the parent
// aggregator's ListAwaitingAggregation relies on. The canonical
// The SQLite adapter satisfies it (migration 127 + repository.go).
//
// Commit 3 P0 #4 (July 2026): parentType parameter added so script
// and voiceover aggregators can use the same query.
type awaitingAggregationLister interface {
	ListAwaitingAggregation(ctx context.Context, parentType string, limit int) ([]job.Job, error)
}

func (s *Service) Get(ctx context.Context, id string) (*job.Job, error) {
	return s.repo.Get(ctx, id)
}

// GetStatus delegates to the broker's lightweight status projection when
// available (ticket 05, 2026-12-16). The SQLite broker implements it with a
// single indexed SELECT on the jobs row, without payload/result hydration.
func (s *Service) GetStatus(ctx context.Context, id string) (*job.JobStatusView, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("jobs: GetStatus: repo not wired")
	}
	reader, ok := s.repo.(job.StatusReader)
	if !ok {
		return nil, fmt.Errorf("jobs: GetStatus: broker %T does not implement job.StatusReader", s.repo)
	}
	return reader.GetStatus(ctx, id)
}

func (s *Service) FindActiveByKey(ctx context.Context, activeKey string) (*job.Job, error) {
	return s.repo.FindActiveByKey(ctx, activeKey)
}

// idempotencyLookupFinder is the narrow admin-lookup port (SG-46)
// resolved against the wired broker by type assertion, mirroring
// GetStatus above: brokers without it fail the lookup closed instead of
// silently degrading to a full scan.
type idempotencyLookupFinder interface {
	FindByIdempotencyKey(ctx context.Context, idempotencyKey string) (*job.Job, error)
	FindByCorrelationID(ctx context.Context, correlationID string) (*job.Job, error)
}

func (s *Service) idempotencyFinder() (idempotencyLookupFinder, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("jobs: idempotency lookup: repo not wired")
	}
	finder, ok := s.repo.(idempotencyLookupFinder)
	if !ok {
		return nil, fmt.Errorf("jobs: idempotency lookup: broker %T does not implement FindByIdempotencyKey/FindByCorrelationID", s.repo)
	}
	return finder, nil
}

// FindByIdempotencyKey resolves a producer idempotency key to its most
// recent job for the admin lookup surface (SG-46). Returns (nil, nil)
// when the key is unknown.
func (s *Service) FindByIdempotencyKey(ctx context.Context, idempotencyKey string) (*job.Job, error) {
	finder, err := s.idempotencyFinder()
	if err != nil {
		return nil, err
	}
	return finder.FindByIdempotencyKey(ctx, idempotencyKey)
}

// FindByCorrelationID resolves a correlation id to its most recent job
// for the admin lookup surface (SG-46). Returns (nil, nil) when unknown.
func (s *Service) FindByCorrelationID(ctx context.Context, correlationID string) (*job.Job, error) {
	finder, err := s.idempotencyFinder()
	if err != nil {
		return nil, err
	}
	return finder.FindByCorrelationID(ctx, correlationID)
}

func (s *Service) List(ctx context.Context, filter job.Filter) ([]job.Job, error) {
	return s.repo.List(ctx, filter)
}

// ListAwaitingAggregation returns parent jobs awaiting aggregation
// (parent_state = waiting_children, broker status IN RUNNING/
// FINALIZING/SUCCEEDED) filtered by parentType.
//
// Commit 3 P0 #4: parentType parameter scopes the query so script
// and voiceover aggregators don't cross-pollinate. Only waiting_children
// is queried — partial_success is terminal (P0 #7).
//
// Delegates to the repository's optimized query via type-assertion.
// When limit <= 0, defaults to 100.
func (s *Service) ListAwaitingAggregation(ctx context.Context, parentType string, limit int) ([]job.Job, error) {
	if s == nil {
		return nil, fmt.Errorf("jobs: ListAwaitingAggregation: nil receiver (composition bug)")
	}
	if s.repo == nil {
		return nil, fmt.Errorf("jobs: ListAwaitingAggregation: repo not wired")
	}
	lister, ok := s.repo.(awaitingAggregationLister)
	if !ok {
		return nil, fmt.Errorf("jobs: ListAwaitingAggregation: underlying broker %T does not implement awaiting-aggregation lister — migration 127 required", s.repo)
	}
	return lister.ListAwaitingAggregation(ctx, parentType, limit)
}

// ListEvents returns the timeline events for a given job.
// Implements job.Service interface.
func (s *Service) ListEvents(ctx context.Context, jobID string) ([]job.Event, error) {
	return s.repo.ListEvents(ctx, jobID)
}

// IsTerminal reports whether the job status is a terminal state.
// Implements job.Service interface.
func (s *Service) IsTerminal(status job.Status) bool {
	return status.IsTerminal()
}

func (s *Service) RequeueExpiredLeases(ctx context.Context) error {
	provider, ok := s.repo.(requeueExpiredLeaser)
	if !ok {
		return fmt.Errorf("requeue expired leases: repository does not support RequeueExpiredLeasesNoArg")
	}
	return provider.RequeueExpiredLeasesNoArg(ctx)
}

// GetStats returns aggregated job statistics.
func (s *Service) GetStats(ctx context.Context) (*job.JobStats, error) {
	provider, ok := s.repo.(statsProvider)
	if !ok {
		return nil, fmt.Errorf("get stats: repository does not support GetStats")
	}
	return provider.GetStats(ctx)
}
