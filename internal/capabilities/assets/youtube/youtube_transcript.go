package youtube

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/pkg/apiutil"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// transcriptWindow echoes the requested [start, end] window back to the
// caller (0/0 = whole asset/video; the values ride the cue slice semantics of
// the source fetcher).
type transcriptWindow struct {
	StartSec int `json:"start_sec"`
	EndSec   int `json:"end_sec"`
}

// transcriptLanguageSource is the optional adapter surface that honours the
// caller's ?language= before the configured preference. It stays out of the
// shared SubtitleFetcher port so existing fakes do not need a new method.
type transcriptLanguageSource interface {
	FetchSegmentSubtitlesWithLanguage(ctx context.Context, videoID, language string, startSec, endSec int) (*detail.ResolvedTextBundle, error)
}

// subtitleLanguageLister is the optional diagnostic surface for the 404 body.
type subtitleLanguageLister interface {
	AvailableSubtitleLanguages(ctx context.Context, videoURL string) []string
}

// TranscriptResponse is the wire shape of GET /api/clips/transcript.
// It is a pure projection of detail.ResolvedTextBundle — no acquisition
// logic lives at the transport layer.
//
// Exactly one of VideoID (url=...) or AssetID (asset_id=...) is set. The
// asset path is the non-YouTube fallback: READY text track first, streaming
// Whisper ASR when no track exists.
type TranscriptResponse struct {
	OK             bool              `json:"ok"`
	VideoID        string            `json:"video_id,omitempty"`
	AssetID        string            `json:"asset_id,omitempty"`
	Language       string            `json:"language"`
	SourceLanguage string            `json:"source_language,omitempty"`
	SourceType     string            `json:"source_type"`
	IsOriginal     bool              `json:"is_original"`
	Translated     bool              `json:"translated"`
	Provenance     string            `json:"provenance,omitempty"`
	Attempts       int               `json:"attempts,omitempty"`
	Provider       string            `json:"provider,omitempty"`
	Text           string            `json:"text"`
	Cues           []detail.TimedCue `json:"cues"`
	CueCount       int               `json:"cue_count"`
	Window         transcriptWindow  `json:"window"`
}

// transcriptRetryBackoff is the retry budget for transient acquisition
// failures (ticket 03, 2026-12-16). Tests reset it to nil to run without
// sleeping.
var transcriptRetryBackoff = []time.Duration{time.Second, 3 * time.Second}

// transcriptRetrySleep is injectable for tests and honors context
// cancellation while waiting between attempts.
var transcriptRetrySleep = sleepForTranscriptRetry

func sleepForTranscriptRetry(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func normalizeTranscriptLang(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(value, "_", "-")))
}

// transcriptLanguageCompatible mirrors platform/youtube BCP-47 matching:
// "it" matches "it", "it-IT", "it-CH"; "it-IT" matches "it"/"it-IT" but not
// "it-CH"; different primary subtags never match.
func transcriptLanguageCompatible(expected, actual string) bool {
	exp := normalizeTranscriptLang(expected)
	act := normalizeTranscriptLang(actual)
	if exp == "" || act == "" {
		return false
	}
	if exp == act {
		return true
	}
	eb, er, _ := strings.Cut(exp, "-")
	ab, ar, _ := strings.Cut(act, "-")
	if eb != ab {
		return false
	}
	if er == "" || ar == "" {
		return true
	}
	return er == ar
}

