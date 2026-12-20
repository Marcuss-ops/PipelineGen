package script

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// subtitleProbeCall records one invocation so a test can prove the HTTP route
// applied the window-aware variant with the same clip-local window the render
// uses.
type subtitleProbeCall struct {
	ClipID    string
	Language  string
	SourceIn  int64
	SourceOut int64
	Windowed  bool
}

type fakeSubtitleProber struct {
	calls []subtitleProbeCall
	errs  map[string]error
}

func (p *fakeSubtitleProber) ProbeClipSubtitle(_ context.Context, clipID, language string) error {
	p.calls = append(p.calls, subtitleProbeCall{ClipID: clipID, Language: language})
	return p.errs[clipID+"|"+language]
}

func (p *fakeSubtitleProber) ProbeClipSubtitleWindow(_ context.Context, clipID, language string, sourceInMS, sourceOutMS int64) error {
	p.calls = append(p.calls, subtitleProbeCall{
		ClipID: clipID, Language: language, SourceIn: sourceInMS, SourceOut: sourceOutMS, Windowed: true,
	})
	return p.errs[clipID+"|"+language]
}

// newSubtitlePreflightRouter wires both readers so a test can inspect the calls
// the route made.
func newSubtitlePreflightRouter(t *testing.T, reader AssetPreflightReader, prober *fakeSubtitleProber) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetAssetPreflight(reader)
	h.SetSubtitlePreflight(prober)
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	return r
}

func postSubtitlePreflight(t *testing.T, reader AssetPreflightReader, prober *fakeSubtitleProber, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newSubtitlePreflightRouter(t, reader, prober).ServeHTTP(rec, req)
	return rec
}

const subtitlePreflightBody = `{
  "version": 3,
  "items": [{
    "id": "item-subs",
    "language": "it",
    "script_params": {
      "target_words": 150,
      "segments": [
        {"id": "scene-1", "kind": "clip", "topic": "subs", "clip_ids": ["clip-subs"], "target_words": 150}
      ]
    },
    "output": {"languages": ["it", "en"], "render": {"subtitles": {"enabled": true}}},
    "source": {"type": "text", "topic": "subs", "source_text": "testo di prova"}
  }]
}`

func healthySubtitleFacts() fakeAssetReader {
	return fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-subs": {
			ClipID: "clip-subs", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 60_000, TextTracks: 1,
			LocalPath: "clip-subs.mp4", HasLocalFile: true,
		},
	}}
}

// TestHTTPPreflightRejectsBriefTranscript pins the exact false green of job
// job_1796817193511570337_bdbe47cf: the track row exists (TextTracks=1) but the
// predicate says its text is prompt material, so the route must refuse it with
// the runner's own sentence instead of counting the row as a pass.
func TestHTTPPreflightRejectsBriefTranscript(t *testing.T) {
	prober := &fakeSubtitleProber{errs: map[string]error{
		"clip-subs|it": fmt.Errorf(`clip "clip-subs"/"it": SOURCE_SUBTITLES_UNUSABLE: track(s) it are READY and timed but carry prompt/brief text, not speech; regenerate the transcript before rendering`),
	}}
	rec := postSubtitlePreflight(t, healthySubtitleFacts(), prober, subtitlePreflightBody)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"SOURCE_SUBTITLES_UNUSABLE", "clip-subs"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body=%s, want %s", rec.Body.String(), want)
		}
	}
}

func TestHTTPPreflightAcceptsUsableTranscript(t *testing.T) {
	prober := &fakeSubtitleProber{}
	rec := postSubtitlePreflight(t, healthySubtitleFacts(), prober, subtitlePreflightBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("body=%s, want ok=true", rec.Body.String())
	}
	// output.languages wins, deduplicated: one probe per declared language.
	if len(prober.calls) != 2 {
		t.Fatalf("calls=%+v, want one per language", prober.calls)
	}
	if prober.calls[0].Language != "it" || prober.calls[1].Language != "en" {
		t.Fatalf("calls=%+v, want it then en", prober.calls)
	}
}

