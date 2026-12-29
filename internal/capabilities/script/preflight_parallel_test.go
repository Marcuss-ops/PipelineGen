package script

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunParallelRunsBranchesConcurrently(t *testing.T) {
	// A barrier proves concurrency deterministically: a serial implementation
	// can never let both branches announce their start before either finishes.
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var completed int32
	wait := func(ctx context.Context) error {
		select {
		case started <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		atomic.AddInt32(&completed, 1)
		return nil
	}
	done := make(chan error, 1)
	go func() {
		done <- runParallel(context.Background(), 5*time.Second, 4, []func(context.Context) error{wait, wait})
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("both branches must start before either completes; execution was serial")
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("runParallel: %v", err)
	}
	if atomic.LoadInt32(&completed) != 2 {
		t.Fatalf("completed = %d, want 2", completed)
	}
}

func TestRunParallelBranchTimeout(t *testing.T) {
	err := runParallel(context.Background(), 20*time.Millisecond, 4, []func(context.Context) error{
		func(ctx context.Context) error {
			select {
			case <-time.After(time.Second):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}
