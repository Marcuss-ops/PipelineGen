package script

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// fakeAssetReader is the narrow catalog port with per-clip answers.
type fakeAssetReader struct {
	facts map[string]AssetPreflightFact
	errs  map[string]error
}

func (f fakeAssetReader) PreflightAssetFacts(_ context.Context, clipID string) (AssetPreflightFact, bool, error) {
	if err := f.errs[clipID]; err != nil {
		return AssetPreflightFact{}, false, err
	}
	fact, ok := f.facts[clipID]
	return fact, ok, nil
}

const preflightRoutePayload = `{
  "version": 3,
  "items": [{
    "id": "item-1",
    "language": "it",
    "title": "Preflight",
    "script_params": {
      "target_words": 150,
      "segments": [
        {"id": "scene-1", "kind": "clip", "topic": "preflight", "clip_ids": ["clip-ok"], "target_words": 40},
        {"id": "scene-2", "kind": "clip", "topic": "preflight", "clip_ids": ["clip-mute"], "no_voiceover": true}
      ]
    },
    "source": {"type": "text", "topic": "preflight", "source_text": "testo di prova"}
  }]
}`

// alwaysUsableSubtitleProber satisfies the subtitle gate for fixtures that
// assert catalog/location facts. The unwired and unusable cases have their own
// tests in handler_preflight_subtitles_test.go (ticket 16, P0-4).
type alwaysUsableSubtitleProber struct{}

func (alwaysUsableSubtitleProber) ProbeClipSubtitle(context.Context, string, string) error {
	return nil
}

func newPreflightRouter(t *testing.T, reader AssetPreflightReader) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetAssetPreflight(reader)
	h.SetSubtitlePreflight(alwaysUsableSubtitleProber{})
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	return r
}

func postPreflight(t *testing.T, reader AssetPreflightReader, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newPreflightRouter(t, reader).ServeHTTP(rec, req)
	return rec
}

// TestScriptPreflightAcceptsHealthyCatalog pins the green path: every bound
// clip is ACTIVE/READY with a duration, and the mute cutaway clip needs no
// text track because its segment is no_voiceover.
func TestScriptPreflightAcceptsHealthyCatalog(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok": {ClipID: "clip-ok", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 15000, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-ok.mp4", HasLocalFile: true},
		"clip-mute": {ClipID: "clip-mute", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 8000,
			LocalPath: "data/media/clips/general/clip-mute.mp4", HasLocalFile: true},
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestScriptPreflightRejectsVideoWithoutCertifiedFrameCount(t *testing.T) {
	ready := true
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok":   {ClipID: "clip-ok", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 15000, TextTracks: 1, ContentSHA256: strings.Repeat("a", 64), FPSNum: 24, FPSDen: 1, VideoAssemblyReady: &ready, LocalPath: "/media/clip-ok.mp4", HasLocalFile: true},
		"clip-mute": {ClipID: "clip-mute", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 8000, ContentSHA256: strings.Repeat("b", 64), FPSNum: 24, FPSDen: 1, VideoAssemblyReady: &ready, LocalPath: "/media/clip-mute.mp4", HasLocalFile: true},
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "certificate_invalid") || !strings.Contains(rec.Body.String(), "frame_count must be positive") {
		t.Fatalf("status=%d body=%s; missing measured frame_count must fail preflight", rec.Code, rec.Body.String())
	}
}

