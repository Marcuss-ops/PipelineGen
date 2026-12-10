package stock

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline"
)

type fakePreflightRunner struct {
	*fakeServiceRunner
	results []stockpipeline.SourcePreflightResult
}

func (f *fakePreflightRunner) PreflightSources(_ context.Context, _ []string) []stockpipeline.SourcePreflightResult {
	return f.results
}

// TestStockHandler_PreflightReportsGeoBlockWithoutFailingTheOthers pins the
// ticket 03 contract: the endpoint describes every source and returns 200 even
// when one of them is region-restricted.
func TestStockHandler_PreflightReportsGeoBlockWithoutFailingTheOthers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		blocked = "https://www.youtube.com/watch?v=e3aj0BGr4QE"
		ok      = "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	)
	runner := &fakePreflightRunner{
		fakeServiceRunner: &fakeServiceRunner{},
		results: []stockpipeline.SourcePreflightResult{
			{URL: blocked, Available: false, UnavailableInRegion: true, Reason: "uploader has not made this video available in your country"},
			{URL: ok, Available: true},
		},
	}
	uc := stockpipeline.NewStockUseCase(runner, &fakeJobsEnqueuer{jobID: "job-1"}, zap.NewNop())
	handler := NewStockHandler(uc, zap.NewNop())
	router := gin.New()
	handler.RegisterRoutes(router.Group("/"))

	body, _ := json.Marshal(map[string]any{"direct_urls": []string{blocked, ok}})
	req := httptest.NewRequest(http.MethodPost, "/preflight", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("POST /preflight = %d, want 200: %s", res.Code, res.Body.String())
	}
	var got struct {
		Status              string   `json:"status"`
		Unavailable         []string `json:"unavailable"`
		UnavailableInRegion []string `json:"unavailable_in_region"`
		Sources             []struct {
			URL       string `json:"url"`
			Available bool   `json:"available"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v (%s)", err, res.Body.String())
	}
	if len(got.Sources) != 2 {
		t.Fatalf("sources = %d, want 2 (one blocked, one available)", len(got.Sources))
	}
	if len(got.Unavailable) != 1 || got.Unavailable[0] != blocked {
		t.Fatalf("unavailable = %v, want [%s]", got.Unavailable, blocked)
	}
	if len(got.UnavailableInRegion) != 1 || got.UnavailableInRegion[0] != blocked {
		t.Fatalf("unavailable_in_region = %v, want [%s]", got.UnavailableInRegion, blocked)
	}
}
