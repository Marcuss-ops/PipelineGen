package renderinggen

import (
	"context"
	"errors"
	"fmt"

	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

// maxCancelledIdentityRenewals bounds how many cancelled attempts a sealed
// render plan may leave behind before the producer stops renewing its id. Each
// renewal is a new queue row; an unbounded scan would turn a permanent provider
// fault into unbounded queue growth.
const maxCancelledIdentityRenewals = 8

// resolveRenderJobID returns the queue id this process must address for a
// sealed plan whose natural identity is baseID.
//
// A cancelled queue row is a TERMINAL tombstone: the same id is never claimable
// again, so resubmitting it replays a dead job forever. The 2026-12-06 host
// reboot cancelled one localized clip and every retry of its parent job
// addressed that same row (ticket 08). Instead of bumping the overlay compiler
// revision by hand (`overlay-v7`), the producer now derives a deterministic
// successor identity:
//
//	<base>:retry-2, <base>:retry-3, ...
//
// The scan is stateless, so Submit and Settle independently compute the same
// answer from the queue itself: a missing id is the next slot to create; an
// existing non-cancelled id is the attempt already in flight; a cancelled id
// advances to the next slot. That keeps the submit idempotent (two concurrent
// submits target the same slot) and keeps the settle restart-safe.
func resolveRenderJobID(ctx context.Context, client renderqueue.RenderQueueClient, baseID string) (string, error) {
	if client == nil {
		return "", fmt.Errorf("renderinggen identity: queue is not configured")
	}
	if baseID == "" {
		return "", fmt.Errorf("renderinggen identity: empty render job id")
	}
	id := baseID
	for attempt := 2; attempt <= maxCancelledIdentityRenewals+1; attempt++ {
		job, err := client.Get(ctx, id)
		if errors.Is(err, queueclient.ErrNotFound) {
			return id, nil
		}
		if err != nil {
			return "", fmt.Errorf("renderinggen identity: inspect %s: %w", id, err)
		}
		if job.State != renderqueue.RenderQueueStateCancelled {
			return id, nil
		}
		id = fmt.Sprintf("%s:retry-%d", baseID, attempt)
	}
	return "", fmt.Errorf("renderinggen identity: %s has %d cancelled attempts; refusing to create another", baseID, maxCancelledIdentityRenewals)
}
