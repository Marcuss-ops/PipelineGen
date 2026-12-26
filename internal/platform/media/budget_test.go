package media

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

func TestMediaBudgetBoundsConcurrentProcesses(t *testing.T) {
	budget := NewMediaBudget(2)
	if budget.Capacity() != 2 {
		t.Fatalf("capacity = %d", budget.Capacity())
	}
	releaseA, err := budget.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	releaseB, err := budget.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := budget.Inflight(); got != 2 {
		t.Fatalf("inflight = %d, want 2", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := budget.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued acquire error = %v, want context.Canceled", err)
	}
	releaseA()
	releaseA() // idempotent: a double release must not free another job's slot
	if budget.Inflight() != 1 {
		t.Fatalf("inflight after double release = %d", budget.Inflight())
	}
	releaseB()
	if budget.Inflight() != 0 {
		t.Fatalf("inflight after release = %d", budget.Inflight())
	}
}

func TestCPUSlotsDerivesFromHostAndEncoderWidth(t *testing.T) {
	t.Setenv(EnvBudgetMode, "shared")
	t.Setenv(EnvCPUBudgetPercent, "50")
	want := (runtime.NumCPU() * 50 / 100) / 4
	if want < 1 {
		want = 1
	}
	if got := CPUSlots(4); got != want {
		t.Fatalf("CPUSlots(4) = %d, want %d", got, want)
	}
	t.Setenv(EnvBudgetMode, "legacy")
	if got := CPUSlots(4); got != maxCPUSlots {
		t.Fatalf("legacy CPUSlots = %d, want %d", got, maxCPUSlots)
	}
}
