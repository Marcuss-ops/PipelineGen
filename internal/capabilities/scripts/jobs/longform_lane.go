package jobs

// longform_lane.go — one heavy script.generate at a time.
//
// Three concurrent 90-scene jobs (2026-12-09 v8b/v9c/v10b) saturated Ollama,
// the local GPU and the handoff channel: each video took 20-25 minutes instead
// of 9-12 and one lease expired. The job scheduler only bounds job COUNT
// (jobs.scheduler_max_concurrent), with no notion of cost. This lane bounds the
// weighted workload: a job that cannot get a slot returns a deferral and goes
// back to RETRY_WAIT without holding its lease.

import (
	"sync"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// LongformLane is a process-wide semaphore. max <= 0 disables it.
type LongformLane struct {
	sem chan struct{}

	mu        sync.RWMutex
	onRelease func()
}

func NewLongformLane(max int) *LongformLane {
	if max <= 0 {
		return nil
	}
	return &LongformLane{sem: make(chan struct{}, max)}
}

// SetOnRelease registers a callback fired (non-blocking) whenever a slot is
// released. It wakes a longform job parked on the lane-busy deferral without
// waiting for the retry cadence.
func (l *LongformLane) SetOnRelease(fn func()) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.onRelease = fn
	l.mu.Unlock()
}

// TryAcquire reserves one slot without waiting: waiting while holding a job
// lease is exactly what let the lease expire on v8b.
func (l *LongformLane) TryAcquire() bool {
	if l == nil {
		return true
	}
	select {
	case l.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l *LongformLane) Release() {
	if l == nil {
		return
	}
	select {
	case <-l.sem:
	default:
		return
	}
	l.mu.RLock()
	fn := l.onRelease
	l.mu.RUnlock()
	if fn != nil {
		go fn()
	}
}

// Capacity is the configured lane width (0 when disabled).
func (l *LongformLane) Capacity() int {
	if l == nil {
		return 0
	}
	return cap(l.sem)
}

// IsLongformEnvelope reports whether any item is heavy enough to need the
// lane. The threshold is scenes OR words: a 40-scene 1,500-word job is exactly
// as expensive as a 90-scene one.
func IsLongformEnvelope(env *scriptpkg.GenerationEnvelopeV2, minScenes int) bool {
	if env == nil {
		return false
	}
	if minScenes < 0 {
		minScenes = 0
	}
	for i := range env.Items {
		item := &env.Items[i]
		if len(item.ScriptParams.Segments) >= minScenes && minScenes > 0 {
			return true
		}
		if item.ScriptParams.TargetWords >= 1500 {
			return true
		}
	}
	return false
}

// longformRetryDelay is the scheduler delay after a busy lane. Zero/negative
// keeps the canonical deferral delay.
func longformRetryDelay(seconds int) time.Duration {
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// IsVerbatimEnvelope reports whether EVERY item in the envelope narrates for
// its own authored source_text: the text model is never called, so the job
// does not consume Ollama/GPU text capacity and must not queue behind a
// generative longform run. Verbatim longform jobs still need a bounded lane of
// their own (TTS + render fan-out), so they get the separate verbatimLane.
func IsVerbatimEnvelope(env *scriptpkg.GenerationEnvelopeV2) bool {
	if env == nil || len(env.Items) == 0 {
		return false
	}
	for i := range env.Items {
		item := &env.Items[i]
		if !item.ScriptParams.SourceTextVerbatim {
			return false
		}
	}
	return true
}
