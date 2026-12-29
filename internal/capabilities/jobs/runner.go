package jobs

import (
	"context"
	"fmt"
	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"

	capjobregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobregistry"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	instaeditcalendar "github.com/Marcuss-ops/PipelineGen/internal/platform/instaeditcalendar"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"go.uber.org/zap"
)

type Runner struct {
	repo       job.Store
	dispatcher *Dispatcher
	log        *zap.Logger
	cfg        RunnerConfig
	reg        *jobscheduling.Registry
	broker     CompletionPort
	jobLedger  capjobregistry.Registry
	observer   *kernobs.RunObserver

	// resourceSampler is the run-scoped resource telemetry port (August
	// 2026), propagated to every Worker by buildWorkers. nil = workers
	// run un-instrumented (fixtures keep working).
	resourceSampler kernobs.RunResourceSampler
	// host is the hostname stamped on every resource observation.
	host string

	// claimSnapshot is the claim-time KPI snapshotter (prepared_at_claim_ratio)
	// propagated to every Worker by buildWorkers. It fires on the real
	// ClaimNext() instant — before any unit executes. nil = un-instrumented.
	claimSnapshot ClaimSnapshotter

	// parentNotifier is the event-driven aggregate-parent finaliser propagated
	// to every Worker by buildWorkers. nil = polling-only parent finalisation
	// (correct, but every fan-out pays the sweeper's interval as completion
	// latency).
	parentNotifier   ParentCompletionNotifier
	calendarReporter *instaeditcalendar.Reporter
}

func NewRunner(repo job.Store, dispatcher *Dispatcher, log *zap.Logger, cfg RunnerConfig) *Runner {
	if cfg.Workers <= 0 {
		cfg.Workers = 1
	}
	return &Runner{
		repo:       repo,
		dispatcher: dispatcher,
		log:        log,
		cfg:        cfg,
	}
}

func (r *Runner) WithRegistry(reg *jobscheduling.Registry) *Runner {
	r.reg = reg
	return r
}

func (r *Runner) WithBroker(broker CompletionPort) *Runner {
	r.broker = broker
	return r
}

func (r *Runner) WithJobRegistry(reg capjobregistry.Registry) *Runner {
	r.jobLedger = reg
	return r
}

func (r *Runner) WithObserver(obs *kernobs.RunObserver) *Runner {
	r.observer = obs
	return r
}

// WithResourceSampler attaches the run-scoped resource telemetry port
// (August 2026) and the hostname stamped on every observation. Mirrors the
// WithObserver fluent-setter precedent; buildWorkers propagates both to
// every Worker. Nil-tolerant: a nil sampler keeps the legacy
// un-instrumented worker path.
func (r *Runner) WithResourceSampler(s kernobs.RunResourceSampler, host string) *Runner {
	r.resourceSampler = s
	r.host = host
	return r
}

// WithClaimSnapshotter attaches the claim-time KPI snapshotter
// (prepared_at_claim_ratio photography) to the Runner; buildWorkers
// propagates it to every Worker, which captures the durable snapshot the
// instant ClaimNext returns. Nil-tolerant: a nil snapshotter keeps the
// legacy un-instrumented worker path.
func (r *Runner) WithClaimSnapshotter(snapshotter ClaimSnapshotter) *Runner {
	r.claimSnapshot = snapshotter
	return r
}

// WithParentCompletionNotifier attaches the event-driven aggregate-parent
// finaliser to the Runner; buildWorkers propagates it to every Worker, which
// reports each child that commits terminal. Nil-tolerant: without a notifier
// the aggregator's recovery sweep is the only finalisation path, which is
// correct but pays the sweep interval as latency on every fan-out.
func (r *Runner) WithCalendarReporter(reporter *instaeditcalendar.Reporter) *Runner {
	r.calendarReporter = reporter
	return r
}

func (r *Runner) WithParentCompletionNotifier(n ParentCompletionNotifier) *Runner {
	r.parentNotifier = n
	return r
}

// buildWorkers constructs the worker pool and attaches every wired
// dependency (registry, broker, job ledger, observer) to each Worker.
// Start() runs these workers; the helper exists so tests can assert
// the attachment contract deterministically without goroutines.
func (r *Runner) buildWorkers() []*Worker {
	workers := make([]*Worker, 0, r.cfg.Workers)
	idPrefix := workerIDPrefix
	if r.cfg.PoolID != "" {
		idPrefix = fmt.Sprintf("%s_%s", workerIDPrefix, r.cfg.PoolID)
	}
	for i := 0; i < r.cfg.Workers; i++ {
		workerID := fmt.Sprintf("%s_%d", idPrefix, i+1)
		w := NewWorker(WorkerDeps{
			ID:               workerID,
			Repo:             r.repo,
			Dispatcher:       r.dispatcher,
			Notifier:         r.cfg.Notifier,
			Log:              r.log,
			LeaseTTL:         r.cfg.LeaseTTL,
			PollEvery:        r.cfg.PollEvery,
			Backoff:          r.cfg.Backoff,
			Types:            r.cfg.JobTypes,
			PayloadMatch:     r.cfg.PayloadMatch,
			PayloadNotMatch:  r.cfg.PayloadNotMatch,
			CalendarReporter: r.calendarReporter,
		})
		if i > 0 {
			// One sweeper per pool: concurrent sweepers only repeated the same
			// RETRY_WAIT scan and raced each other on requeue.
			w.sweepRetries = false
		}
		if r.reg != nil {
			w.WithRegistry(r.reg)
		}
		if r.broker != nil {
			w.WithBroker(r.broker)
		}
		if r.jobLedger != nil {
			w.WithJobRegistry(r.jobLedger)
		}
		if r.observer != nil {
			w.WithObserver(r.observer)
		}
		if r.resourceSampler != nil {
			w.WithResourceSampler(r.resourceSampler, r.host)
		}
		if r.claimSnapshot != nil {
			w.WithClaimSnapshotter(r.claimSnapshot)
		}
		if r.parentNotifier != nil {
			w.WithParentCompletionNotifier(r.parentNotifier)
		}
		workers = append(workers, w)
	}
	return workers
}

func (r *Runner) Start(ctx context.Context) {
	if r.calendarReporter != nil {
		concurrent.SafeGo("calendar-event-outbox", func() { _ = r.calendarReporter.Run(ctx) })
	}
	for _, w := range r.buildWorkers() {
		concurrent.SafeGo(fmt.Sprintf("worker-%s", w.id), func() {
			w.Start(ctx)
		})
	}
	<-ctx.Done()
}
