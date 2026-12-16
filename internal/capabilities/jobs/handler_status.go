package jobs

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
)

// statusReader resolves the optional lightweight status projection. When the
// wired service does not expose it (legacy/test fakes), GetStatus falls back
// to the full Get so existing callers keep working.
func (h *JobsHandler) statusReader() job.StatusReader {
	if reader, ok := h.service.(job.StatusReader); ok {
		return reader
	}
	return serviceStatusReader{svc: h.service}
}

type serviceStatusReader struct {
	svc job.Service
}

func (r serviceStatusReader) GetStatus(ctx context.Context, id string) (*job.JobStatusView, error) {
	j, err := r.svc.Get(ctx, id)
	if err != nil || j == nil {
		return nil, err
	}
	return &job.JobStatusView{
		ID:            j.ID,
		Type:          j.Type,
		Status:        j.Status,
		Progress:      j.Progress,
		Error:         j.Error,
		RetryCount:    j.RetryCount,
		MaxRetries:    j.MaxRetries,
		DeferredUntil: j.DeferredUntil,
		Revision:      j.Revision,
		UpdatedAt:     j.UpdatedAt,
		StartedAt:     j.StartedAt,
		CompletedAt:   j.CompletedAt,
	}, nil
}

// maxStatusWait bounds a single long-poll request. The server HTTP write
// timeout must stay above this value (see ticket 05 risk notes).
const maxStatusWait = 30 * time.Second

// statusWaitTick is the safety re-read interval while a long-poll waits. The
// change hub normally wakes the waiter instantly; the tick covers any write
// path that does not broadcast yet.
const statusWaitTick = 1 * time.Second

// GetStatus serves GET /api/jobs/:id/status (ticket 05, 2026-12-16).
//
// The response is a small JSON projection of the jobs row without payload,
// result, events or steps. With `?wait=25s&since_revision=N` the handler
// waits (bounded to 30s) until the job revision advances or the job reaches a
// terminal state, then returns the fresh projection (304 Not Modified on
// timeout when the revision is unchanged).
func (h *JobsHandler) GetStatus(c *gin.Context) {
	id := c.Param("id")
	ctx := c.Request.Context()
	wait := parseStatusWait(c.Query("wait"))
	sinceRevision, hasSince := parseSinceRevision(c.Query("since_revision"))
	reader := h.statusReader()

	// Subscribe before the first read so a transition racing the read cannot
	// be lost. The bounded fallback tick repairs any missed notification.
	notifyCh, cancel := job.SubscribeJobChanges(id)
	defer cancel()

	view, err := reader.GetStatus(ctx, id)
	if err != nil {
		h.log.Error("failed to get job status", zap.String("job_id", id), zap.Error(err))
		apiutil.InternalError(c, err)
		return
	}
	if view == nil {
		apiutil.NotFound(c, "job not found")
		return
	}

	c.Header("Cache-Control", "no-store")
	if wait <= 0 || view.Status.IsTerminal() || (hasSince && view.Revision > sinceRevision) {
		c.Header("ETag", statusETag(view.Revision))
		apiutil.OK(c, view)
		return
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()
	tick := time.NewTicker(statusWaitTick)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-notifyCh:
		case <-tick.C:
		case <-timer.C:
			// Return 200 with the unchanged view (not 304): pollers always
			// parse a JSON body, and an empty 304 body would reset their
			// since_revision cursor.
			c.Header("ETag", statusETag(view.Revision))
			apiutil.OK(c, view)
			return
		}
		next, err := reader.GetStatus(ctx, id)
		if err != nil {
			h.log.Error("failed to get job status during wait", zap.String("job_id", id), zap.Error(err))
			apiutil.InternalError(c, err)
			return
		}
		if next == nil {
			apiutil.NotFound(c, "job not found")
			return
		}
		view = next
		if view.Status.IsTerminal() || (hasSince && view.Revision > sinceRevision) {
			c.Header("ETag", statusETag(view.Revision))
			apiutil.OK(c, view)
			return
		}
	}
}

func statusETag(revision int) string {
	return fmt.Sprintf("\"rev-%d\"", revision)
}

// parseStatusWait accepts Go durations ("25s", "500ms") or plain seconds
// ("25"). It returns 0 for an absent or unparsable value and clamps to
// 1s..maxStatusWait.
func parseStatusWait(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		raw = fmt.Sprintf("%ds", seconds)
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0
	}
	if d <= 0 {
		return 0
	}
	if d < time.Second {
		return time.Second
	}
	if d > maxStatusWait {
		return maxStatusWait
	}
	return d
}

func parseSinceRevision(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
