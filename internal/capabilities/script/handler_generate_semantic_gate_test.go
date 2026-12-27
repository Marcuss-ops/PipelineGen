package script

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestGenerateRejectsSemanticSubmissionErrors pins ticket 47 at the real
// submit boundary: an envelope the preflight refuses as statistically
// unsustainable must fail /generate too, before the nil-submitter guard would
// answer 503. The preflight already returns 422 for this shape; accepting it
// here spent LLM/TTS/render money on the Al Bano job.
func TestGenerateRejectsSemanticSubmissionErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandlerGenerate(&fakeSubmissionService{}, nil, nil, nil, nil)
	router := gin.New()
	handler.GenerateRoute(router.Group("/api/script"))

	const body = `{
  "version": 3,
  "items": [{
    "id": "oversized-budget",
    "title": "Oversized budget",
    "model": "gemma4:e4b",
    "language": "it",
    "source": {"type": "text", "topic": "budget", "source_text": "testo di prova"},
    "script_params": {
      "target_words": 650,
      "segments": [{"id": "s1", "kind": "text", "topic": "budget", "target_words": 650}]
    }
  }]
}`
	req := httptest.NewRequest(http.MethodPost, "/api/script/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "semantic-gate-oversized")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 from the shared semantic gate", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"SEMANTIC_VALIDATION_FAILED", "SEGMENT_TARGET_TOO_LARGE", "ceiling 220"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body missing %q: %s", want, rec.Body.String())
		}
	}
}

// TestGenerateKeepsSemanticallyGreenPayloadPastTheGate proves the gate is not
// a blanket refusal: the same route with a sustainable 150-word budget reaches
// the nil-submitter guard (503), which is where the old flow stopped too.
func TestGenerateKeepsSemanticallyGreenPayloadPastTheGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandlerGenerate(nil, nil, nil, nil, nil)
	router := gin.New()
	handler.GenerateRoute(router.Group("/api/script"))

	const body = `{
  "version": 3,
  "items": [{
    "id": "healthy-budget",
    "title": "Healthy budget",
    "model": "gemma4:e4b",
    "language": "it",
    "source": {"type": "text", "topic": "budget", "source_text": "testo di prova"},
    "script_params": {
      "target_words": 150,
      "segments": [{"id": "s1", "kind": "text", "topic": "budget", "target_words": 150}]
    }
  }]
}`
	req := httptest.NewRequest(http.MethodPost, "/api/script/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "semantic-gate-healthy")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want the nil-submitter 503 after a green gate", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SEMANTIC_VALIDATION_FAILED") {
		t.Fatalf("healthy payload was rejected by the semantic gate: %s", rec.Body.String())
	}
}