// TestScriptPreflightWarnsWhenClipDurationIsNotFrameAligned pins ticket 12 at
// the gate that used to stay green: a 75,010ms catalog duration is 1,800
// frames at 24 fps (75,000ms), so the final job would certify 75,000ms. The
// warning names that value instead of letting the run discover it at
// PUBLISHING_DOCUMENTS.
func TestScriptPreflightWarnsWhenClipDurationIsNotFrameAligned(t *testing.T) {
	ready := true
	cert := func(id string) AssetPreflightFact {
		return AssetPreflightFact{ClipID: id, MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 75_000, StreamDurationMS: 75_000, TextTracks: 1,
			FrameCount: 1800, FPSNum: 24, FPSDen: 1, ContentSHA256: strings.Repeat("a", 64), VideoAssemblyReady: &ready, LocalPath: "data/media/clips/general/" + id + ".mp4", HasLocalFile: true}
	}
	clipOK := cert("clip-ok")
	clipOK.DurationMS = 75010
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok":   clipOK,
		"clip-mute": cert("clip-mute"),
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":true`, "FRAME_ALIGNMENT", "75000"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// TestScriptPreflightReportsEffectiveTTSRate pins the rate contract at Stage
// 0: an omitted output.tts_rate is reported as the natural-speed default, an
// explicit spelling is normalized once more, and an invalid value fails before
// any TTS work is queued.
func TestScriptPreflightReportsEffectiveTTSRate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		rate       string
		wantStatus int
		wantRate   string
		wantSource string
		wantBody   string
	}{
		{name: "default", rate: "", wantStatus: http.StatusOK, wantRate: `"effective_tts_rate":"+0%"`, wantSource: `"tts_rate_source":"default"`},
		{name: "explicit multiplier", rate: `"1.1x"`, wantStatus: http.StatusOK, wantRate: `"effective_tts_rate":"+10%"`, wantSource: `"tts_rate_source":"explicit"`},
		{name: "invalid", rate: `"abc"`, wantStatus: http.StatusUnprocessableEntity, wantBody: "output.tts_rate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rateBlock := ""
			if tc.rate != "" {
				rateBlock = `,"output":{"tts_rate":` + tc.rate + `}`
			}
			body := `{"version":3,"items":[{"id":"item-rate","language":"it","script_params":{"target_words":150},"source":{"type":"text","source_text":"testo"}` + rateBlock + `}]}`
			rec := postPreflight(t, fakeAssetReader{}, body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			got := rec.Body.String()
			for _, want := range []string{tc.wantRate, tc.wantSource, tc.wantBody} {
				if want != "" && !strings.Contains(got, want) {
					t.Fatalf("body=%s, want %s", got, want)
				}
			}
		})
	}
}

// TestScriptPreflightRejectsTightSmallModelBudget pins the submit boundary:
// the archive lint warns about a 70/65/80 scene, but a NEW submission must be
// refused with 422 before it reaches the LLM/TTS/render pipeline.
func TestScriptPreflightRejectsTightSmallModelBudget(t *testing.T) {
	body := `{"version":3,"items":[{"id":"item-budget","model":"gemma4:e4b","language":"it","script_params":{"target_words":70,"segments":[{"id":"s1","kind":"text","topic":"budget","target_words":70,"min_words":65,"max_words":80}]},"source":{"type":"text","source_text":"testo"}}]}`
	rec := postPreflight(t, fakeAssetReader{}, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for a tight small-model budget", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "SEGMENT_BOUNDS_TOO_TIGHT") {
		t.Fatalf("body must name the blocked budget, got %s", rec.Body.String())
	}
}

// TestScriptPreflightClipWindowIsBidirectional pins the P0-2 rule: a whole-clip
// window must match the catalog in BOTH directions, while an explicit trim
// (start_ms > 0) is free to be shorter. The old check only refused overflow,
// which let a 14s declaration ride on a 17s clip until the final job refused it.
func TestScriptPreflightClipWindowIsBidirectional(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip": {ClipID: "clip", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 52_010, TextTracks: 1,
			LocalPath: "clip.mp4", HasLocalFile: true},
	}}
	for _, tc := range []struct {
		name      string
		start     int64
		requested int64
		wantError string
	}{
		{name: "full clip within tolerance", requested: 52_100},
		{name: "explicit trim", start: 10_000, requested: 5_000},
		{name: "zero duration is the whole clip", requested: 0},
		{name: "shorter full clip", requested: 17_000, wantError: "per un trim esplicito serve start_ms > 0"},
		{name: "overflow", requested: 53_010, wantError: "supera la durata catalogo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := preflightAssetCheck(context.Background(), reader, scriptpkg.ClipRequirement{
				ClipID: "clip", StartMS: tc.start, DurationMS: tc.requested,
			})
			joined := strings.Join(check.Problems, " ")
			if tc.wantError == "" && len(check.Problems) != 0 {
				t.Errorf("start=%d requested=%d problems=%v, want green", tc.start, tc.requested, check.Problems)
			}
			if tc.wantError != "" && !strings.Contains(joined, tc.wantError) {
				t.Errorf("start=%d requested=%d problems=%v, want %q", tc.start, tc.requested, check.Problems, tc.wantError)
			}
		})
	}
}

