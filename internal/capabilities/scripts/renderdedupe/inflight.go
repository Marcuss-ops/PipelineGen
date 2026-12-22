package renderdedupe

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// In-flight deduplication: a second equivalent request waits for the render
// already executing instead of occupying another GPU lane (VS-03). This is
// process-local on purpose; cross-process reuse is the persistent cache's job.
var (
	ErrInflightOwnerFailed = errors.New("inflight render owner failed")
	ErrInflightTimeout     = errors.New("inflight render wait timeout")
)

// Artifact is the certified result an owner publishes to all waiters.
type Artifact struct {
	SHA256     string
	Path       string
	DurationMS int64
}

type inflightEntry struct {
	done   chan struct{}
	once   sync.Once
	result Artifact
	err    error
	refs   int
}

// Handle is one participant in an in-flight render.
type Handle struct {
	registry *Registry
	key      string
	entry    *inflightEntry
	owner    bool
	closed   bool
	mu       sync.Mutex
}

// Registry maps a VariantKey hash to the render currently producing it.
type Registry struct {
	mu      sync.Mutex
	entries map[string]*inflightEntry
}

func NewRegistry() *Registry { return &Registry{entries: make(map[string]*inflightEntry)} }

// Acquire registers a participant. owner=true means the caller must render
// and later call Publish + Close. owner=false means the caller must Wait.
func (r *Registry) Acquire(ctx context.Context, key string) (*Handle, bool, error) {
	if r == nil {
		return nil, false, fmt.Errorf("inflight registry is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.entries[key]; ok {
		e.refs++
		return &Handle{registry: r, key: key, entry: e}, false, nil
	}
	e := &inflightEntry{done: make(chan struct{}), refs: 1}
	r.entries[key] = e
	return &Handle{registry: r, key: key, entry: e, owner: true}, true, nil
}

// Wait blocks until the owner publishes or the caller's context expires.
// Cancelling a waiter never cancels the owner's render.
func (h *Handle) Wait(ctx context.Context) (Artifact, error) {
	if h == nil || h.owner {
		return Artifact{}, fmt.Errorf("only a non-owner may wait")
	}
	select {
	case <-h.entry.done:
		if h.entry.err != nil {
			return Artifact{}, fmt.Errorf("%w: %v", ErrInflightOwnerFailed, h.entry.err)
		}
		return h.entry.result, nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Artifact{}, fmt.Errorf("%w: %s", ErrInflightTimeout, h.key)
		}
		return Artifact{}, ctx.Err()
	}
}

// Publish certifies the artifact for every waiter. A failed owner publishes
// the error instead; waiters never launch a fallback render on their own.
func (h *Handle) Publish(a Artifact, err error) {
	if h == nil || !h.owner {
		return
	}
	h.entry.once.Do(func() {
		h.entry.result, h.entry.err = a, err
		close(h.entry.done)
	})
}

// Close releases this participant. The owner's Close removes the entry so a
// later request becomes a fresh MISS (persistent cache is consulted first).
func (h *Handle) Close() {
	if h == nil || h.closed {
		return
	}
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	r := h.registry
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	h.entry.refs--
	if h.entry.refs <= 0 {
		delete(r.entries, h.key)
	}
}
