// Package jobs — worker.go (PR7 SLIM ORCHESTRATOR, June 2026).
//
// Per-Worker constructor + lifecycle entrypoint. Owns:
//
//   - package init + workerIDPrefix (host/pid bootstrap)
//
//   - type Worker struct (the single-instance Worker state)
//
//   - func NewWorker (constructor)
//
//   - func (w *Worker) WithRegistry (HC-1 typed Registry attach)
//
//   - func (w *Worker) jobTimeoutFor (private helper reading the
//     HC-1 snapshot)
//
//   - func (w *Worker) Start (the outer poll loop that applies the
//     jobs/scheduling polling state machine)
//
//   - func mapToRawMessage (free helper used by runJob on success
//     path; tiny enough to live in the bootstrap file as a stable
//     utility home)
//
//   - worker_polling.go        → sleepBackoff (timer + notifier Subscribe + ticker block)
//
//   - worker_execution.go      → runJob (per-job dispatch + finalisation with
//     finalizationCtx = context.Background() + finalizationTimeout invariant)
//
//   - worker_lease.go          → renewLeaseLoop (lease renewal ticker)
//
//   - worker_calendar_report.go → durable Calendar event reporting
//
// VINCOLI (PR7 rigid):
//  1. Stesso *Worker receiver — no new types/interfaces beyond what
//     the source already exports.
//  2. finalizationCtx invariant (worker_execution.go) MUST stay
//     `context.WithTimeout(context.Background(), finalizationTimeout)` —
//     AGENTS.md §context-util-table allowlist, allows the DB
//     final-state write AND the artifact-publication spine to survive
//     jobCtx cancellation.
//  3. No new abstraction helpers created (e.g. extracted
//     nextBackoff() / xmlLogEntry() etc. would violate the spec).
//
// ── HC-1 (June 2026): typed Registry-based timeout lookup ────────
//
// The pre-HC-1 worker.go carried a package-level global
// `var jobTimeoutRegistry` (a `map[JobType]time.Duration`) and
// exported `SetJobTimeout(t, d)` + a `jobTimeout(t)` helper
// protected by a `sync.RWMutex`. HC-1 removes the global in favour
// of a typed Registry on the Worker: composition root calls
// `WithRegistry(Compose())` (or any TimeoutResolver port) and
// the runJob path looks up `j.Type` in the snapshot `timeouts
// jobscheduling.TimeoutMap`.
//
// Anti-reintro gate: Check 40 in scripts/ci-architectural-checks.sh
// fails CI on any new `var jobTimeoutRegistry = ` /
// `SetJobTimeout(` caller / `jobTimeout(` helper usage.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	capjobregistry "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobregistry"
	jobscheduling "github.com/Marcuss-ops/PipelineGen/internal/capabilities/jobs/scheduling"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	instaeditcalendar "github.com/Marcuss-ops/PipelineGen/internal/platform/instaeditcalendar"
	metrics "github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

var workerIDPrefix string

func init() {
	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	workerIDPrefix = fmt.Sprintf("%s_%d", host, os.Getpid())
}

