package jobs

import (
	"context"
	"fmt"
	"strings"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

const runStalledAfter = 30 * time.Minute

// RunStalledError is the typed terminal classification for a RUNNING run whose
// lease has expired. It is deliberately distinct from a retryable failure.
type RunStalledError struct {
	RunID string
	Age   time.Duration
}

func (e *RunStalledError) Error() string {
	if e == nil {
		return "RUN_STALLED"
	}
	return fmt.Sprintf("RUN_STALLED: run %s has been RUNNING for %s without a lease", e.RunID, e.Age.Round(time.Second))
}

func stalledRunError(run *scriptgen.GenerationRun, now time.Time) error {
	if run == nil || run.Status != scriptgen.RunStatusRunning || run.UpdatedAt.IsZero() {
		return nil
	}
	age := now.Sub(run.UpdatedAt)
	if age <= runStalledAfter {
		return nil
	}
	return &RunStalledError{RunID: run.ID, Age: age}
}

// durableRunOutcomeReadTimeout bounds the detached re-read of the durable run
// outcome. It is a pure SQLite read of a row that already exists, so the bound
// only protects against a wedged DB — never against the run itself.
const durableRunOutcomeReadTimeout = 5 * time.Second

// readRunOutcomeDetached re-reads the durable run with the cancellation
// stripped (a bounded context.WithoutCancel): the ctx that drove the attempt
// may already be dead, but the run ledger is not, and the run's own
// error_code/error_message is the outcome the job must route on.
func (h *GenerateJobHandler) readRunOutcomeDetached(ctx context.Context, runID string) (*scriptgen.GenerationRun, error) {
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), durableRunOutcomeReadTimeout)
	defer cancel()
	return h.runRepo.Get(detached, runID)
}

// incompleteRunError decides what a durable run that did NOT reach COMPLETED
// means for the JOB: a deferred wait, or a real failure.
//
// It is the ONE owner of that translation, so the handler body stays a straight
// line and the decision is unit-testable without a Runner.
func stampRunRetryBudget(result *scriptcontract.GenerateResult, run *scriptgen.GenerationRun) {
	if result == nil || run == nil {
		return
	}
	if result.RemoteFinalJob == nil {
		result.RemoteFinalJob = &scriptcontract.RemoteFinalJobResult{ReportOwner: scriptgen.FinalJobReportOwner}
	}
	result.RemoteFinalJob.RetryBudgetRemaining, result.RemoteFinalJob.RetryAt =
		scriptcontract.RetryBudgetFields(run.AttemptCount, scriptgen.MaxRetries, run.NextRetryAt)
}

func incompleteRunError(updated *scriptgen.GenerationRun) error {
	if updated == nil {
		return fmt.Errorf("generate job handler: durable run did not complete: run ledger row is missing")
	}
	status := strings.TrimSpace(string(updated.Status))
	if status == "" {
		status = "UNKNOWN_STATUS"
	}
	stage := strings.TrimSpace(string(updated.FailedStage))
	if stage == "" {
		stage = strings.TrimSpace(string(updated.CurrentStage))
	}
	if stage == "" {
		stage = "UNKNOWN_STAGE"
	}
	code := strings.TrimSpace(updated.ErrorCode)
	if code == "" && status == "RUNNING" {
		code = "RUN_INTERRUPTED"
	}
	if code == "" {
		code = "NO_ERROR_CODE"
	}
	message := strings.TrimSpace(updated.ErrorMessage)
	if message == "" && status == "RUNNING" {
		message = "durable run interrupted while RUNNING in stage " + stage
	}
	if message == "" {
		message = "no error message recorded"
	}
	summary := fmt.Sprintf(
		"run=%s status=%s stage=%s run attempt %d/%d code=%s message=%s",
		updated.ID, status, stage, updated.AttemptCount, scriptgen.MaxRetries, code, message)
	class := classifyRunFailure(stage, code, message)
	// DecideRetry is the single owner of the retry verdict (SG-13): only a
	// retryable class with remaining run budget and a scheduled NextRetryAt may
	// become a WAIT.
	if decision := scriptgen.DecideRetry(updated, class); decision.Retry {
		return job.DeferredAfter(decision.Delay, fmt.Sprintf(
			"durable run %s class=%s retry_at=%s", summary, class, updated.NextRetryAt.UTC().Format(time.RFC3339)))
	}
	return job.NewClassifiedFailure(class, stage, code,
		fmt.Sprintf("generate job handler: durable run failed: %s", summary))
}

// clearRunRetryScheduleTimeout bounds the detached write that removes a retry
// schedule the handler has just proven unreachable. The ctx that drove the
// attempt may already be dead; the ledger write must not inherit it.
const clearRunRetryScheduleTimeout = 5 * time.Second

// clearRunRetrySchedule removes the run's scheduled retry while preserving its
// real failure facts (stage/code/message/attempt). Without this, a
// deterministic failure leaves a `next_retry_at` pointing at a retry nobody will
// run — the exact orphan the deferral comment warns about.
func (h *GenerateJobHandler) clearRunRetrySchedule(ctx context.Context, run *scriptgen.GenerationRun) {
	if h == nil || h.runRepo == nil || run == nil {
		return
	}
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), clearRunRetryScheduleTimeout)
	defer cancel()
	noteRunLedgerFailure(h.log, "clear_permanent_retry", run.ID, h.runRepo.FailRun(detached, scriptgen.FailRunInput{
		RunID:        run.ID,
		FailedStage:  run.FailedStage,
		ErrorCode:    run.ErrorCode,
		ErrorMessage: run.ErrorMessage,
		AttemptCount: run.AttemptCount,
		NextRetryAt:  nil,
	}))
}

// pendingRunRetry reports whether a durable run that did NOT complete is still
// waiting on its own retry, and for how long.
//
// It is the single predicate behind "this failure is a WAIT, not an ending",
// and it is deliberately narrow:
//
//   - only a FAILED run qualifies (a run in any other state has not decided),
//   - only while the RUN still has budget (AttemptCount < MaxRetries) and the
//     runner actually wrote an instant (NextRetryAt != nil) — the runner clears
//     that pointer exactly when the budget is exhausted, which is what makes
//     the deferral loop terminate,
//   - a schedule already due yields a zero delay, and the worker fills the
//     deployment default; the wait is never negative.
//
// The run owns the cadence (RetryDelay in the runner), the job owns the wait
// accounting (kernel/job deferral: no retry consumed); keeping the predicate
// here means the two policies cannot disagree about what "still waiting" means.
func pendingRunRetry(run *scriptgen.GenerationRun) (time.Duration, bool) {
	if run == nil {
		return 0, false
	}
	class := classifyRunFailure(string(run.FailedStage), run.ErrorCode, run.ErrorMessage)
	decision := scriptgen.DecideRetry(run, class)
	if !decision.Retry {
		return 0, false
	}
	return decision.Delay, true
}
