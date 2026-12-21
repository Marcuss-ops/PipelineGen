package jobs

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
)

// idempotencyLookupService is the narrow lookup port the SG-46 handlers
// resolve against the wired service by type assertion (the same pattern
// as statusReader): a service without it fails closed with 503 instead
// of degrading to a scan.
type idempotencyLookupService interface {
	FindByIdempotencyKey(ctx context.Context, idempotencyKey string) (*job.Job, error)
	FindByCorrelationID(ctx context.Context, correlationID string) (*job.Job, error)
}

// GetByIdempotencyKey serves GET /api/jobs/by-idempotency-key/:key
// (SG-46): a producer reconciles a lost submit response by its stable
// idempotency key BEFORE any retry submits again. Unknown keys answer a
// JSON 404 job not found — never a route-missing page.
func (h *JobsHandler) GetByIdempotencyKey(c *gin.Context) {
	h.lookupJob(c, strings.TrimSpace(c.Param("key")), true)
}

// GetByCorrelationID serves GET /api/jobs/by-correlation/:correlation_id
// (SG-46), the correlation twin of GetByIdempotencyKey.
func (h *JobsHandler) GetByCorrelationID(c *gin.Context) {
	h.lookupJob(c, strings.TrimSpace(c.Param("correlation_id")), false)
}

func (h *JobsHandler) lookupJob(c *gin.Context, key string, byIdempotency bool) {
	if key == "" {
		apiutil.Error(c, http.StatusBadRequest, "lookup key is required")
		return
	}
	finder, ok := h.service.(idempotencyLookupService)
	if !ok {
		apiutil.Error(c, http.StatusServiceUnavailable, "job lookup by idempotency key is not configured on this service")
		return
	}
	ctx := c.Request.Context()
	var (
		j   *job.Job
		err error
	)
	if byIdempotency {
		j, err = finder.FindByIdempotencyKey(ctx, key)
	} else {
		j, err = finder.FindByCorrelationID(ctx, key)
	}
	if err != nil {
		apiutil.InternalError(c, err)
		return
	}
	if j == nil {
		apiutil.NotFound(c, "job not found")
		return
	}
	// Compact receipt only: scalar job fields plus the canonical polling
	// URLs. Payload/result/events stay on /full so a longform lookup under
	// load never drags the whole history through the wire (SG-46 step 2).
	c.Header("Cache-Control", "no-store")
	apiutil.OK(c, gin.H{
		"id":             j.ID,
		"type":           j.Type,
		"status":         j.Status,
		"progress":       j.Progress,
		"error":          j.Error,
		"retry_count":    j.RetryCount,
		"max_retries":    j.MaxRetries,
		"revision":       j.Revision,
		"correlation_id": j.CorrelationID,
		"project":        j.Project,
		"created_at":     j.CreatedAt,
		"updated_at":     j.UpdatedAt,
		"started_at":     j.StartedAt,
		"completed_at":   j.CompletedAt,
		"status_url":     "/api/jobs/" + j.ID + "/status",
		"full_url":       "/api/jobs/" + j.ID + "/full",
	})
}