// Worker polls the domain Repository for queued jobs and dispatches
// them to registered handlers. It depends on the domain Repository
// interface, NOT on the concrete *Repository.
//
// Polling surface (PR-Polling / ADR §D6.5):
//   - BaseInterval is the canonical PollEvery (the first-claim cadence
//   - the post-successful-claim reset cadence). Set by the runner
//     via RunnerConfig.PollEvery.
//   - MaxBackoff / JitterFraction / ConsecutiveEmptyThreshold are the
//     backoff knobs (RunnerConfig.Backoff). Together they implement
//     the exponential-backoff state machine: idle Workers sleep for
//     exponentially-growing intervals (full-jitter spread, capped at
//     MaxBackoff) until a Wake-side Broadcast on the QueueNotifier
//     closes their sleep channel.
//   - notifier drive the wake-on-Enqueue (Subscribe() per iteration;
//     channel close = Broadcast on Enqueue / Retry / RequeueExpired).
//
// HC-1 (June 2026) additions:
//   - reg     *jobscheduling.Registry      — the typed config-port for per-job-type
//     execution timeouts. Set via WithRegistry()
//     at composition time. If nil, the worker
//     falls back to the canonical 10-minute
//     default for every job type.
//   - timeouts jobscheduling.TimeoutMap    — cached snapshot of reg.Compose() taken
//     at WithRegistry() time. The worker's
//     runJob path indexes this map by j.Type;
//     a zero value falls through to the
//     canonical default.
type Worker struct {
	id         string
	repo       job.Store
	dispatcher *Dispatcher
	log        *zap.Logger
	leaseTTL   time.Duration
	pollEvery  time.Duration
	backoff    BackoffConfig
	types      []string
	// match optionally narrows this worker's claims to jobs whose payload
	// carries the listed key=value pairs (kernel/job.PayloadMatch). Empty =
	// the historical unscoped claim.
	match job.PayloadMatch
	// notMatch optionally EXCLUDES jobs whose payload carries any of the listed
	// key=value pairs (kernel/job.PayloadNotMatch). It is how the default pool
	// stops claiming a phase a dedicated pool owns (e.g. render_phase=settle).
	// Empty = no exclusion.
	notMatch job.PayloadNotMatch
	notifier job.QueueNotifier
	reg      *jobscheduling.Registry
	timeouts jobscheduling.TimeoutMap

	// sweepRetries bounds the automatic RETRY_WAIT→QUEUED sweep to ONE worker
	// goroutine per pool (Runner.buildWorkers disables it on workers 2..N).
	// Defaults to true for direct NewWorker callers (tests).
	sweepRetries bool

	// broker is the typed narrow port (CompletionPort) consumed by
	// the Worker for artifact-producing job finalization. nil = legacy
	// w.repo.Complete path; non-nil = route ProducesArtifacts=true
	// jobs through broker.CompleteWithArtifacts per
	// PR-WORKER-RUNNER-INPROCESS-MIGRATION (July 2026). See
	// WithBroker() below + CompletionPort interface declaration at
	// internal/capabilities/jobs/queue/broker.go:50 for the contract.
	broker    CompletionPort
	jobLedger capjobregistry.Registry

	// observer is the kernel observability entry point (FASE 2, August
	// 2026). When non-nil, every claimed job in runJob gets a Run:
	// queue_wait_ms (created_at → started_at), wall_time_ms, status and
	// attempts. nil = legacy un-instrumented behaviour (test fixtures
	// that don't wire an observer keep working). See WithObserver().
	observer *kernobs.RunObserver

	// resourceSampler is the run-scoped resource telemetry port (August
	// 2026). When non-nil, runJob starts a 500ms sampling loop bound to
	// the run's canonical identity (run_id/job_id/attempt_id/worker_id/
	// host) and stops it when the run completes. nil = un-instrumented
	// behaviour (fixtures keep working). See WithResourceSampler().
	resourceSampler kernobs.RunResourceSampler
	// host is the hostname stamped on every resource observation.
	host string

	// claimSnapshot captures the durable prepared_at_claim_ratio KPI at the
	// INSTANT ClaimNext returns — before runJob executes any unit, so the
	// readiness photograph (required/ready/running/missing + ratio + saved
	// ms) is pristine. nil = legacy un-instrumented behaviour. See
	// WithClaimSnapshotter().
	claimSnapshot ClaimSnapshotter

	// parentNotifier is the optional event-driven parent finaliser. When
	// non-nil, a child job that commits terminal hands its parent to this
	// port so the aggregate parent turns terminal WITHOUT waiting for the
	// aggregator's recovery sweep. nil = polling-only behaviour, which is
	// correct (the sweep is the durability net) but pays the sweep's
	// interval as user-visible latency on every fan-out. See
	// WithParentCompletionNotifier().
	parentNotifier   ParentCompletionNotifier
	calendarReporter *instaeditcalendar.Reporter
}

