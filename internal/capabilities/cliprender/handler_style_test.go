package cliprender

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

func TestListStylesExposesTheShippedCatalog(t *testing.T) {
	r := newTestRouter(&stubJobsSvc{})
	req := httptest.NewRequest(http.MethodGet, "/render/styles", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		CatalogVersion string `json:"catalog_version"`
		Styles         []struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
			Digest  string `json:"digest"`
		} `json:"styles"`
		SubtitlePresets []string `json:"subtitle_presets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.CatalogVersion != "clip-style.v1" {
		t.Errorf("catalog_version = %q", resp.CatalogVersion)
	}
	if len(resp.Styles) != 43 {
		t.Fatalf("styles = %d, want 43", len(resp.Styles))
	}
	for _, style := range resp.Styles {
		if style.ID == "" || style.Version != 1 || len(style.Digest) != 64 {
			t.Errorf("incomplete style entry: %+v", style)
		}
	}
	if len(resp.SubtitlePresets) == 0 {
		t.Error("subtitle_presets must expose the canonical ids")
	}
}

func TestRenderHandlerExpandsStyleBeforeEnqueue(t *testing.T) {
	jobsSvc := &stubJobsSvc{returnJob: &job.Job{ID: "job_style"}}
	r := newTestRouter(jobsSvc)
	body := `{
		"source_asset_id": "clip:albano",
		"style_id": "clean-blur",
		"output": {"foreground_scale_percent": 90},
		"transcript": {"mode": "reuse", "language": "it"}
	}`
	rec := doRender(r, body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body.String())
	}
	if jobsSvc.enqueued == nil {
		t.Fatal("style request was not enqueued")
	}
	req, ok := jobsSvc.enqueued.Payload.(*RenderRequest)
	if !ok {
		t.Fatalf("payload type = %T", jobsSvc.enqueued.Payload)
	}
	if req.Style == nil || req.Style.ID != "clean-blur" || req.Style.Version != 1 || req.Style.Digest == "" {
		t.Fatalf("style snapshot = %+v", req.Style)
	}
	if req.Output.ForegroundScalePercent != 90 {
		t.Errorf("explicit override = %d, want 90", req.Output.ForegroundScalePercent)
	}
	if req.Background.Mode != BackgroundModeBlurSource || req.Background.BlurPX != 28 {
		t.Errorf("preset background = %+v", req.Background)
	}
	if req.Output.SourceFrame == nil || req.Output.SourceFrame.ClipRadiusPX != 30 {
		t.Errorf("preset source_frame = %+v", req.Output.SourceFrame)
	}
	if req.Subtitles == nil || !req.Subtitles.Enabled || req.Subtitles.StyleID != "poppins" {
		t.Fatalf("preset subtitles = %+v", req.Subtitles)
	}
	if req.Subtitles.Style == nil || req.Subtitles.Style.Font != "Poppins" {
		t.Fatalf("resolved subtitle style = %+v", req.Subtitles.Style)
	}
}

func TestRenderHandlerRejectsUnknownStyleBeforeEnqueue(t *testing.T) {
	jobsSvc := &stubJobsSvc{}
	r := newTestRouter(jobsSvc)
	rec := doRender(r, `{"source_asset_id":"clip:x","style_id":"nope"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	if jobsSvc.enqueued != nil {
		t.Fatal("unknown style must never create a job")
	}
}

func TestRenderHandlerExplicitFalseBeatsPreset(t *testing.T) {
	jobsSvc := &stubJobsSvc{returnJob: &job.Job{ID: "job_style_off"}}
	r := newTestRouter(jobsSvc)
	rec := doRender(r, `{
		"source_asset_id":"clip:x",
		"style_id":"clean-blur",
		"subtitles":{"enabled":false}
	}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body.String())
	}
	req := jobsSvc.enqueued.Payload.(*RenderRequest)
	if req.Subtitles.Enabled {
		t.Fatal("explicit subtitles.enabled=false must win over the preset")
	}
}