// TestScriptPreflightReports422WithPerClipProblems pins the reason the route
// exists: a formally valid body whose assets cannot render answers 422 and
// names each clip and the scene that binds it, before any TTS or GPU work.
func TestScriptPreflightReports422WithPerClipProblems(t *testing.T) {
	reader := fakeAssetReader{
		facts: map[string]AssetPreflightFact{
			// READY but not ACTIVE and without a text track.
			"clip-ok": {ClipID: "clip-ok", LifecycleState: "STAGING", AssetState: "READY", DurationMS: 12000,
				LocalPath: "data/media/clips/general/clip-ok.mp4", HasLocalFile: true},
			// Present but not READY and with no duration.
			"clip-mute": {ClipID: "clip-mute", LifecycleState: "ACTIVE", AssetState: "PROCESSING",
				LocalPath: "data/media/clips/general/clip-mute.mp4", HasLocalFile: true},
		},
	}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"asset clip-ok (scene-1): ",
		"lifecycle_state=STAGING (serve ACTIVE)",
		"NO_SPEECH: nessuna traccia testo",
		"asset_state=PROCESSING (serve READY)",
		"durata sconosciuta",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
	// The no_voiceover-only clip must not be blamed for missing speech: it has
	// no text track in this fixture and that is legitimate.
	if strings.Contains(body, "clip-mute (scene-2): NO_SPEECH") {
		t.Fatalf("mute cutaway clip was blamed for missing speech: %s", body)
	}
}

// TestScriptPreflightUnknownClipIsAFailure pins that an id absent from the
// catalog is a failure, never an empty pass.
func TestScriptPreflightUnknownClipIsAFailure(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-mute": {ClipID: "clip-mute", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 8000,
			LocalPath: "data/media/clips/general/clip-mute.mp4", HasLocalFile: true},
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "asset clip-ok (scene-1): asset non trovato nel catalogo") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// TestScriptPreflightUnwiredCatalogIsNotGreen pins the false-green guard: with
// no catalog reader the contract is checked but nothing is verified, and the
// response says so instead of answering ok=true. The status is 422 because the
// report carries a hard error: an unwired reader must not downgrade a refusal
// into a 200 that a client can read as accepted.
func TestScriptPreflightUnwiredCatalogIsNotGreen(t *testing.T) {
	rec := postPreflight(t, nil, preflightRoutePayload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 with unverified=true", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"unverified":true`) || strings.Contains(body, `"ok":true`) {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "catalogo non collegato") {
		t.Fatalf("body = %s", body)
	}
}

