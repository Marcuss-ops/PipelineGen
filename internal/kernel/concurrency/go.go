package concurrency

import (
	"context"
	"fmt"
	"runtime/debug"
)

// Go runs fn in a goroutine and turns a panic into an error instead of letting
// it crash the process. The returned channel delivers exactly one value.
//
// Use it for fire-and-forget work whose failure must be observed; prefer
// errgroup for fan-out with a shared cancellation domain.
func Go(ctx context.Context, name string, fn func() error) <-chan error {
	errCh := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				errCh <- fmt.Errorf("%s: panic: %v\n%s", name, r, debug.Stack())
			}
		}()
		if ctx != nil && ctx.Err() != nil {
			errCh <- ctx.Err()
			return
		}
		errCh <- fn()
	}()
	return errCh
}

// Recover converts a panic in the current goroutine into the named return
// error. Use as `defer Recover("worker", &err)` at the top of a goroutine body.
func Recover(name string, err *error) {
	if r := recover(); r != nil {
		if err != nil {
			*err = fmt.Errorf("%s: panic: %v\n%s", name, r, debug.Stack())
			return
		}
		panic(r)
	}
}