func parsePreferOriginal(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// fetchTranscriptWithRetry calls the subtitle source with retry/backoff on
// retryable (transient acquisition) errors and returns the attempt count.
func (h *YouTubeClipHandler) fetchTranscriptWithRetry(ctx context.Context, videoID, language string, startSec, endSec int) (*detail.ResolvedTextBundle, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	var withLang transcriptLanguageSource
	if language != "" {
		withLang, _ = h.transcript.(transcriptLanguageSource)
	}
	attempts := 0
	for i := 0; ; i++ {
		attempts++
		var bundle *detail.ResolvedTextBundle
		var err error
		if language != "" && withLang != nil {
			bundle, err = withLang.FetchSegmentSubtitlesWithLanguage(ctx, videoID, language, startSec, endSec)
		} else {
			bundle, err = h.transcript.FetchSegmentSubtitles(ctx, videoID, startSec, endSec)
		}
		if err == nil {
			return bundle, attempts, nil
		}
		_, _, retryable := classifyTranscriptError(err)
		if !retryable || i >= len(transcriptRetryBackoff) {
			return nil, attempts, err
		}
		if ctx.Err() != nil {
			return nil, attempts, err
		}
		delay := transcriptRetryBackoff[i]
		if delay > 0 {
			if sleepErr := transcriptRetrySleep(ctx, delay); sleepErr != nil {
				return nil, attempts, err
			}
		}
	}
}

// GetTranscript answers GET /api/clips/transcript.
//
//   - ?url=https://youtube...&start=&end= — the YouTube transcript-as-a-service
//     surface (yt-dlp --skip-download + canonical VTT parser).
//   - ?asset_id=cliprender_...&language=&start=&end= — a canonical media asset:
//     reuse a READY text track, otherwise materialize the asset and run the
//     same streaming Whisper resolver as clip.render.
//
// Status contract: 400 malformed/missing source, 503 port not wired
// (fail-closed), 404 no usable transcript, 500 acquisition/materialization/ASR
// failure. A silent 200 with empty text is never returned.
func (h *YouTubeClipHandler) GetTranscript(c *gin.Context) {
	startSec, endSec := transcriptWindowFromQuery(c)

	assetID := strings.TrimSpace(c.Query("asset_id"))
	if assetID != "" {
		h.getAssetTranscript(c, assetID, startSec, endSec)
		return
	}

	videoURL := strings.TrimSpace(c.Query("url"))
	if videoURL == "" {
		apiutil.BadRequest(c, "url or asset_id parameter is required")
		return
	}
	videoID, err := urlutil.ExtractVideoID(videoURL)
	if err != nil || videoID == "" {
		apiutil.BadRequest(c, "url is not a recognizable YouTube URL")
		return
	}

	if h.transcript == nil {
		apiutil.Error(c, http.StatusServiceUnavailable, "transcript source not wired (subtitle fetcher unavailable)")
		return
	}

	language := strings.TrimSpace(c.Query("language"))
	preferOriginal := parsePreferOriginal(c.Query("prefer_original"))
	bundle, attempts, err := h.fetchTranscriptWithRetry(c.Request.Context(), videoID, language, startSec, endSec)
	if err == nil && bundle != nil && !bundle.IsEmpty() && language != "" &&
		preferOriginal && !(bundle.IsOriginal && transcriptLanguageCompatible(language, bundle.LanguageCode)) {
		// The requested language produced a translation or an unverified
		// original: try the original track, but accept it only when it is a
		// verified original in the requested language (ticket 01).
		origBundle, origAttempts, origErr := h.fetchTranscriptWithRetry(
			c.Request.Context(), videoID, "", startSec, endSec)
		attempts += origAttempts
		if origErr == nil && origBundle != nil && !origBundle.IsEmpty() &&
			origBundle.IsOriginal && transcriptLanguageCompatible(language, origBundle.LanguageCode) {
			bundle = origBundle
		}
	}
	if err == nil && bundle != nil && !bundle.IsEmpty() && language != "" &&
		!transcriptLanguageCompatible(language, bundle.LanguageCode) {
		// A track in a different language is not an answer for an explicit
		// language request: structured 404 requested_language_missing.
		h.transcriptNotFound(c, videoID, videoURL, language, attempts)
		return
	}
	if err == nil && bundle != nil && !bundle.IsEmpty() && language != "" &&
		preferOriginal && !(bundle.IsOriginal && transcriptLanguageCompatible(language, bundle.LanguageCode)) {
		h.transcriptNotFound(c, videoID, videoURL, language, attempts)
		return
	}
	if err != nil {
		// An acquisition failure is not "no captions": surface it with a
		// typed reason so the operator knows whether to refresh cookies or
		// retry (ticket 19) and a structured error_class/attempts (ticket 03).
		status, reason, retryable := classifyTranscriptError(err)
		msg := err.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		c.JSON(status, gin.H{
			"ok":          false,
			"error":       msg,
			"reason":      reason,
			"error_class": classifyTranscriptErrorClass(err, status),
			"http_status": status,
			"attempts":    attempts,
			"retryable":   retryable,
			"video_id":    videoID,
		})
		return
	}
	if bundle == nil || bundle.IsEmpty() {
		h.transcriptNotFound(c, videoID, videoURL, language, attempts)
		return
	}

	apiutil.OK(c, newTranscriptResponse("", videoID, bundle, startSec, endSec, attempts))
}

// transcriptNotFound is a diagnostic 404: it names what was asked for and
// which subtitle languages the video actually has, instead of the old generic
// "no captions on the configured languages" that pushed the caller into
// workarounds (ticket 16, P2-8).
func (h *YouTubeClipHandler) transcriptNotFound(c *gin.Context, videoID, videoURL, requestedLanguage string, attempts int) {
	reason := "no_captions_on_video"
	if requestedLanguage != "" {
		reason = "requested_language_missing"
	}
	if attempts < 1 {
		attempts = 1
	}
	body := gin.H{
		"ok":          false,
		"error":       "no transcript available for this video",
		"video_id":    videoID,
		"error_class": "SUBTITLES_UNAVAILABLE",
		"http_status": http.StatusNotFound,
		"attempts":    attempts,
		"retryable":   false,
	}
	if lister, ok := h.transcript.(subtitleLanguageLister); ok {
		if langs := lister.AvailableSubtitleLanguages(c.Request.Context(), videoURL); len(langs) > 0 {
			body["available_subtitle_languages"] = langs
			if requestedLanguage != "" {
				reason = "requested_language_missing"
			} else {
				reason = "configured_languages_missing"
			}
		}
	}
	if requestedLanguage != "" {
		body["requested_language"] = requestedLanguage
	}
	body["reason"] = reason
	c.JSON(http.StatusNotFound, body)
}

// classifyTranscriptError maps the acquisition failure to an actionable HTTP
// status. Auth/bot-check is 503 (operator action: refresh cookies), every
// other acquisition failure is 502 (transient/retryable). A 404 is reserved
// for a real absence of captions.
func classifyTranscriptError(err error) (status int, reason string, retryable bool) {
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "sign in to confirm") ||
		strings.Contains(low, "not a bot") ||
		strings.Contains(low, "auth required") ||
		strings.Contains(low, "n challenge") {
		return http.StatusServiceUnavailable, "auth_required", false
	}
	return http.StatusBadGateway, "acquisition_failed", true
}

