package script

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ticket 47 precedent applied to tickets 50/54: a preflight-only check is
// bypassable. /generate must refuse a stock pool the Master cannot resolve
// before it creates the job, instead of discovering it after the render.

func newGenerateRouterWithStock(t *testing.T, folders StockFolderPreflightReader) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetStockPreflight(fakeStockReader{}, folders)
	r := gin.New()
	h.GenerateRoute(r.Group("/api/script"))
	return r
}

func postGenerateTo(t *testing.T, router *gin.Engine, body, idempotencyKey string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/script/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestGenerateRejectsUnresolvableStockPool(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {
				DriveFiles: 2,
				Certified:  1,
				Unindexed:  []string{"raw-archive.mp4 (1xQUnindexedArchiveFile)"},
			},
		},
	}
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, folders), preflightR12Payload, "stock-pool-gate")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"code":"STOCK_VALIDATION_FAILED"`,
		"non indicizzati",
		"raw-archive.mp4",
		"PUBLISHING_DOCUMENTS",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestGeneratePassesFullyIndexedStockPoolToSubmission(t *testing.T) {
	// A resolvable pool must not be blocked by the new gate: it reaches the
	// nil-submitter 503 of this fixture, which is the pre-existing boundary.
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {DriveFiles: 2, Certified: 2},
		},
	}
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, folders), preflightR12Payload, "stock-pool-gate-ok")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want the nil-submitter 503 past the stock gate", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "STOCK_VALIDATION_FAILED") {
		t.Fatalf("resolvable pool blocked: %s", rec.Body.String())
	}
}
