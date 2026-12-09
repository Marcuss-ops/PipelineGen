package script

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func finalJobPreflightPayload(finalJob bool) string {
	flag := "false"
	if finalJob {
		flag = "true"
	}
	return `{
  "version": 3,
  "final_job": ` + flag + `,
  "items": [{
    "id": "item-1",
    "language": "it",
    "title": "Preflight piano",
    "source": {"type": "text", "topic": "preflight", "source_text": "testo di prova"},
    "script_params": {"target_words": 150},
    "output": {"render": {"enabled": true}}
  }]
}`
}

func postFinalJobPreflight(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	// TestMain installs the wiring fact a --mode all process has; the unwired
	// verdict has its own test that flips it explicitly.
	return postFinalJobPreflightRaw(t, body)
}

// postFinalJobPreflightRaw leaves the process-local wiring fact untouched, so
// a test can exercise the unwired verdict.
func postFinalJobPreflightRaw(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// The route cannot compile the plan (scene text and certified audio come
// later), so a final_job payload must SAY where that verdict is produced. A
// silent green preflight was the ticket-07 defect: 353 minutes of compute paid
// for a plan nobody had checked.
func TestScriptPreflightDeclaresTheFinalJobPlanDryRunDeferred(t *testing.T) {
	rec := postFinalJobPreflight(t, finalJobPreflightPayload(true))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{
		`"plan_dry_run":"deferred"`,
		"esiste solo dopo il testo delle scene",
		"copertura della griglia frame",
		"profilo avcC canonico",
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q", rec.Body.String(), want)
		}
	}
	// A deferred plan verdict is not a contract error: the route still admits
	// the body, and the section says only that the plan comes later.
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("body = %s, want ok=true for an admissible contract", rec.Body.String())
	}
}

// Without final_job there is no compiled plan at all, so the section must be
// absent instead of promising a verdict that never happens.
func TestScriptPreflightOmitsTheFinalJobSectionWithoutFinalJob(t *testing.T) {
	rec := postFinalJobPreflight(t, finalJobPreflightPayload(false))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "plan_dry_run") {
		t.Fatalf("body = %s, want no final_job section", rec.Body.String())
	}
}
