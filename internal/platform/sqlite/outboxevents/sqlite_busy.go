package outboxevents

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"time"
)

// IsSQLiteBusy recognizes the driver-independent SQLITE_BUSY family. The
// extended code is not stable across mattn/modernc drivers, so the canonical
// message plus the sentinel are both checked. A busy result is a WAIT: no
// event was claimed and no delivery attempt may be charged.
func IsSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "sqlite_busy") ||
		strings.Contains(message, "database is locked") ||
		strings.Contains(message, "database table is locked")
}

// boundedBusyDelay returns a jittered wait strictly inside the caller's
// deadline. It returns false when the context cannot wait any longer.
func boundedBusyDelay(ctx context.Context, attempt int, base time.Duration) (time.Duration, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	if base <= 0 {
		base = 50 * time.Millisecond
	}
	deadline, hasDeadline := ctx.Deadline()
	remaining := time.Until(deadline)
	if hasDeadline && remaining <= 0 {
		return 0, false
	}
	delay := base + time.Duration(rand.Int63n(int64(base/2)+1)) + time.Duration(attempt)*base/4
	if hasDeadline && delay >= remaining {
		delay = remaining / 2
	}
	if delay <= 0 {
		delay = time.Millisecond
	}
	return delay, true
}

// waitBusy waits without holding any SQLite transaction. It is called only
// after a failed CLAIM, never between a claim and its finalization.
func waitBusy(ctx context.Context, attempt int, base time.Duration) bool {
	delay, ok := boundedBusyDelay(ctx, attempt, base)
	if !ok {
		return false
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}

// BusyRetryError marks a write that could not be completed before its deadline
// because another connection owns the SQLite writer.
type BusyRetryError struct {
	Operation string
	Err       error
}

func (e *BusyRetryError) Error() string {
	return e.Operation + ": sqlite writer busy before deadline: " + e.Err.Error()
}

func (e *BusyRetryError) Unwrap() error { return e.Err }

var _ error = (*BusyRetryError)(nil)

// IsBusyRetry reports whether an error is a bounded, counted busy refusal.
func IsBusyRetry(err error) bool {
	var target *BusyRetryError
	return errors.As(err, &target)
}
