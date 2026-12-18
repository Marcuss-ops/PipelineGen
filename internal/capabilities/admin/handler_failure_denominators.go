package admin

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const maxFailureDenominatorAPILimit = 100000

// FailureDenominatorReader is the read-only report port used by the admin API.
type FailureDenominatorReader interface {
	FailureDenominators(ctx context.Context, jobType string, since, until time.Time, limit int) (observability.FailureDenominatorReport, error)
}

// FailureDenominatorsHandler serves the authenticated, bounded failure report.
type FailureDenominatorsHandler struct {
	reader FailureDenominatorReader
	log    *zap.Logger
}

func NewFailureDenominatorsHandler(reader FailureDenominatorReader, log *zap.Logger) *FailureDenominatorsHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &FailureDenominatorsHandler{reader: reader, log: log}
}

// RegisterRoutes mounts GET /performance/failure-denominators.
// The caller must attach the admin-token middleware to the route group.
func (h *FailureDenominatorsHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/failure-denominators", h.Get)
}

func (h *FailureDenominatorsHandler) Get(c *gin.Context) {
	if h == nil || h.reader == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "error": "failure denominator reader is not wired"})
		return
	}
	limitRaw := strings.TrimSpace(c.Query("limit"))
	if limitRaw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "limit is required and must be between 1 and 100000"})
		return
	}
	limit, err := strconv.Atoi(limitRaw)
	if err != nil || limit < 1 || limit > maxFailureDenominatorAPILimit {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "limit must be between 1 and 100000"})
		return
	}
	parseTime := func(name string) (time.Time, bool) {
		raw := strings.TrimSpace(c.Query(name))
		if raw == "" {
			return time.Time{}, true
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": name + " must be RFC3339"})
			return time.Time{}, false
		}
		return parsed.UTC(), true
	}
	since, ok := parseTime("since")
	if !ok {
		return
	}
	until, ok := parseTime("until")
	if !ok {
		return
	}
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "until must be greater than or equal to since"})
		return
	}
	report, err := h.reader.FailureDenominators(c.Request.Context(), strings.TrimSpace(c.Query("job_type")), since, until, limit)
	if err != nil {
		h.log.Error("failure denominator report failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": "failure denominator report failed"})
		return
	}
	c.JSON(http.StatusOK, report)
}
