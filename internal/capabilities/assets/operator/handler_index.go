// Package operator — handler_index.go (RESOURCE: INDEX-HEALTH, July 2026
// split by resource).
//
// Split rationale (resource/handler), see handler.go header.
//
// This file owns the INDEX-HEALTH resource (single dashboard endpoint).
// 1 route:
//
//   - GET /index-health → handleIndexHealth
//
// registers via the private registerIndexRoutes method, called from
// handler.go::RegisterRoutes.
//
// kept standalone (not folded into handler_summary.go) so future
// index-health diagnostics (pgvector / outbox / embedding coverage) can
// grow into a sibling helper without bloating the summary resource.
package operator

import (
	"net/http"
	"time"

	apiutil "github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
	"github.com/gin-gonic/gin"
)

// registerIndexRoutes mounts the index-health endpoint on the shared
// /api/assets/operator/* prefix. The path "/index-health" is RELATIVE
// to the parent router group.
func (h *Handler) registerIndexRoutes(rg *gin.RouterGroup) {
	rg.GET("/index-health", h.handleIndexHealth)
}

// handleIndexHealth returns the REAL catalog counts from the PostgreSQL
// inventory reader, not the retired SQLite store (ticket 23). The response
// always names its backend and measurement time so an operator can tell
// "empty catalog" from "unmeasured backend".
func (h *Handler) handleIndexHealth(c *gin.Context) {
	if h.readModel == nil {
		apiutil.Error(c, http.StatusServiceUnavailable, "index health: PostgreSQL inventory reader not wired")
		return
	}
	facets, err := h.readModel.Facets(c.Request.Context())
	if err != nil {
		apiutil.Error(c, http.StatusServiceUnavailable, "index health: "+err.Error())
		return
	}
	byState := make(map[string]int64, len(facets.IndexStates))
	var total int64
	for _, group := range facets.IndexStates {
		byState[group.Code] = group.Count
		total += group.Count
	}
	apiutil.OK(c, gin.H{
		"ok":          true,
		"backend":     "postgres",
		"catalog":     gin.H{"total": total, "by_index_state": byState},
		"index":       gin.H{"ok": true, "degraded": false},
		"degraded":    false,
		"measured_at": time.Now().UTC().Format(time.RFC3339),
	})
}