// classifyTranscriptErrorClass maps the failure to the stable machine class
// documented in ticket 03.
func classifyTranscriptErrorClass(err error, status int) string {
	low := strings.ToLower(err.Error())
	if status == http.StatusServiceUnavailable || strings.Contains(low, "sign in to confirm") ||
		strings.Contains(low, "not a bot") || strings.Contains(low, "auth required") ||
		strings.Contains(low, "n challenge") {
		return "YTDLP_BOT_CHECK"
	}
	if strings.Contains(low, "timeout") || strings.Contains(low, "deadline") {
		return "YTDLP_TIMEOUT"
	}
	if strings.Contains(low, "no subtitles") || strings.Contains(low, "no captions") ||
		strings.Contains(low, "no automatic captions") {
		return "SUBTITLES_UNAVAILABLE"
	}
	if status == http.StatusBadGateway {
		return "YTDLP_BAD_RESPONSE"
	}
	return "TRANSCRIPT_INTERNAL"
}

// getAssetTranscript is the non-YouTube path: it never pretends a non-YouTube
// asset is a YouTube video, and it fails closed when the asset resolver is not
// wired. Language is optional; when omitted the resolver prefers the original
// READY track and otherwise lets Whisper detect it.
func (h *YouTubeClipHandler) getAssetTranscript(c *gin.Context, assetID string, startSec, endSec int) {
	if h.assetTranscript == nil {
		apiutil.Error(c, http.StatusServiceUnavailable, "asset transcript source not wired (text track/ASR unavailable)")
		return
	}
	language := strings.TrimSpace(c.Query("language"))
	bundle, found, err := h.assetTranscript.FetchAssetTranscript(c.Request.Context(), assetID, language, startSec, endSec)
	if err != nil {
		apiutil.InternalError(c, err)
		return
	}
	if !found || bundle == nil || bundle.IsEmpty() {
		apiutil.NotFound(c, "no transcript available for this asset (no READY text track and ASR found no speech)")
		return
	}
	apiutil.OK(c, newTranscriptResponse(assetID, "", bundle, startSec, endSec, 1))
}

func transcriptWindowFromQuery(c *gin.Context) (int, int) {
	startSec, _ := strconv.Atoi(c.Query("start"))
	endSec, _ := strconv.Atoi(c.Query("end"))
	if startSec < 0 {
		startSec = 0
	}
	if endSec < 0 {
		endSec = 0
	}
	return startSec, endSec
}

func newTranscriptResponse(assetID, videoID string, bundle *detail.ResolvedTextBundle, startSec, endSec, attempts int) TranscriptResponse {
	return TranscriptResponse{
		OK:             true,
		VideoID:        videoID,
		AssetID:        assetID,
		Language:       bundle.LanguageCode,
		SourceLanguage: bundle.SourceLanguageCode,
		SourceType:     string(bundle.SourceType),
		IsOriginal:     bundle.IsOriginal,
		Translated:     !bundle.IsOriginal,
		Provenance:     bundle.Provenance,
		Attempts:       attempts,
		Provider:       bundle.Provider,
		Text:           bundle.PlainText,
		Cues:           bundle.Cues,
		CueCount:       len(bundle.Cues),
		Window:         transcriptWindow{StartSec: startSec, EndSec: endSec},
	}
}
