package apiutil

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type strictFixture struct {
	URL string `json:"url"`
}

func newJSONContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	return c, rec
}

// TestBindJSONStrictRejectsUnknownField pins ticket
// rossella-izzo-clips-20261212/04: a field the server does not know must be a
// 400, never a 200 that silently ignores it.
func TestBindJSONStrictRejectsUnknownField(t *testing.T) {
	c, rec := newJSONContext(`{"url":"https://youtube.com/watch?v=x","copyright":{"zoom_percent":5}}`)

	if _, ok := BindJSONStrict[strictFixture](c, nil); ok {
		t.Fatal("expected the unknown field to be rejected")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `unknown field \"copyright\"`) {
		t.Fatalf("error does not name the field: %s", body)
	}
	if !strings.Contains(body, "would ignore it") {
		t.Fatalf("error does not explain the risk: %s", body)
	}
}

// TestBindJSONStrictDropsToleratedField keeps historical payloads working.
func TestBindJSONStrictDropsToleratedField(t *testing.T) {
	c, _ := newJSONContext(`{"url":"https://youtube.com/watch?v=x","write_summary":true}`)

	got, ok := BindJSONStrict[strictFixture](c, map[string]struct{}{"write_summary": {}})
	if !ok {
		t.Fatal("tolerated field must not fail the decode")
	}
	if got.URL != "https://youtube.com/watch?v=x" {
		t.Fatalf("url = %q", got.URL)
	}
}

// TestBindJSONStrictDroppedReportsToleratedFields pins the warning surface:
// the handler must be able to say WHICH historical field it ignored, so the
// acceptance criterion "200 + warning naming the field" is real and not a
// comment (ticket rossella-izzo-clips-20261212/04).
func TestBindJSONStrictDroppedReportsToleratedFields(t *testing.T) {
	c, _ := newJSONContext(`{"url":"https://youtube.com/watch?v=x","write_summary":true}`)

	got, dropped, ok := BindJSONStrictDropped[strictFixture](c, map[string]struct{}{"write_summary": {}})
	if !ok {
		t.Fatal("tolerated field must not fail the decode")
	}
	if got.URL != "https://youtube.com/watch?v=x" {
		t.Fatalf("url = %q", got.URL)
	}
	if len(dropped) != 1 || dropped[0] != "write_summary" {
		t.Fatalf("dropped = %v, want [write_summary]", dropped)
	}
}

func TestBindJSONStrictDroppedCleanPayloadReportsNothing(t *testing.T) {
	c, _ := newJSONContext(`{"url":"https://youtube.com/watch?v=x"}`)

	if _, dropped, ok := BindJSONStrictDropped[strictFixture](c, nil); !ok || len(dropped) != 0 {
		t.Fatalf("clean payload: ok=%v dropped=%v", ok, dropped)
	}
}

// TestBindJSONStrictAcceptsCleanPayload is the control.
func TestBindJSONStrictAcceptsCleanPayload(t *testing.T) {
	c, _ := newJSONContext(`{"url":"https://youtube.com/watch?v=y"}`)

	got, ok := BindJSONStrict[strictFixture](c, nil)
	if !ok || got.URL == "" {
		t.Fatalf("clean payload rejected: ok=%v got=%+v", ok, got)
	}
}
