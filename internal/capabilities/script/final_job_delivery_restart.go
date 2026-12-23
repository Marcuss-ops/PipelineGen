package script

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

// FinalJobDeliveryRestartResult is the operator-facing projection of a
// delivery-only restart: the artifact identity (SHA-256) and the Drive file
// produced by the existing final job. It deliberately carries no render facts:
// a restart never re-renders and therefore cannot change them.
type FinalJobDeliveryRestartResult struct {
	JobID          string `json:"job_id"`
	Status         string `json:"status,omitempty"`
	DeliveryStatus string `json:"delivery_status,omitempty"`
	DriveFileID    string `json:"drive_file_id,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
	ArtifactURL    string `json:"artifact_url,omitempty"`
}

// FinalJobDeliveryRestarter re-attaches an EXISTING terminal final job to
// finish a blocked delivery. It is a function port because the adapter that
// owns the Master client is built by the generation wiring while the HTTP
// handler is built by the flow wiring (same seam as finalJobCapabilityProbe).
type FinalJobDeliveryRestarter func(ctx context.Context, jobID, expectedSHA string) (FinalJobDeliveryRestartResult, error)

var finalJobDeliveryRestarter atomic.Pointer[FinalJobDeliveryRestarter]

// SetFinalJobDeliveryRestarter installs the delivery-restart port. A nil
// function clears it (tests and deployments without a remote handoff).
func SetFinalJobDeliveryRestarter(restarter FinalJobDeliveryRestarter) {
	if restarter == nil {
		finalJobDeliveryRestarter.Store(nil)
		return
	}
	finalJobDeliveryRestarter.Store(&restarter)
}

var sha256HexRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

const finalJobDeliveryRestartBodyLimit = 8 << 10

type finalJobDeliveryRestartRequest struct {
	ExpectedSHA256 string `json:"expected_sha256"`
}

// FinalJobDeliveryRestartRoute mounts POST /script/final-jobs/:id/delivery/restart.
// It is the operator surface for TP-05: a BLOCKED_AUTH delivery is resumed by
// artifact identity, never by paying for a second render.
func (h *ScriptFlowHandler) FinalJobDeliveryRestartRoute(r *gin.RouterGroup) {
	r.POST("/final-jobs/:id/delivery/restart", h.FinalJobDeliveryRestart)
}

func (h *ScriptFlowHandler) FinalJobDeliveryRestart(c *gin.Context) {
	restarter := finalJobDeliveryRestarter.Load()
	if restarter == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"ok":    false,
			"error": gin.H{"code": "DELIVERY_RESTART_UNAVAILABLE", "message": "remote final-job delivery restart is not wired in this process"},
		})
		return
	}
	jobID := strings.TrimSpace(c.Param("id"))
	if jobID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":    false,
			"error": gin.H{"code": "DELIVERY_RESTART_INVALID", "message": "job id is required"},
		})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, finalJobDeliveryRestartBodyLimit)
	var req finalJobDeliveryRestartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"ok":    false,
			"error": gin.H{"code": "DELIVERY_RESTART_INVALID", "message": "body must be {\"expected_sha256\":\"<64 hex>\"}"},
		})
		return
	}
	sha := strings.ToLower(strings.TrimSpace(req.ExpectedSHA256))
	if !sha256HexRe.MatchString(sha) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"ok":    false,
			"error": gin.H{"code": "DELIVERY_RESTART_INVALID_SHA", "message": "expected_sha256 must be a 64-character lowercase hex SHA-256"},
		})
		return
	}
	result, err := (*restarter)(c.Request.Context(), jobID, sha)
	if err != nil {
		status := http.StatusBadGateway
		code := "DELIVERY_RESTART_FAILED"
		message := err.Error()
		lower := strings.ToLower(message)
		switch {
		case strings.Contains(lower, "does not match expected"):
			status = http.StatusConflict
			code = "DELIVERY_RESTART_SHA_MISMATCH"
		case strings.Contains(lower, "requires a job id and an expected"):
			status = http.StatusUnprocessableEntity
			code = "DELIVERY_RESTART_INVALID"
		case strings.Contains(lower, "blocked_auth"):
			status = http.StatusConflict
			code = "BLOCKED_AUTH"
		}
		c.JSON(status, gin.H{"ok": false, "error": gin.H{"code": code, "message": message}})
		return
	}
	// The receipt must echo the verified artifact identity: the caller never
	// gets a green answer for a different SHA than the one it asked to publish.
	if result.SHA256 != "" && !strings.EqualFold(result.SHA256, sha) {
		c.JSON(http.StatusConflict, gin.H{
			"ok":    false,
			"error": gin.H{"code": "DELIVERY_RESTART_SHA_MISMATCH", "message": "delivery receipt SHA does not match expected_sha256"},
		})
		return
	}
	if result.JobID == "" {
		result.JobID = jobID
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "result": result})
}
