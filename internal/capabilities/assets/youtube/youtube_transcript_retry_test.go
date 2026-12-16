package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

func init() {
	// Unit tests exercise retry logic without real backoff sleeps.
	transcriptRetryBackoff = []time.Duration{0, 0}
	transcriptRetrySleep = func(_ time.Duration) {}
}

type flakySubtitleFetcher struct {
	failures int
	calls    int
	bundle   *detail.ResolvedTextBundle
	err      error
}

func (f *flakySubtitleFetcher) SliceSubtitles(_ context.Context, _ string, _, _ int, _ string) error {
	return nil
}

func (f *flakySubtitleFetcher) FetchSegmentSubtitles(_ context.Context, _ string, _, _ int) (*detail.ResolvedTextBundle, error) {
	f.calls++
	if f.calls <= f.failures {
		return nil, f.err
	}
	return f.bundle, nil
}

func sampleBundle() *detail.ResolvedTextBundle {
	return &detail.ResolvedTextBundle{
		LanguageCode:       "en",
		SourceLanguageCode: "en",
		SourceType:         detail.TextSourceYouTubeSubtitle,
		IsOriginal:         true,
		Provider:           "yt-dlp",
		PlainText:          "hello world",
		Cues:               []detail.TimedCue{{StartMs: 0, EndMs: 1000, Text: "hello world"}},
	}
}

// TestTranscriptRetriesTransientThenSucceeds: two 502-class failures then a
// success must return 200 and report attempts=3 (ticket 03).
func TestTranscriptRetriesTransientThenSucceeds(t *testing.T) {
	old := transcriptRetryBackoff
	transcriptRetryBackoff = []time.Duration{0, 0}
	defer func() { transcriptRetryBackoff = old }()

	fetcher := &flakySubtitleFetcher{
		failures: 2,
		err:      errors.New("subtitles: yt-dlp failed: connection reset"),
		bundle:   sampleBundle(),
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 3, fetcher.calls)
	var resp TranscriptResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.OK)
	require.Equal(t, 3, resp.Attempts)
}

// TestTranscriptExhaustedRetriesReturnStructuredError pins error_class,
// attempts, http_status and retryable on the failure envelope.
func TestTranscriptExhaustedRetriesReturnStructuredError(t *testing.T) {
	fetcher := &flakySubtitleFetcher{
		failures: 10,
		err:      errors.New("subtitles: yt-dlp failed: timeout"),
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.Equal(t, 3, fetcher.calls)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, false, body["ok"])
	require.Equal(t, "YTDLP_TIMEOUT", body["error_class"])
	require.Equal(t, float64(502), body["http_status"])
	require.Equal(t, float64(3), body["attempts"])
	require.Equal(t, true, body["retryable"])
}

// TestTranscript404StructuredError: a genuine absence of captions has
// error_class SUBTITLES_UNAVAILABLE, attempts 1 and retryable false.
func TestTranscript404StructuredError(t *testing.T) {
	fetcher := &stubSubtitleFetcher{bundle: &detail.ResolvedTextBundle{}}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusNotFound, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "SUBTITLES_UNAVAILABLE", body["error_class"])
	require.Equal(t, float64(404), body["http_status"])
	require.Equal(t, float64(1), body["attempts"])
	require.Equal(t, false, body["retryable"])
}

type translationAwareFetcher struct {
	calls       int
	gotLangs    []string
	translation *detail.ResolvedTextBundle
	original    *detail.ResolvedTextBundle
}

func (f *translationAwareFetcher) SliceSubtitles(_ context.Context, _ string, _, _ int, _ string) error {
	return nil
}

func (f *translationAwareFetcher) FetchSegmentSubtitles(_ context.Context, _ string, _, _ int) (*detail.ResolvedTextBundle, error) {
	f.calls++
	f.gotLangs = append(f.gotLangs, "")
	return f.original, nil
}

func (f *translationAwareFetcher) FetchSegmentSubtitlesWithLanguage(_ context.Context, _, language string, _, _ int) (*detail.ResolvedTextBundle, error) {
	f.calls++
	f.gotLangs = append(f.gotLangs, language)
	return f.translation, nil
}

// TestTranscriptPrefersOriginalWhenRequestedLanguageIsTranslated: ticket 09.
func TestTranscriptPrefersOriginalWhenRequestedLanguageIsTranslated(t *testing.T) {
	translation := sampleBundle()
	translation.LanguageCode = "it"
	translation.SourceLanguageCode = "en"
	translation.IsOriginal = false
	original := sampleBundle()

	fetcher := &translationAwareFetcher{translation: translation, original: original}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k&language=it")

	require.Equal(t, http.StatusOK, rec.Code)
	var resp TranscriptResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, "en", resp.Language)
	require.True(t, resp.IsOriginal)
	require.False(t, resp.Translated)
	require.Equal(t, []string{"it", ""}, fetcher.gotLangs)
}

// TestTranscriptMarksTranslatedWhenPreferOriginalDisabled: when the caller
// forces prefer_original=0 (or no original exists), the response is honest
// about being a translation.
func TestTranscriptMarksTranslatedWhenPreferOriginalDisabled(t *testing.T) {
	translation := sampleBundle()
	translation.LanguageCode = "it"
	translation.SourceLanguageCode = "en"
	translation.IsOriginal = false
	original := sampleBundle()
	fetcher := &translationAwareFetcher{translation: translation, original: original}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k&language=it&prefer_original=0")

	require.Equal(t, http.StatusOK, rec.Code)
	var resp TranscriptResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.False(t, resp.IsOriginal)
	require.True(t, resp.Translated)
	require.Equal(t, []string{"it"}, fetcher.gotLangs)
}