// TestHTTPPreflightNoTrackStillFails keeps the fast path: no text track is the
// NO_SPEECH sentence and must be reported before the prober is consulted.
func TestHTTPPreflightNoTrackStillFails(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-subs": {
			ClipID: "clip-subs", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 60_000, TextTracks: 0,
			LocalPath: "clip-subs.mp4", HasLocalFile: true,
		},
	}}
	prober := &fakeSubtitleProber{}
	rec := postSubtitlePreflight(t, reader, prober, subtitlePreflightBody)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "NO_SPEECH") {
		t.Fatalf("body=%s, want NO_SPEECH", rec.Body.String())
	}
}

// TestHTTPPreflightRejectsCuesOutsideWindow proves the HTTP route applies the
// window exactly like the render: the same valid track is fine unbounded, but
// unusable when every cue lies outside [start, start+duration).
func TestHTTPPreflightRejectsCuesOutsideWindow(t *testing.T) {
	body := `{
  "version": 3,
  "items": [{
    "id": "item-window",
    "language": "it",
    "script_params": {
      "target_words": 150,
      "segments": [
        {"id": "scene-1", "kind": "clip", "topic": "window", "clip_ids": ["clip-window"], "duration_ms": 14000, "target_words": 150}
      ]
    },
    "media_plan": {"intro": {"clips": [{"asset_id": "clip-window", "start_ms": 390000, "duration_ms": 58000}]}},
    "output": {"render": {"subtitles": {"enabled": true}}},
    "source": {"type": "text", "topic": "window", "source_text": "testo di prova"}
  }]
}`
	prober := &fakeSubtitleProber{errs: map[string]error{
		"clip-window|it": fmt.Errorf(`clip "clip-window"/"it": SOURCE_SUBTITLES_OUT_OF_WINDOW: no cue inside the rendered window 390000–448000 ms`),
	}}
	rec := postSubtitlePreflight(t, healthySubtitleFacts(), prober, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "SOURCE_SUBTITLES_OUT_OF_WINDOW") {
		t.Fatalf("body=%s, want SOURCE_SUBTITLES_OUT_OF_WINDOW", rec.Body.String())
	}
	if len(prober.calls) != 2 || !prober.calls[0].Windowed || !prober.calls[1].Windowed {
		t.Fatalf("calls=%+v, want windowed probes for both placements", prober.calls)
	}
	// Each binding keeps its own source window, including the shorter segment.
	if prober.calls[0].SourceIn != 0 || prober.calls[0].SourceOut != 14_000 {
		t.Fatalf("segment window=%d–%d, want 0–14000", prober.calls[0].SourceIn, prober.calls[0].SourceOut)
	}
	if prober.calls[1].SourceIn != 390_000 || prober.calls[1].SourceOut != 448_000 {
		t.Fatalf("intro window=%d–%d, want 390000–448000", prober.calls[1].SourceIn, prober.calls[1].SourceOut)
	}
}

// TestHTTPPreflightUnwiredProberIsUnverifiedNotOK pins the fail-closed rule: a
// deployment without the text-track repository must not report a subtitled
// clip as verified.
func TestHTTPPreflightUnwiredProberIsUnverifiedNotOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetAssetPreflight(healthySubtitleFacts())
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(subtitlePreflightBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200 with unverified", rec.Code, rec.Body.String())
	}
	var report preflightReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.OK || report.Verified {
		t.Fatalf("report=%+v, want ok=false verified=false", report)
	}
	if !report.Unverified {
		t.Fatalf("report=%+v, want unverified=true", report)
	}
	if !strings.Contains(rec.Body.String(), "SUBTITLE_PREFLIGHT_UNWIRED") {
		t.Fatalf("body=%s, want SUBTITLE_PREFLIGHT_UNWIRED", rec.Body.String())
	}
}
