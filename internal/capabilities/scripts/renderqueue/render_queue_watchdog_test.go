package renderqueue

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	"github.com/stretchr/testify/require"
)

// stalledQueueClient reports a render that has STARTED but never advances: the
// shape the watchdog exists for. It exposes no waiter capability, so the wait
// samples it through Get exactly like an older deployment.
type stalledQueueClient struct {
	startedAt time.Time
}

type parentCancellationQueueClient struct {
	cancelled atomic.Bool
}

func (*parentCancellationQueueClient) Submit(context.Context, RenderQueueJob) error { return nil }
func (*parentCancellationQueueClient) Get(context.Context, string) (RenderQueueJob, error) {
	return RenderQueueJob{ID: "overlay-child", State: "running", StartedAt: time.Now()}, nil
}
func (c *parentCancellationQueueClient) Cancel(context.Context, string) error {
	c.cancelled.Store(true)
	return nil
}

func TestParentCancellationCancelsOverlayChild(t *testing.T) {
	client := &parentCancellationQueueClient{}
	enqueuer := &QueueRenderEnqueuer{client: client, pollInterval: time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	_, _, err := enqueuer.waitForCompletion(ctx, "overlay-child")
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, client.cancelled.Load(), "parent cancellation must terminate the queue child")
}

func (c *stalledQueueClient) Submit(context.Context, RenderQueueJob) error { return nil }

func (c *stalledQueueClient) Get(context.Context, string) (RenderQueueJob, error) {
	return RenderQueueJob{
		ID:        "overlay-job",
		State:     "running",
		StartedAt: c.startedAt,
		Progress:  nil,
	}, nil
}

// TestOverlayCompletionWaitAbortsAStalledRender certifies WST-05: the overlay
// completion wait carries the 180 s progress watchdog. Before this, the path
// used the unwatched long poll, which is how one item parked a worker lane for
// 1.264 s with no stall deadline.
func TestOverlayCompletionWaitAbortsAStalledRender(t *testing.T) {
	enqueuer := &QueueRenderEnqueuer{
		client:       &stalledQueueClient{startedAt: time.Now().Add(-time.Hour)},
		pollInterval: 5 * time.Millisecond,
		stallAfter:   40 * time.Millisecond,
	}
	started := time.Now()
	_, _, err := enqueuer.waitForCompletion(context.Background(), "overlay-job")
	require.Error(t, err)
	require.True(t, errors.Is(err, renderqueue.ErrRenderQueueStalled), "the wait must report the typed stall, got: %v", err)
	require.Less(t, time.Since(started), 2*time.Second, "a stalled render must not park the lane")
}

// TestOverlayCompletionWaitDefaultWatchdog pins the production default: without
// an explicit override the wait resolves to the certified 180 s window, so a
// slow-but-advancing render is never cancelled early.
func TestOverlayCompletionWaitDefaultWatchdog(t *testing.T) {
	enqueuer := &QueueRenderEnqueuer{}
	require.Equal(t, renderqueue.DefaultRenderStallAfter, enqueuer.renderStallAfter())
	require.Equal(t, renderqueue.DefaultRenderStallAfter, (&QueueRenderEnqueuer{stallAfter: -time.Second}).renderStallAfter())
}