// TestScriptPreflightRejectsIntroWindowLongerThanTheShortestClip pins the
// 2026-12-06 Albano/Romina failure: the preflight published every clip duration
// and still accepted a 9 s intro window over a 6.486 s hook, so the run died in
// COMPILING_AUDIO after the voiceover had already been synthesized.
func TestScriptPreflightRejectsIntroWindowLongerThanTheShortestClip(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok": {ClipID: "clip-ok", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 13930, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-ok.mp4", HasLocalFile: true},
		"clip-short": {ClipID: "clip-short", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 6485, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-short.mp4", HasLocalFile: true},
	}}
	const payload = `{
  "version": 3,
  "items": [{
    "id": "intro-window",
    "language": "it",
    "source": {"type": "clips", "clip_ids": ["clip-ok"], "num_clips": 1},
    "intro": {"title": "apertura", "clip_ids": ["clip-short"],
      "playback": {"audio_mode": "original_clip", "source_in_ms": 0, "source_out_ms": 9000}},
    "script_params": {"target_words": 100, "segments": [
      {"id": "s1", "kind": "narration", "topic": "prova", "clip_ids": ["clip-ok"], "source_text": "testo di prova"}
    ]}
  }]
}`
	rec := postPreflight(t, reader, payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for an impossible intro window", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"intro-window: intro clip clip-short", "[0,9000]ms", "6485ms"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// A window every clip of the section can satisfy stays green: the check is a
// feasibility gate, not a ban on fixed sections.
func TestScriptPreflightAcceptsFeasibleIntroWindow(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok": {ClipID: "clip-ok", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 13930, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-ok.mp4", HasLocalFile: true},
		"clip-short": {ClipID: "clip-short", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 6485, TextTracks: 1,
			LocalPath: "data/media/clips/general/clip-short.mp4", HasLocalFile: true},
	}}
	const payload = `{
  "version": 3,
  "items": [{
    "id": "intro-window",
    "language": "it",
    "source": {"type": "clips", "clip_ids": ["clip-ok"], "num_clips": 1},
    "intro": {"title": "apertura", "clip_ids": ["clip-short"],
      "playback": {"audio_mode": "original_clip", "source_in_ms": 0, "source_out_ms": 6000}},
    "script_params": {"target_words": 100, "segments": [
      {"id": "s1", "kind": "narration", "topic": "prova", "clip_ids": ["clip-ok"], "source_text": "testo di prova"}
    ]}
  }]
}`
	rec := postPreflight(t, reader, payload)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// TestScriptPreflightRejectsUnknownField pins parity with POST /generate: the
