package admin

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/gin-gonic/gin"
)

type failureDenominatorReaderFunc func(context.Context, string, time.Time, time.Time, int) (observability.FailureDenominatorReport, error)

func (f failureDenominatorReaderFunc) FailureDenominators(ctx context.Context, jobType string, since, until time.Time, limit int) (observability.FailureDenominatorReport, error) {
	return f(ctx, jobType, since, until, limit)
}

func TestFailureDenominatorsHandlerBoundsAndParsesQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{name: "missing limit", query: "", wantStatus: 400},
		{name: "out of range", query: "limit=100001", wantStatus: 400},
		{name: "invalid timestamp", query: "limit=10&since=yesterday", wantStatus: 400},
		{name: "reversed window", query: "limit=10&since=2026-12-02T00:00:00Z&until=2026-12-01T00:00:00Z", wantStatus: 400},
		{name: "valid bounded query", query: "limit=10&job_type=asset.text.materialize&since=2026-12-01T00:00:00Z", wantStatus: 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := NewFailureDenominatorsHandler(failureDenominatorReaderFunc(func(_ context.Context, jobType string, since, until time.Time, limit int) (observability.FailureDenominatorReport, error) {
				called = true
				if jobType != "asset.text.materialize" || limit != 10 || since.IsZero() || !until.IsZero() {
					t.Fatalf("query = job_type %q, since %v, until %v, limit %d", jobType, since, until, limit)
				}
				return observability.FailureDenominatorReport{SchemaVersion: observability.FailureDenominatorSchemaVersion}, nil
			}), nil)
			engine := gin.New()
			h.RegisterRoutes(engine.Group("/performance"))
			req := httptest.NewRequest("GET", "/performance/failure-denominators?"+tc.query, nil)
			res := httptest.NewRecorder()
			engine.ServeHTTP(res, req)
			if res.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", res.Code, tc.wantStatus, res.Body.String())
			}
			if called != (tc.wantStatus == 200) {
				t.Fatalf("reader called = %v, status = %d", called, res.Code)
			}
		})
	}
}