// WorkerDeps carries the dependencies for NewWorker. Grouping them
// keeps the constructor under the archcheck 8-parameter cap while
// making the call sites self-documenting.
type WorkerDeps struct {
	ID         string
	Repo       job.Store
	Dispatcher *Dispatcher
	Notifier   job.QueueNotifier
	Log        *zap.Logger
	LeaseTTL   time.Duration
	PollEvery  time.Duration
	Backoff    BackoffConfig
	Types      []string
	// PayloadMatch optionally scopes this worker to a phase inside one job
	// type (kernel/job.PayloadMatch). Empty = unscoped.
	PayloadMatch job.PayloadMatch
	// PayloadNotMatch optionally excludes a phase from this worker
	// (kernel/job.PayloadNotMatch). Empty = no exclusion.
	PayloadNotMatch  job.PayloadNotMatch
	CalendarReporter *instaeditcalendar.Reporter
}

// NewWorker constructs a Worker.
//
// PR-Polling signature change vs the pre-PR-Poll shape (June 2026):
//   - `notifier QueueNotifier` is the new wake-on-Enqueue port.
//   - `pollEvery time.Duration` is the BASE interval (preserved from
//     the original signature).
//   - `backoff BackoffConfig` is the new arg carrying MaxBackoff /
//     JitterFraction / ConsecutiveEmptyThreshold (was a single
//     time.Duration; now a sub-struct to keep the function signature
//     flat, ≤8 args per PR-D cap).
//   - `types []string` is unchanged.
//
// HC-1 (June 2026): the per-job-type timeout lookup is NOT a constructor
// arg — callers must use `WithRegistry(reg *jobscheduling.Registry) *Worker` to
// attach the typed config-port. This keeps NewWorker under the PR-D
// 8-arg cap. Composition root (internal/app/registry.go::WireRegistry)
// is required to call WithRegistry(Compose()) AFTER NewWorker.
//
// Callers MUST pass a non-nil notifier; the worker pulls a fresh
// channel each iteration. Today the production wiring passes the
// in-process *SQLiteStore (the compile-time assertion in
// is the seam marker for a future adapter).
func NewWorker(deps WorkerDeps) *Worker {
	return &Worker{
		id:               deps.ID,
		repo:             deps.Repo,
		dispatcher:       deps.Dispatcher,
		log:              deps.Log,
		leaseTTL:         deps.LeaseTTL,
		pollEvery:        deps.PollEvery,
		backoff:          deps.Backoff,
		types:            deps.Types,
		match:            deps.PayloadMatch,
		notMatch:         deps.PayloadNotMatch,
		notifier:         deps.Notifier,
		calendarReporter: deps.CalendarReporter,
		sweepRetries:     true,
	}
}

// WithRegistry attaches a typed Registry to the Worker for per-job-type
// execution timeouts (HC-1, June 2026). Replaces the pre-HC-1
// package-level `var jobTimeoutRegistry` global, which was process-
// global mutable state. The worker snapshots reg.Compose() at attach
// time; a frozen Registry means the snapshot is also frozen, so the
// per-job lookup is branch-free (`timeouts[j.Type]`).
//
// Composition root pattern:
//
//	w := NewWorker(...).WithRegistry(Compose())
//
// Nil-tolerant: if reg is nil, the worker falls back to the canonical
// 10-minute default for every job type. This preserves the legacy
// "no timeouts configured" behaviour that test fixtures used to rely
// on; production wiring ALWAYS supplies Compose().
//
// Returns the receiver to allow builder-style chaining at the
// composition site.
func (w *Worker) WithRegistry(reg *jobscheduling.Registry) *Worker {
	w.reg = reg
	if reg != nil {
		w.timeouts = reg.Compose()
	} else {
		w.timeouts = nil
	}
	return w
}

