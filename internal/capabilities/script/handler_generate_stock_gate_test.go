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

func newGenerateRouterWithStock(t *testing.T, stock StockPreflightReader, folders StockFolderPreflightReader) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetStockPreflight(stock, folders)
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

func TestGenerateAllowsMixedStockPoolToSubmission(t *testing.T) {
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
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, fakeStockReader{}, folders), preflightR12Payload, "stock-pool-gate")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want the nil-submitter 503 past the mixed-pool gate", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "STOCK_VALIDATION_FAILED") {
		t.Fatalf("mixed pool with a certified asset was rejected: %s", rec.Body.String())
	}
}

func TestGenerateRejectsStockPoolWithoutCertifiedAssets(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {
				DriveFiles:       2,
				Certified:        0,
				NotAssemblyReady: []string{"raw-archive.mp4 (drive-x): non assembly-ready: level=4.1"},
			},
		},
	}
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, fakeStockReader{}, folders), preflightR12Payload, "stock-pool-gate-zero")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"code":"STOCK_VALIDATION_FAILED"`,
		"0 certificati",
		"non assembly-ready",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestGenerateRejectsConcreteStockWithoutAssemblyFacts(t *testing.T) {
	// A stock binding without measured assembly facts cannot be safely packet-
	// copied. Refuse at request validation instead of spending a run on it.
	stock := fakeStockReader{facts: map[string]StockPreflightFact{
		"13Hsr2UnregisteredDriveFile": {
			DriveFileID: "13Hsr2UnregisteredDriveFile", Name: "raw-interview.mp4",
			DurationUS: 5_000_000, ContentSHA256Len: 64,
		},
	}}
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, stock, nil), preflightR14Payload, "stock-concrete-unmeasured")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for missing source certification", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "SOURCE_CERTIFICATION_UNMEASURED") {
		t.Fatalf("missing certification reason: %s", rec.Body.String())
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
	rec := postGenerateTo(t, newGenerateRouterWithStock(t, fakeStockReader{}, folders), preflightR12Payload, "stock-pool-gate-ok")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want the nil-submitter 503 past the stock gate", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "STOCK_VALIDATION_FAILED") {
		t.Fatalf("resolvable pool blocked: %s", rec.Body.String())
	}
}
