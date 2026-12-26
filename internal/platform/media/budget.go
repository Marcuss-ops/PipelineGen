// Package media owns the shared media-process admission budget (PA §2,
// 2026-12-26). Before this file, every launcher had its own bound: the Rust
// executor had 2-4 slots, ffprobe had its own semaphore, and the extraction
// fan-out used the payload's concurrency. Multiplied together they requested
// up to 80 threads on 24 cores.
//
// MediaBudget is deliberately process-wide and shared through composition
// roots. It is not a GPU budget and it does not replace ffprobe's dedicated
// semaphore (TP-15): probe misses are short, bursty and separately gated.
package media

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"
)

const (
	// EnvCPUBudgetPercent is the share of hardware threads all media encoders
	// and cutters may use together. Legacy keeps the old per-launcher bounds.
	EnvCPUBudgetPercent = "VELOX_MEDIA_CPU_BUDGET_PERCENT"
	// EnvBudgetMode=legacy restores the pre-2026-12-26 behaviour without a
	// rebuild; any other value (including empty) selects the shared budget.
	EnvBudgetMode           = "VELOX_MEDIA_BUDGET_MODE"
	defaultCPUBudgetPercent = 80
	maxCPUSlots             = 16
)

var (
	sharedOnce sync.Once
	shared     *MediaBudget
)

// MediaBudget bounds concurrently running media processes that encode, cut
// or filter video. Acquire is context-aware so a queued job can be cancelled.
type MediaBudget struct {
	slots chan struct{}
}

// Shared returns the process-wide budget. Tests that need a specific capacity
// should construct their own with NewMediaBudget instead.
func Shared() *MediaBudget {
	sharedOnce.Do(func() {
		shared = NewMediaBudget(CPUSlots(0))
	})
	return shared
}

// NewMediaBudget creates an independent budget (tests, bounded benchmarks).
// Capacity <= 0 means one slot: a media process must never run unbounded.
func NewMediaBudget(capacity int) *MediaBudget {
	if capacity < 1 {
		capacity = 1
	}
	if capacity > maxCPUSlots {
		capacity = maxCPUSlots
	}
	return &MediaBudget{slots: make(chan struct{}, capacity)}
}

// CPUSlots derives the shared capacity from the host and encoder width.
// encoderThreads=0 asks FFmpeg for its heuristic, so we assume 4 threads per
// process for budgeting; that is the pinned production value (config.yaml).
func CPUSlots(encoderThreads int) int {
	if EncodingMode() == "legacy" {
		return maxCPUSlots
	}
	if encoderThreads < 1 {
		encoderThreads = 4
	}
	percent := defaultCPUBudgetPercent
	if raw := os.Getenv(EnvCPUBudgetPercent); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
			percent = parsed
		}
	}
	threads := runtime.NumCPU() * percent / 100
	if threads < encoderThreads {
		threads = encoderThreads
	}
	slots := threads / encoderThreads
	if slots < 1 {
		slots = 1
	}
	if slots > maxCPUSlots {
		slots = maxCPUSlots
	}
	return slots
}

// EncodingMode is the explicit rollback switch. "legacy" disables the shared
// admission (callers keep their historical bounds); any other value is the
// shared budget.
func EncodingMode() string {
	if mode := os.Getenv(EnvBudgetMode); mode == "legacy" {
		return "legacy"
	}
	return "shared"
}

// Capacity is the number of concurrent encode/cut processes allowed.
func (b *MediaBudget) Capacity() int {
	if b == nil {
		return 0
	}
	return cap(b.slots)
}

// Inflight is the current number of held slots. It is safe to read from
// metrics collectors while jobs run.
func (b *MediaBudget) Inflight() int {
	if b == nil {
		return 0
	}
	return len(b.slots)
}

// Acquire reserves one slot until the returned release function is called.
// Cancellation while queued returns an error and consumes no slot.
func (b *MediaBudget) Acquire(ctx context.Context) (func(), error) {
	if b == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	started := time.Now()
	// A cancelled caller must never consume a slot: select would otherwise
	// pick the ready send case at random when capacity is available.
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("media budget: %w", err)
	}
	select {
	case b.slots <- struct{}{}:
		observeBudgetWait(started)
	case <-ctx.Done():
		return nil, fmt.Errorf("media budget: %w", ctx.Err())
	}
	var released bool
	return func() {
		if released {
			return
		}
		released = true
		<-b.slots
	}, nil
}
