package cliprender

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func newDestinationRouter(svc job.Service, wired bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewHandler(svc, zap.NewNop()).WithDestinationFolderResolverWired(wired)
	rg := gin.New()
	h.RegisterRoutes(&rg.RouterGroup)
	return rg
}

func destinationRenderBody() string {
	return `{
		"source_asset_id": "asset-123",
		"destination": {"drive_folder_id": "1Ay0swz9xkwPoJErvpE_qkYowHCf1OSwC", "subfolder_name": "Garlasco 2026"}
	}`
}

func TestHandler_ObjectStoreRejectsSubfolderName(t *testing.T) {
	svc := &stubJobsSvc{}
	rec := doRender(newDestinationRouter(svc, false), destinationRenderBody())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if svc.enqueued != nil {
		t.Fatal("a rejected destination must create zero jobs")
	}
	var resp renderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, want := range []string{"object_store", "subfolder_name", "delivery_mode=drive"} {
		if !strings.Contains(resp.Error, want) {
			t.Fatalf("error = %q, want %q", resp.Error, want)
		}
	}
	if resp.ErrorCode != ErrCodeInvalidPayload {
		t.Fatalf("error_code = %q, want %q", resp.ErrorCode, ErrCodeInvalidPayload)
	}
}

func TestHandler_DriveAcceptsSubfolderName(t *testing.T) {
	svc := &stubJobsSvc{returnJob: &job.Job{ID: "job_drive"}}
	rec := doRender(newDestinationRouter(svc, true), destinationRenderBody())
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s, want 202", rec.Code, rec.Body.String())
	}
	if svc.enqueued == nil {
		t.Fatal("drive delivery must enqueue the render")
	}
}

func TestHandler_BatchRejectsOneBadDestinationAtomically(t *testing.T) {
	svc := &stubJobsSvc{}
	router := newDestinationRouter(svc, false)
	body := `{"items":[
		{"source_asset_id":"asset-1"},
		{"source_asset_id":"asset-2","destination":{"subfolder_name":"Garlasco"}},
		{"source_asset_id":"asset-3"}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/render/batch", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if svc.enqueued != nil {
		t.Fatal("an invalid item must reject the whole batch before any job is created")
	}
	if !strings.Contains(rec.Body.String(), "items[1]") {
		t.Fatalf("body=%s, want the failing item index", rec.Body.String())
	}
}

func TestHandler_BatchAcceptsWithoutSubfolder(t *testing.T) {
	svc := &stubJobsSvc{returnJob: &job.Job{ID: "job_batch"}}
	router := newDestinationRouter(svc, false)
	body := `{"items":[{"source_asset_id":"asset-1"},{"source_asset_id":"asset-2"}]}`
	req := httptest.NewRequest(http.MethodPost, "/render/batch", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s, want 202", rec.Code, rec.Body.String())
	}
}

// TestBuildWiresDestinationAvailability proves the composition fact reaches the
// handler: the same Build call with object_store=false/true accepts or refuses.
func TestBuildWiresDestinationAvailability(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wired bool
		want  int
	}{
		{name: "object_store rejects", wired: false, want: http.StatusBadRequest},
		{name: "drive accepts", wired: true, want: http.StatusAccepted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &stubJobsSvc{returnJob: &job.Job{ID: "job_build"}}
			descriptor, err := Build(Dependencies{
				Jobs:                           svc,
				EnabledFunc:                    func() bool { return true },
				DestinationFolderResolverWired: tc.wired,
			})
			if err != nil {
				t.Fatalf("Build: %v", err)
			}
			gin.SetMode(gin.TestMode)
			router := gin.New()
			descriptor.RegisterRoutes(&router.RouterGroup)
			req := httptest.NewRequest(http.MethodPost, "/clips/render", strings.NewReader(destinationRenderBody()))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status=%d body=%s, want %d", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
}
