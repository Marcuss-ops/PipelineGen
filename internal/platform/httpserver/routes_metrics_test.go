package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// buildMetricsEngine mounts only the metrics route on a fresh engine so the
// auth posture is tested in isolation.
func buildMetricsEngine(t *testing.T, ginMode string, loopbackOnly bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := &Router{cfg: &RouterConfig{ServerGinMode: ginMode, ServerLoopbackOnly: loopbackOnly}}
	router.registerMetricsRoute(engine, zap.NewNop())
	return engine
}

func getMetrics(engine *gin.Engine, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

// TestMetricsRouteRequiresTheConfiguredToken pins the fail-closed posture with a
// token set: no header, a wrong token and a prefix of the right token are all
// 401, and only the exact bearer opens the endpoint. Before 2026-09-22 a remote
// master served /metrics with no Authorization header at all.
func TestMetricsRouteRequiresTheConfiguredToken(t *testing.T) {
	t.Setenv("METRICS_AUTH_TOKEN", "metrics-test-token")
	engine := buildMetricsEngine(t, "", true)

	if code := getMetrics(engine, "").Code; code != http.StatusUnauthorized {
		t.Fatalf("no header: status %d, want 401", code)
	}
	if code := getMetrics(engine, "Bearer wrong").Code; code != http.StatusUnauthorized {
		t.Fatalf("wrong token: status %d, want 401", code)
	}
	if code := getMetrics(engine, "Bearer metrics-test").Code; code != http.StatusUnauthorized {
		t.Fatalf("token prefix: status %d, want 401", code)
	}
	if code := getMetrics(engine, "Bearer metrics-test-token").Code; code != http.StatusOK {
		t.Fatalf("exact token: status %d, want 200", code)
	}
}

// TestMetricsRouteIsNotMountedOnAPublicBind pins the second fail-closed rule: a
// listener that is not loopback-only and has no token must not serve the
// surface at all (404), not serve it behind a weaker check.
func TestMetricsRouteIsNotMountedOnAPublicBind(t *testing.T) {
	t.Setenv("METRICS_AUTH_TOKEN", "")
	engine := buildMetricsEngine(t, gin.ReleaseMode, false)
	if code := getMetrics(engine, "").Code; code != http.StatusNotFound {
		t.Fatalf("public bind without token: status %d, want 404 (not mounted)", code)
	}
}

// TestRenderCacheOutcomeIsScrapable pins ticket 05: the cache ratio must be
// visible on /metrics, not only in logs. The producer is observed through the
// real endpoint so a collector that was never registered cannot pass.
func TestRenderCacheOutcomeIsScrapable(t *testing.T) {
	t.Setenv("METRICS_AUTH_TOKEN", "scrape-test-token")
	observability.OverlayRenderCacheRequestsTotal.WithLabelValues("hit").Inc()

	rec := getMetrics(buildMetricsEngine(t, "", true), "Bearer scrape-test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `overlay_render_cache_requests_total{outcome="hit"}`) {
		t.Fatalf("render cache counter missing from the scrape:\n%s", body)
	}
}
