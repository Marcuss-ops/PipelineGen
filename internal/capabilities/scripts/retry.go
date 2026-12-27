package scriptgeneration

import (
	"time"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// RetryDecision is the single retry verdict for a durable GenerationRun
// (SG-13). The job handler only translates it into a deferral or a terminal
// failure; it never re-derives the budget rules.
type RetryDecision struct {
	Retry    bool
	Delay    time.Duration
	Terminal bool
	Reason   string
}

// DecideRetry is the ONE owner of the run retry decision.
//
// A run qualifies for a deferred retry only when:
//   - the run is FAILED (any other status has not decided),
//   - the failure class is retryable,
//   - the run still has budget (AttemptCount < MaxRetries),
//   - the runner actually scheduled NextRetryAt (nil means terminal).
func DecideRetry(run *GenerationRun, class job.FailureClass) RetryDecision {
	if run == nil {
		return RetryDecision{Terminal: true, Reason: "missing run ledger row"}
	}
	if run.Status != RunStatusFailed {
		return RetryDecision{Terminal: true, Reason: "run is not failed"}
	}
	if !class.Retryable() {
		return RetryDecision{Terminal: true, Reason: "failure class is not retryable"}
	}
	if run.AttemptCount >= MaxRetries || run.NextRetryAt == nil {
		return RetryDecision{Terminal: true, Reason: "run retry budget exhausted"}
	}
	delay := time.Until(*run.NextRetryAt)
	if delay < 0 {
		delay = 0
	}
	return RetryDecision{Retry: true, Delay: delay, Reason: "run retry scheduled"}
}
