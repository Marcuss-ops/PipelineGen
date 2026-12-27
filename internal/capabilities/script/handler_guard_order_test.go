package script

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGenerateGuardOrderInfrastructureBeforeBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	r := gin.New()
	h.GenerateRoute(r.Group("/api/script"))
	req := httptest.NewRequest(http.MethodPost, "/api/script/generate", strings.NewReader(`{not-json`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want 503 before any parse", rec.Code, rec.Body.String())
	}
}

func TestBuildGenerateCommandValidatesHeaderBeforeBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	r := gin.New()
	h.GenerateRoute(r.Group("/api/script"))
	req := httptest.NewRequest(http.MethodPost, "/api/script/generate", strings.NewReader(`{not-json`))
	// Give the handler a submitter so we reach buildGenerateCommand.
	h.submitter = &fakeSubmissionService{}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "IDEMPOTENCY_KEY_REQUIRED") {
		t.Fatalf("status=%d body=%s, want 400 IDEMPOTENCY_KEY_REQUIRED precedence", rec.Code, rec.Body.String())
	}
}

func TestWriteGenerateSubmitErrorSeparatesCancelAndTimeout(t *testing.T) {
	rec := newTestRecorder()
	c := newTestGinContext(rec)
	writeGenerateSubmitError(c, context.Canceled)
	if rec.Code != 499 || !strings.Contains(rec.Body.String(), "REQUEST_CANCELED") {
		t.Fatalf("canceled: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec2 := newTestRecorder()
	c2 := newTestGinContext(rec2)
	writeGenerateSubmitError(c2, context.DeadlineExceeded)
	if rec2.Code != http.StatusGatewayTimeout || !strings.Contains(rec2.Body.String(), "JOB_ENQUEUE_TIMEOUT") {
		t.Fatalf("timeout: status=%d body=%s", rec2.Code, rec2.Body.String())
	}
}
