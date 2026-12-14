// Package sqlite — busy.go: the ONE predicate and retry loop for SQLITE_BUSY.
//
// SQLite reports contention to the caller instead of waiting forever: with
// _busy_timeout=5000 a writer that loses the WAL race by more than five
// seconds gets "database is locked". That is a scheduling accident, not a data
// error, and the caller must retry it (ticket stock-db-locked-20261213).
package sqlite

import (
	"context"
	"strings"
	"time"
)

// IsBusy reports whether the driver refused because another writer held the
// lock. It matches the driver's three spellings and nothing else, so a missing
// table or a constraint violation is never retried.
func IsBusy(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "database table is locked") ||
		strings.Contains(msg, "sqlite_busy")
}

// RetryOnBusy runs fn until it stops returning a busy error, the attempts are
// spent, or the context ends. attempts counts TOTAL calls, so 3 means one call
// plus two retries. backoff[i] is the wait before retry i+1; when the list is
// shorter than the retries the last entry repeats. The last error is returned
// unchanged, so the caller can classify it.
func RetryOnBusy(ctx context.Context, attempts int, backoff []time.Duration, fn func() error, onRetry ...func(int, error)) error {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		if !IsBusy(err) || attempt == attempts-1 {
			return err
		}
		for _, notify := range onRetry {
			if notify != nil {
				notify(attempt+1, err)
			}
		}
		wait := time.Duration(0)
		if len(backoff) > 0 {
			index := attempt
			if index >= len(backoff) {
				index = len(backoff) - 1
			}
			wait = backoff[index]
		}
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return lastErr
}
