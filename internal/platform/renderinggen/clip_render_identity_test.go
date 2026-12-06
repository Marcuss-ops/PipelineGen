package renderinggen

import (
	"context"
	"errors"
	"strings"
	"testing"

	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

type identityQueue struct {
	jobs map[string]string // id -> state
}

func (q *identityQueue) Submit(context.Context, renderqueue.RenderQueueJob) error { return nil }

func (q *identityQueue) Get(_ context.Context, id string) (renderqueue.RenderQueueJob, error) {
	state, ok := q.jobs[id]
	if !ok {
		return renderqueue.RenderQueueJob{}, queueclient.ErrNotFound
	}
	return renderqueue.RenderQueueJob{ID: id, State: state}, nil
}

// Ticket 08: a cancelled row is a tombstone, so the producer must address a
// deterministic successor instead of replaying the dead id.
func TestResolveRenderJobIDRenewsCancelledIdentity(t *testing.T) {
	ctx := context.Background()
	base := "yt_pR91fQFxIy8_2108_2161_v1:it:overlay-v6:341ebf212bd26031"

	// Nothing in the queue: address the natural id.
	got, err := resolveRenderJobID(ctx, &identityQueue{jobs: map[string]string{}}, base)
	if err != nil || got != base {
		t.Fatalf("fresh queue: got %q, %v", got, err)
	}

	// The 2026-12-06 tombstone: the first slot after it is retry-2.
	q := &identityQueue{jobs: map[string]string{base: renderqueue.RenderQueueStateCancelled}}
	got, err = resolveRenderJobID(ctx, q, base)
	if err != nil {
		t.Fatal(err)
	}
	if want := base + ":retry-2"; got != want {
		t.Fatalf("cancelled base resolved to %q, want %q", got, want)
	}

	// The successor already exists and is live: reuse it, do not create a third.
	q.jobs[base+":retry-2"] = renderqueue.RenderQueueStateRunning
	got, err = resolveRenderJobID(ctx, q, base)
	if err != nil || got != base+":retry-2" {
		t.Fatalf("live successor: got %q, %v", got, err)
	}

	// A second reboot cancelled retry-2 too: advance to retry-3.
	q.jobs[base+":retry-2"] = renderqueue.RenderQueueStateCancelled
	got, err = resolveRenderJobID(ctx, q, base)
	if err != nil || got != base+":retry-3" {
		t.Fatalf("second tombstone: got %q, %v", got, err)
	}
}

func TestResolveRenderJobIDStopsAfterBoundedRenewals(t *testing.T) {
	base := "clip:it:overlay-v7:abc"
	q := &identityQueue{jobs: map[string]string{base: renderqueue.RenderQueueStateCancelled}}
	for attempt := 2; attempt <= maxCancelledIdentityRenewals+1; attempt++ {
		q.jobs[base+":retry-"+itoa(attempt)] = renderqueue.RenderQueueStateCancelled
	}
	_, err := resolveRenderJobID(context.Background(), q, base)
	if err == nil || !strings.Contains(err.Error(), "refusing to create another") {
		t.Fatalf("an unbounded run of cancellations must fail closed, got %v", err)
	}
}

func TestResolveRenderJobIDPropagatesReadFailure(t *testing.T) {
	_, err := resolveRenderJobID(context.Background(), failingGetQueue{}, "base")
	if err == nil || errors.Is(err, queueclient.ErrNotFound) {
		t.Fatalf("a transport fault must surface, got %v", err)
	}
}

type failingGetQueue struct{}

func (failingGetQueue) Submit(context.Context, renderqueue.RenderQueueJob) error { return nil }
func (failingGetQueue) Get(context.Context, string) (renderqueue.RenderQueueJob, error) {
	return renderqueue.RenderQueueJob{}, errors.New("queue unavailable")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