// WithBroker attaches the canonical CompletionPort narrow port to
// the Worker for artifact-producing job finalization (PR-WORKER-
// RUNNER-INPROCESS-MIGRATION, July 2026).
//
// godlike/06 SSOT one-canonical-owner-per-fact: the port contract
// (CompletionPort.CompleteWithArtifacts) is declared EXACTLY ONCE
// in internal/capabilities/jobs/queue/broker.go:50 and consumed here
// through the typed narrow interface. The Worker does NOT depend on
// the broader 9-method Broker surface (RegisterWorker / Heartbeat /
// Claim / Renew / Progress / Complete / Fail / IsCancelled) because
// the Worker's finalization block in worker_execution.go calls only
// `cp.CompleteWithArtifacts` — depending on the narrower port per
// godlike/07 minimum-bleed.
//
// Mirrors the WithRegistry fluent-setter precedent (HC-1 June 2026)
// so the composition root uses an idiomatic builder-style chain:
//
//	NewWorker(...).WithRegistry(reg).WithBroker(cp)
//
// Nil-tolerant: a nil broker means the worker falls through to the
// legacy w.repo.Complete path inside runJob (worker_execution.go).
// This preserves the canonical "no broker configured" behaviour that
// legacy fixtures relied on; production wiring ALWAYS supplies a
// non-nil broker via the composition root.
//
// Returns the receiver to allow builder-style chaining at the
// composition site.
//
// Concrete compatibility: the in-process *local.Broker at
// internal/platform/jobs/local/broker.go satisfies CompletionPort
// structurally via its
// (ctx context.Context, cmd CompleteWithArtifactsCommand) ([]string, error)
// signature. No compile-time pin needed — Go's structural interface
// satisfaction handles this at the composition root in
// `internal/app/build_bundles_workers.go`.
func (w *Worker) WithBroker(cp CompletionPort) *Worker {
	w.broker = cp
	return w
}

// WithJobRegistry attaches the durable Job Registry projection to this worker.
func (w *Worker) WithJobRegistry(reg capjobregistry.Registry) *Worker {
	w.jobLedger = reg
	return w
}

// WithObserver attaches the kernel observability RunObserver to the
// Worker (FASE 2, August 2026). Mirrors the WithRegistry/WithBroker
// fluent-setter precedent so the composition root uses builder-style
// chaining:
//
//	NewWorker(...).WithRegistry(reg).WithBroker(cp).WithObserver(obs)
//
// Nil-tolerant: a nil observer means runJob skips instrumentation
// entirely (legacy behaviour preserved for fixtures that don't build
// an observer). Production wiring ALWAYS supplies a non-nil observer
// via the Runner (Runner.WithObserver → buildWorkers propagation).
//
// Returns the receiver to allow builder-style chaining at the
// composition site.
func (w *Worker) WithObserver(observer *kernobs.RunObserver) *Worker {
	w.observer = observer
	return w
}

// WithResourceSampler attaches the run-scoped resource telemetry port to
// the Worker (August 2026). Mirrors the WithObserver fluent-setter
// precedent; the composition root passes the concrete sampler built from
// the performance ResourceStore + procmetrics provider, plus the hostname
// stamped on every observation.
//
// Nil-tolerant: a nil sampler means runJob skips sampling entirely
// (legacy behaviour preserved for fixtures that don't wire one).
// Production wiring ALWAYS supplies a non-nil sampler via the Runner.
//
// Returns the receiver to allow builder-style chaining at the
// composition site.
func (w *Worker) WithResourceSampler(s kernobs.RunResourceSampler, host string) *Worker {
	w.resourceSampler = s
	w.host = host
	return w
}

