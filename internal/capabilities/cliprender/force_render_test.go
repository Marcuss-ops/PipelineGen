package cliprender

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// TestRenderHandler_ForceBypassesCache is ticket-11 acceptance 2 at the HTTP
// boundary: an otherwise identical request with execution.force=true must NOT
// be answered from the deterministic cache, must enqueue a child scoped out of
// the cached one, and must keep a retried forced POST (same X-Request-ID)
// convergent.
func TestRenderHandler_ForceBypassesCache(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clearRendererEpoch(t)

	ctx := context.Background()
	cache := newMemoryRenderCache()
	cachedReq := &RenderRequest{SourceAssetID: "asset-force"}
	cachedReq.Normalize()
	fp, err := cachedReq.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	if err := cache.Put(ctx, &RenderCacheRecord{
		Fingerprint:    fp,
		AssetID:        "asset-already-certified",
		StorageKey:     "objects/aa/cached",
		ArtifactURL:    "s3://objects/aa/cached",
		SHA256:         strings.Repeat("b", 64),
		SizeBytes:      1024,
		DeliveryStatus: "completed",
	}); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	svc := &stubJobsSvc{returnJob: &job.Job{ID: "job-forced"}}
	h := NewHandler(svc, zap.NewNop()).WithRenderCache(cache)
	router := gin.New()
	h.RegisterRoutes(&router.RouterGroup)

	post := func(body, requestID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/render", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		if requestID != "" {
			req.Header.Set("X-Request-ID", requestID)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	forcedBody := `{"source_asset_id":"asset-force","execution":{"force":true}}`
	rec := post(forcedBody, "force-request-42")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("forced status = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp renderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode forced response: %v", err)
	}
	if resp.JobID != "job-forced" {
		t.Fatalf("forced job_id = %q, want job-forced (cache must be bypassed)", resp.JobID)
	}
	if svc.enqueued == nil {
		t.Fatal("forced request did not enqueue")
	}
	wantCorrelation := "cliprender:" + fp + ":force:force-request-42"
	if svc.enqueued.CorrelationID != wantCorrelation {
		t.Fatalf("forced correlation = %q, want %q", svc.enqueued.CorrelationID, wantCorrelation)
	}

	// A retried forced POST with the same request id addresses the same child.
	post(forcedBody, "force-request-42")
	if svc.enqueued.CorrelationID != wantCorrelation {
		t.Fatalf("retried forced correlation = %q, want %q", svc.enqueued.CorrelationID, wantCorrelation)
	}

	// Without force the same pixels are a cache hit again: the bypass is
	// per-submission, not a permanent identity change.
	rec = post(`{"source_asset_id":"asset-force"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unforced status = %d, want 200 CACHED (body=%s)", rec.Code, rec.Body.String())
	}
	var cachedBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &cachedBody); err != nil {
		t.Fatalf("decode cached response: %v", err)
	}
	if cachedBody["asset_id"] != "asset-already-certified" {
		t.Fatalf("unforced asset_id = %v, want the certified record", cachedBody["asset_id"])
	}
}

// TestRenderedResult_DeclaresForcedRender pins the job-document half of
// acceptance 2: a forced render says so in its own result.
func TestRenderedResult_DeclaresForcedRender(t *testing.T) {
	req := &RenderRequest{SourceAssetID: "asset-force-result", Execution: &ExecutionSpec{Force: true}}
	req.Normalize()
	result := renderedResult(&job.Job{ID: "job-force-result"}, req, nil, ClipRenderPlanV1{}, nil, nil, nil)
	if result["force_render"] != true {
		t.Fatalf("force_render = %v, want true", result["force_render"])
	}
	if result["render_reused"] != false {
		t.Fatalf("render_reused = %v, want false", result["render_reused"])
	}
}

// TestExecutionForce_IsNotRenderIdentity pins the boundary between the
// bypass control and the render identity: forcing the same pixels must not
// create a second cache identity.
func TestExecutionForce_IsNotRenderIdentity(t *testing.T) {
	clearRendererEpoch(t)
	plain := &RenderRequest{SourceAssetID: "asset-force-identity"}
	forced := &RenderRequest{SourceAssetID: "asset-force-identity", Execution: &ExecutionSpec{Force: true}}
	plain.Normalize()
	forced.Normalize()
	fpPlain, err := plain.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint plain: %v", err)
	}
	fpForced, err := forced.Fingerprint()
	if err != nil {
		t.Fatalf("fingerprint forced: %v", err)
	}
	if fpPlain != fpForced {
		t.Fatalf("force must not change render identity: %q vs %q", fpPlain, fpForced)
	}
}
