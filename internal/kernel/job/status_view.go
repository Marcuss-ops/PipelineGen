package job

import (
	"context"
	"sync"
	"time"
)

// JobStatusView is the lightweight projection returned by
// GET /api/jobs/:id/status. It deliberately excludes payload, result,
// timeline events, steps and run reports: one indexed SELECT on the jobs
// table, no hydration and no JSON unmarshal.
type JobStatusView struct {
	ID            string     `json:"id"`
	Type          string     `json:"type"`
	Status        Status     `json:"status"`
	Progress      int        `json:"progress"`
	Error         string     `json:"error,omitempty"`
	RetryCount    int        `json:"retry_count"`
	MaxRetries    int        `json:"max_retries"`
	DeferredUntil *time.Time `json:"deferred_until,omitempty"`
	Revision      int        `json:"revision"`
	UpdatedAt     time.Time  `json:"updated_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

// StatusReader is the optional read port for the lightweight status
// projection. Brokers that do not implement it keep the historical
// GET /api/jobs/:id semantics.
type StatusReader interface {
	GetStatus(ctx context.Context, id string) (*JobStatusView, error)
}

// changeHub is the in-process wake-up primitive for long-poll waiters
// (GET /api/jobs/:id/status?wait=25s&since_revision=N). It is intentionally
// tiny and lossy: a missed notification is repaired by the next read and the
// handler's bounded fallback tick, so Notify never blocks and never retains a
// waiter after its client disconnects.
type changeHub struct {
	mu      sync.Mutex
	waiters map[string]map[chan struct{}]struct{}
}

var defaultChangeHub = &changeHub{waiters: make(map[string]map[chan struct{}]struct{})}

// NotifyJobChanged wakes every long-poll waiter on jobID. Non-blocking.
func NotifyJobChanged(jobID string) {
	if jobID == "" {
		return
	}
	h := defaultChangeHub
	h.mu.Lock()
	for ch := range h.waiters[jobID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	h.mu.Unlock()
}

// SubscribeJobChanges registers a waiter for jobID. Call cancel when the
// request ends to release the waiter.
func SubscribeJobChanges(jobID string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	if jobID == "" {
		return ch, func() {}
	}
	h := defaultChangeHub
	h.mu.Lock()
	set := h.waiters[jobID]
	if set == nil {
		set = make(map[chan struct{}]struct{})
		h.waiters[jobID] = set
	}
	set[ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if s := h.waiters[jobID]; s != nil {
				delete(s, ch)
				if len(s) == 0 {
					delete(h.waiters, jobID)
				}
			}
			h.mu.Unlock()
		})
	}
	return ch, cancel
}
