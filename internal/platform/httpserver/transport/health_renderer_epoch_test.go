package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestHealth_PublishesRendererEpoch pins ticket-11 acceptance 4: the renderer
// identity that participates in the clip.render fingerprint is visible on
// /api/health, so an operator can confirm which renderer the process addresses
// without grepping the startup log.
func TestHealth_PublishesRendererEpoch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHealthHandler(healthyService(), nil)
	handler.SetRendererEpoch(func() string { return "cliprender-lowering-2026-11-27+abi:chronon-surface-api/3+sha256:abc" })
	router := gin.New()
	router.GET("/health", handler.Health)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if doc["renderer_epoch"] != "cliprender-lowering-2026-11-27+abi:chronon-surface-api/3+sha256:abc" {
		t.Fatalf("renderer_epoch = %v", doc["renderer_epoch"])
	}
}

// TestHealth_OmitsRendererEpochWhenUnwired keeps the historical document for
// fixtures that construct the handler directly.
func TestHealth_OmitsRendererEpochWhenUnwired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHealthHandler(healthyService(), nil)
	router := gin.New()
	router.GET("/health", handler.Health)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, present := doc["renderer_epoch"]; present {
		t.Fatalf("unwired handler must omit renderer_epoch, got %v", doc["renderer_epoch"])
	}
}