// WithParentCompletionNotifier attaches the event-driven parent finaliser.
//
// Why this exists: an aggregate parent (clip.render's submit phase is the
// canonical one) deliberately completes as waiting_children while a child job
// owns the rest of the work. The parent only turns terminal when something
// re-reads the child — historically a background poll, which put the poll
// interval directly on the user-visible completion latency of every fan-out and
// kept a continuous query running for a case that is normally instantaneous.
//
// With a notifier wired, the terminal child is handed to the parent finaliser
// the moment its completion commits. The finalisation is the same no-lease CAS
// the poller uses, so a duplicate notification (or a notification racing the
// sweep) is an idempotent no-op. Notification is best-effort by contract: the
// child's terminal state is already durable, so a failure is logged and the
// recovery sweep finalises the parent — it never fails the completed job.
//
// Returns the receiver to allow builder-style chaining at the composition site.
func (w *Worker) WithParentCompletionNotifier(n ParentCompletionNotifier) *Worker {
	w.parentNotifier = n
	return w
}

// WithClaimSnapshotter attaches the claim-time KPI snapshotter to the Worker
// (prepared_at_claim_ratio photography). When set, Start captures a durable
// preparation_claim_snapshots row the instant ClaimNext returns — before
// runJob executes any unit — using the real attempt identity (jobID:revision).
// Errors are non-fatal: snapshotting is a control-plane side effect and must
// never delay or fail the claim path. Mirrors the WithObserver fluent-setter
// precedent; the Runner forwards it to every Worker via buildWorkers.
func (w *Worker) WithClaimSnapshotter(snapshotter ClaimSnapshotter) *Worker {
	w.claimSnapshot = snapshotter
	return w
}

// captureClaimSnapshot records the prepared_at_claim_ratio KPI for a just-
// claimed job via the durable preparation store snapshotter, when wired. It
// runs synchronously BEFORE runJob so the readiness counts reflect the exact
// claim instant (immediately after, RUNNING → READY / MISS → READY transitions
// destroy the pristine state). Errors are logged, never returned: snapshotting
// is a control-plane side effect and must not delay claim work.
func (w *Worker) captureClaimSnapshot(ctx context.Context, claimed *job.Job) {
	if w == nil || w.claimSnapshot == nil || claimed == nil {
		return
	}
	attemptID := fmt.Sprintf("%s:%d", claimed.ID, claimed.Revision)
	if _, err := w.claimSnapshot.SnapshotPreparationClaim(ctx, job.PreparationClaimInput{
		JobID:       claimed.ID,
		AttemptID:   attemptID,
		JobRevision: int64(claimed.Revision),
		ClaimedAt:   time.Now().UTC(),
	}); err != nil {
		w.log.Warn("claim-time preparation snapshot failed",
			zap.String("job_id", claimed.ID),
			zap.String("attempt_id", attemptID),
			zap.Error(err))
	}
}

// jobTimeoutFor returns the cached timeout for a job type, falling
// back to the canonical 10-minute default when (a) the worker has no
// attached registry, (b) the snapshot is nil, or (c) the job type is
// not registered. Mirrors the pre-HC-1 jobTimeout() helper semantics
// without the global mutex.
// Start runs the Worker poll loop until ctx is cancelled.
//
// State machine (PR-Polling / ADR §D6.5):
//  1. Initial sleep = pollEvery + jitter  (spreads Worker startup).
//  2. Loop:
//     a. ClaimNext; if err → sleep at BaseInterval (errors don't escalate).
//     b. (nil, nil) → empty; consecutiveEmpty++; if exceeds the
//     backoff threshold, double the backoff (capped at MaxBackoff)
//     with full-jitter sleep on the next iteration.
//     c. Non-nil lease → reset backoff to BaseInterval, dispatch.
//  3. Each sleep blocks on ctx.Done, notifier.Subscribe() wake, or
//     the jittered backoff timer — whichever fires first.
//
// Acceptance:
//   - After N consecutive empty claims (N = backoff.ConsecutiveEmptyThreshold),
//     the polling interval grows; capped at MaxBackoff. Idle CPU drops to
//     ~0% while sleeping.
//   - Enqueue / Retry / RequeueExpiredLeases trigger Broadcast on the
//     concrete notifier; the sleeping select wakes immediately and
//     Workers resume polling at the BaseInterval (backoff is reset on
//     the next successful claim).
//
// claimNext (payload-scoped claim dispatch) lives in worker_claim.go.

