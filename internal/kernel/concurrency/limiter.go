package concurrency

import "context"

// Limiter is a counted semaphore for bounding concurrent work. It replaces the
// package-level `var x = make(chan struct{}, n)` pattern: callers either inject
// a shared instance (production, per-process budget) or build a private one
// (tests), without hidden package state.
type Limiter struct {
	slots chan struct{}
	max   int
}

// NewLimiter returns a Limiter admitting at most max concurrent holders.
func NewLimiter(max int) *Limiter {
	if max < 1 {
		max = 1
	}
	return &Limiter{slots: make(chan struct{}, max), max: max}
}

// Acquire waits for a permit or for ctx cancellation. The returned release
// function is safe to call more than once; only the first call frees a slot.
func (l *Limiter) Acquire(ctx context.Context) (func(), error) {
	if l == nil {
		return func() {}, nil
	}
	select {
	case l.slots <- struct{}{}:
		released := false
		return func() {
			if released {
				return
			}
			released = true
			<-l.slots
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// InFlight is the number of held permits, for /metrics.
func (l *Limiter) InFlight() int {
	if l == nil {
		return 0
	}
	return len(l.slots)
}

// Cap is the maximum number of concurrent holders.
func (l *Limiter) Cap() int {
	if l == nil {
		return 0
	}
	return l.max
}