// preflight must fail on exactly the same bodies the submit would 400, or it
// would hand out greens the server then refuses.
func TestScriptPreflightRejectsUnknownField(t *testing.T) {
	body := `{
	  "version": 3,
	  "assemble_final": true,
	  "items": [{"id": "i", "language": "it", "source": {"type": "text", "source_text": "x"}}]
	}`
	rec := postPreflight(t, nil, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// TestScriptPreflightMissingMediaWithoutDriveIsFatal pins the OVL-06 verdict:
// a clip whose local binary is gone AND whose catalog row carries no Drive copy
// can never render, so the preflight fails and names the path the resolver
// expected instead of the old "has no Drive link" shrug.
func TestScriptPreflightMissingMediaWithoutDriveIsFatal(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok": {ClipID: "clip-ok", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 12000, TextTracks: 1,
			LocalPath: "data/media/clips/general/yt_video_0_58_v1.mp4"},
		"clip-mute": {ClipID: "clip-mute", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 8000,
			LocalPath: "data/media/clips/general/clip-mute.mp4", HasLocalFile: true},
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"media locale non risolvibile",
		"data/media/clips/general/yt_video_0_58_v1.mp4",
		"il clip non è reidratabile",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// TestScriptPreflightDriveOnlyClipIsResolvedWithoutWarning pins the Gratteri
// r7 contract: local media missing but a resolvable Drive copy registered is a
// supported location through the normal materialization flow. It is neither a
// failure nor a stale warning.
func TestScriptPreflightDriveOnlyClipIsResolvedWithoutWarning(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-ok": {ClipID: "clip-ok", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 15000, TextTracks: 1,
			LocalPath: "data/media/clips/general/yt_video_0_58_v1.mp4",
			DriveLink: "https://drive.google.com/file/d/abc/view", HasDriveFile: true},
		"clip-mute": {ClipID: "clip-mute", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 8000,
			LocalPath: "data/media/clips/general/clip-mute.mp4", HasLocalFile: true},
	}}
	rec := postPreflight(t, reader, preflightRoutePayload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"ok":true`) {
		t.Fatalf("body is not ok: %s", body)
	}
	if strings.Contains(body, "copia Drive disponibile") || strings.Contains(body, `"warnings":`) {
		t.Fatalf("a resolved Drive clip must not emit a location warning: %s", body)
	}
}

// TestScriptPreflightWarnsStockScenesAreCaptionFree pins the 2026-11-28
// contract mismatch: stock_only + subtitles.enabled renders, but the remote
// composer replaces stock text with a zero-width space. The warning must reach
// the operator (and the submit output) without blocking the job.
func TestScriptPreflightWarnsStockScenesAreCaptionFree(t *testing.T) {
	const payload = `{
  "version": 3,
  "items": [{
    "id": "stock-subs",
    "language": "it",
    "media_mode": "stock_only",
    "source": {"type": "text", "topic": "boxe", "source_text": "testo di prova sufficientemente lungo"},
    "script_params": {"target_words": 150},
    "output": {
      "stock_enabled": "enabled",
      "stock_bindings": [{"asset_id": "asset-stock-1"}],
      "render": {"enabled": true, "subtitles": {"enabled": true, "mode": "burn"}}
    }
  }]
}`
	report := preflightReport{Errors: []string{"unverified in this test"}}
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	collectStockSubtitleWarnings(&env, &report)
	if len(report.Warnings) != 1 {
		t.Fatalf("warnings = %v, want one stock/subtitle warning", report.Warnings)
	}
	for _, want := range []string{"stock-subs", "media_mode=stock_only", "subtitles.enabled=true", "caption-free"} {
		if !strings.Contains(report.Warnings[0], want) {
			t.Fatalf("warning missing %q: %s", want, report.Warnings[0])
		}
	}
}

// TestPreflightAssetCheckCatalogErrorIsNotAVerdict pins that a reader error is
// reported as "not verified", never as a clean asset.
func TestPreflightAssetCheckCatalogErrorIsNotAVerdict(t *testing.T) {
	reader := fakeAssetReader{errs: map[string]error{"clip-ok": errors.New("db closed")}}
	check := preflightAssetCheck(context.Background(), reader,
		scriptpkg.ClipRequirement{ClipID: "clip-ok", NeedSpeech: true})
	if check.OK {
		t.Fatalf("check = %+v, want a failure", check)
	}
	if len(check.Problems) != 1 || !strings.Contains(check.Problems[0], "catalogo non consultabile") {
		t.Fatalf("problems = %v", check.Problems)
	}
}

// TestPreflightAssetCheckRejectsFrameWindowPastPhysicalFrames pins Bug B
// (2026-12-16): a declared window that passes the ±250ms ms-level tolerance
// can still exceed the frames the physical video stream carries (355 frames
// requested vs 353 physical). It must fail in preflight, before the render.
func TestPreflightAssetCheckRejectsFrameWindowPastPhysicalFrames(t *testing.T) {
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-1": {
			ClipID: "clip-1", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 14800, StreamDurationMS: 14708, TextTracks: 1,
			HasLocalFile: true, LocalPath: "/tmp/clip-1.mp4",
		},
	}}
	check := preflightAssetCheck(context.Background(), reader, scriptpkg.ClipRequirement{
		ClipID: "clip-1", StartMS: 0, DurationMS: 14792,
	})
	if check.OK {
		t.Fatal("a window requesting more frames than the physical stream must fail preflight")
	}
	found := false
	for _, problem := range check.Problems {
		if strings.Contains(problem, "CLIP_FRAME_MISMATCH") {
			found = true
		}
	}
	if !found {
		t.Fatalf("problems = %v, want CLIP_FRAME_MISMATCH", check.Problems)
	}
}

func TestPreflightAssetCheckAcceptsFrameExactWindow(t *testing.T) {
	ready := true
	reader := fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-1": {
			ClipID: "clip-1", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY",
			DurationMS: 14800, StreamDurationMS: 14800, TextTracks: 1,
			HasLocalFile: true, LocalPath: "/tmp/clip-1.mp4", VideoAssemblyReady: &ready,
		},
	}}
	check := preflightAssetCheck(context.Background(), reader, scriptpkg.ClipRequirement{
		ClipID: "clip-1", StartMS: 0, DurationMS: 14792,
	})
	if !check.OK {
		t.Fatalf("a frame-exact window must pass preflight: %v", check.Problems)
	}
}