func (w *Worker) Start(ctx context.Context) {
	// A clean stop must hand its in-flight job back to the queue instead of
	// leaving it RUNNING with a dead worker until the lease TTL expires.
	defer w.releaseOwnedLeasesOnStop()
	w.log.Info("worker started",
		zap.String("worker_id", w.id),
		zap.Duration("base_poll_every", w.pollEvery),
		zap.Duration("max_backoff", w.backoff.MaxBackoff),
		zap.Int("consecutive_empty_threshold", w.backoff.ConsecutiveEmptyThreshold),
	)

	// Backoff state machine. Reset to base on successful claim;
	// grow on empty claims past the threshold.
	polling := jobscheduling.NewPollingState(w.pollEvery)

	// Initial jitter to spread Worker-goroutine startup.
	jitterInitial := jitterDuration(w.pollEvery/4, 1.0)
	if !w.sleepBackoff(ctx, w.pollEvery+jitterInitial) {
		w.log.Info("worker stopped (ctx before first claim)",
			zap.String("worker_id", w.id))
		return
	}

	for {
		if ctx.Err() != nil {
			w.log.Info("worker stopped",
				zap.String("worker_id", w.id),
				zap.Duration("current_backoff", polling.CurrentBackoff),
				zap.Int("consecutive_empty", polling.ConsecutiveEmpty))
			return
		}

		w.requeueDueRetries(ctx)

		j, err := w.claimNext(ctx)
		if err != nil {
			if errors.Is(err, job.ErrTransitionConflict) {
				// Expected under concurrent polling: another worker won the
				// CAS race and claimed the job first. Treat it as a normal
				// empty poll rather than a server-side error.
				if !w.sleepBackoff(ctx, w.effectiveSleep(w.pollEvery)) {
					w.log.Info("worker stopped", zap.String("worker_id", w.id))
					return
				}
				continue
			}
			w.log.Error("failed to claim next job", zap.Error(err))
			// Errors do NOT escalate backoff — the broker is presumed
			// transient. Sleep at BaseInterval.
			if !w.sleepBackoff(ctx, w.effectiveSleep(w.pollEvery)) {
				w.log.Info("worker stopped", zap.String("worker_id", w.id))
				return
			}
			continue
		}

		if j == nil {
			metrics.WorkerIdleTicksTotal.Inc()
			previous := polling
			polling, escalated := polling.RecordEmpty(w.pollEvery, jobscheduling.BackoffConfig(w.backoff))
			if escalated {
				metrics.WorkerBackoffEventsTotal.Inc()
				w.log.Debug("worker backoff escalated",
					zap.String("worker_id", w.id),
					zap.Int("consecutive_empty", polling.ConsecutiveEmpty),
					zap.Duration("from", previous.CurrentBackoff),
					zap.Duration("to", polling.CurrentBackoff))
			}

			if !w.sleepBackoff(ctx, w.effectiveSleep(polling.CurrentBackoff)) {
				w.log.Info("worker stopped", zap.String("worker_id", w.id))
				return
			}
			continue
		}

		// Successful claim — reset backoff state.
		if polling.ConsecutiveEmpty > 0 || polling.CurrentBackoff != w.pollEvery {
			w.log.Debug("worker backoff reset on successful claim",
				zap.String("worker_id", w.id),
				zap.Int("previous_consecutive_empty", polling.ConsecutiveEmpty),
				zap.Duration("previous_backoff", polling.CurrentBackoff))
		}
		polling = polling.ResetAfterClaim(w.pollEvery)

		// Claim-time KPI snapshot: the instant ClaimNext returns the job is
		// claimed and NO unit has executed yet — the pristine readiness
		// photograph (required/ready/running/missing + prepared_at_claim_ratio)
		// can only be captured here, before runJob starts mutating units.
		// Best-effort: a snapshot failure never delays or fails the claim.
		w.captureClaimSnapshot(ctx, j)

		w.runJob(ctx, j)
	}
}

