package finalization

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrFinalPlanTimeout is the typed replacement for the watcher's blind
// `>= 90 seconds` sleep (VS-20). The deadline is a budget, not a pause: the
// consumer starts as soon as FINAL_PLAN_READY arrives.
var ErrFinalPlanTimeout = errors.New("FINAL_PLAN_TIMEOUT")

// WaitForFinalPlan waits for an event on ch until the budget expires. The
// channel is expected to carry events for several runs; events belonging to
// another run are ignored instead of contaminating this delivery.
func WaitForFinalPlan(ctx context.Context, ch <-chan FinalPlanEvent, runID string, budget time.Duration) (FinalPlanEvent, error) {
	if budget <= 0 {
		return FinalPlanEvent{}, fmt.Errorf("%w: non-positive budget", ErrFinalPlanTimeout)
	}
	timer := time.NewTimer(budget)
	defer timer.Stop()
	for {
		select {
		case event, ok := <-ch:
			if !ok {
				return FinalPlanEvent{}, fmt.Errorf("%w: event channel closed", ErrFinalPlanTimeout)
			}
			if !event.BelongsTo(runID) {
				continue
			}
			return event, nil
		case <-timer.C:
			return FinalPlanEvent{}, fmt.Errorf("%w: run %s", ErrFinalPlanTimeout, runID)
		case <-ctx.Done():
			return FinalPlanEvent{}, ctx.Err()
		}
	}
}
