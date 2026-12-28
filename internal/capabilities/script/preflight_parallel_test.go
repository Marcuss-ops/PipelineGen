package script

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunParallelRunsBranchesConcurrently(t *testing.T) {
	start := time.Now()
	var completed int32
	fns := []func(context.Context) error{
		func(context.Context) error {
			time.Sleep(120 * time.Millisecond)
			atomic.AddInt32(&completed, 1)
			return nil
		},
		func(context.Context) error {
			time.Sleep(120 * time.Millisecond)
			atomic.AddInt32(&completed, 1)
			return nil
		},
	}
	if err := runParallel(context.Background(), time.Second, 4, fns); err != nil {
		t.Fatalf("runParallel: %v", err)
	}
	if atomic.LoadInt32(&completed) != 2 {
		t.Fatalf("completed = %d, want 2", completed)
	}
	if elapsed := time.Since(start); elapsed > 210*time.Millisecond {
		t.Fatalf("elapsed = %s, collectors ran serially", elapsed)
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