// releaseOwnedLeasesOnStop requeues the jobs this worker still owns when Start
// returns. The context that stopped the worker is already cancelled, so the
// release runs on its own short deadline. A repository without the method (a
// test double, or an adapter that does not own leases) is left untouched.
func (w *Worker) releaseOwnedLeasesOnStop() {
	releaser, ok := w.repo.(interface {
		ReleaseOwnedLeases(context.Context, string, time.Time) (int, error)
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	released, err := releaser.ReleaseOwnedLeases(ctx, w.id, time.Now().UTC())
	if err != nil {
		w.log.Warn("release owned leases on shutdown failed",
			zap.String("worker_id", w.id), zap.Error(err))
		return
	}
	if released > 0 {
		w.log.Info("released owned job leases on shutdown",
			zap.String("worker_id", w.id), zap.Int("jobs", released))
	}
}

// requeueDueRetries closes the retry lifecycle: ScheduleRetry records a
// RETRY_WAIT row, while ClaimNext only accepts QUEUED rows. The persisted
// UpdatedAt and RetryCount provide a deterministic backoff without adding a
// second scheduler or making SQLite state non-canonical.
func (w *Worker) requeueDueRetries(ctx context.Context) {
	if !w.sweepRetries {
		return
	}
	// Atomic sweep: the store transitions due RETRY_WAIT rows with a per-row
	// CAS, so a race is a silent no-op instead of "invalid status \"QUEUED\""/
	// "RUNNING" warnings (255.477/day measured on 2026-12-16).
	type atomicRequeuer interface {
		RequeueDueRetries(context.Context, time.Time, int) (int, error)
	}
	if requeuer, ok := w.repo.(atomicRequeuer); ok {
		if _, err := requeuer.RequeueDueRetries(ctx, time.Now().UTC(), 100); err != nil && !errors.Is(err, context.Canceled) {
			w.log.Warn("failed to requeue due retry-wait jobs", zap.Error(err))
		}
		return
	}
	// Fallback for stores that only expose Retry(). A lost race now returns
	// ErrTransitionConflict (wrapped), so it stays silent here too.
	status := job.StatusRetryWait
	waiting, err := w.repo.List(ctx, job.Filter{Status: &status, Limit: 100})
	if err != nil {
		w.log.Warn("failed to list retry-wait jobs", zap.Error(err))
		return
	}
	now := time.Now().UTC()
	for i := range waiting {
		j := &waiting[i]
		if !jobscheduling.RetryDue(j, now) {
			continue
		}
		if _, err := w.repo.Retry(ctx, j.ID); err != nil {
			// An exhausted retry budget is terminal: the store already moved the
			// row to FAILED and dead-lettered it, so this fires once per job and is
			// logged distinctly from the transient requeue failure below.
			if errors.Is(err, job.ErrRetryExhausted) {
				w.log.Error("retry-wait job exhausted its retry budget — failed and dead-lettered",
					zap.String("job_id", j.ID), zap.Int("retry_count", j.RetryCount), zap.Int("max_retries", j.MaxRetries), zap.Error(err))
				continue
			}
			if !errors.Is(err, job.ErrTransitionConflict) {
				w.log.Warn("failed to requeue retry-wait job", zap.String("job_id", j.ID), zap.Error(err))
			}
		}
	}
}

// mapToRawMessage marshals a map to json.RawMessage, returning "{}"
// on nil/empty/error cases (the canonical "Complete a job with an
// empty result body" sentinel). Free func — no *Worker receiver
// needed — kept in the bootstrap file as a stable utility home.
func mapToRawMessage(m map[string]any) json.RawMessage {
	if m == nil {
		return json.RawMessage("{}")
	}
	b, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}
