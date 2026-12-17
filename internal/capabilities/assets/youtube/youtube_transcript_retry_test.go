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
	transcriptRetrySleep = func(context.Context, time.Duration) error { return nil }
}

func withRetryTiming(t *testing.T, backoff []time.Duration, sleep func(context.Context, time.Duration) error) {
	t.Helper()
	oldBackoff, oldSleep := transcriptRetryBackoff, transcriptRetrySleep
	transcriptRetryBackoff, transcriptRetrySleep = backoff, sleep
	t.Cleanup(func() {
		transcriptRetryBackoff, transcriptRetrySleep = oldBackoff, oldSleep
	})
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

func TestTranscriptRetryBackoffScheduleAndAttemptLimit(t *testing.T) {
	var delays []time.Duration
	withRetryTiming(t, []time.Duration{time.Second, 3 * time.Second}, func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	})
	fetcher := &flakySubtitleFetcher{
		failures: 10,
		err:      errors.New("subtitles: yt-dlp failed: timeout"),
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	_, attempts, err := h.fetchTranscriptWithRetry(context.Background(), "vid", "", 0, 0)
	require.Error(t, err)
	require.Equal(t, 3, attempts)
	require.Equal(t, 3, fetcher.calls)
	require.Equal(t, []time.Duration{time.Second, 3 * time.Second}, delays)
}

func TestTranscriptRetryPermanentErrorIsNotRetried(t *testing.T) {
	withRetryTiming(t, []time.Duration{time.Second}, func(context.Context, time.Duration) error {
		t.Fatal("permanent error must not enter backoff")
		return nil
	})
	fetcher := &flakySubtitleFetcher{
		failures: 10,
		err:      errors.New("subtitles: yt-dlp failed: sign in to confirm you are not a bot"),
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	_, attempts, err := h.fetchTranscriptWithRetry(context.Background(), "vid", "", 0, 0)
	require.Error(t, err)
	require.Equal(t, 1, attempts)
	require.Equal(t, 1, fetcher.calls)
	_, _, retryable := classifyTranscriptError(err)
	require.False(t, retryable)
}

func TestTranscriptRetryStopsOnContextCancellationDuringBackoff(t *testing.T) {
	fetcher := &flakySubtitleFetcher{
		failures: 10,
		err:      errors.New("subtitles: yt-dlp failed: timeout"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sleeps := 0
	withRetryTiming(t, []time.Duration{time.Hour}, func(ctx context.Context, _ time.Duration) error {
		sleeps++
		cancel()
		return ctx.Err()
	})
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	_, attempts, err := h.fetchTranscriptWithRetry(ctx, "vid", "", 0, 0)
	require.Error(t, err)
	require.Equal(t, 1, attempts)
	require.Equal(t, 1, fetcher.calls)
	require.Equal(t, 1, sleeps)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}

func TestTranscriptRetryDoesNotFetchWhenContextAlreadyCanceled(t *testing.T) {
	fetcher := &flakySubtitleFetcher{
		failures: 10,
		err:      errors.New("subtitles: yt-dlp failed: timeout"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	withRetryTiming(t, []time.Duration{time.Second}, func(context.Context, time.Duration) error {
		t.Fatal("a canceled request must not back off")
		return nil
	})
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	_, attempts, err := h.fetchTranscriptWithRetry(ctx, "vid", "", 0, 0)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 0, attempts)
	require.Equal(t, 0, fetcher.calls)
}

func TestTranscriptRetrySleepHonorsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err := sleepForTranscriptRetry(ctx, time.Hour)
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(started), time.Second)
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

// TestTranscriptPrefersOriginalWhenRequestedLanguageIsTranslated: with an
// explicit language=it&prefer_original=1 the endpoint accepts only a verified
// original in Italian; an English original is not a valid answer (ticket 01).
func TestTranscriptPrefersOriginalWhenRequestedLanguageIsTranslated(t *testing.T) {
	translation := sampleBundle()
	translation.LanguageCode = "it"
	translation.SourceLanguageCode = "en"
	translation.IsOriginal = false
	original := sampleBundle()
	original.LanguageCode = "en"
	original.SourceLanguageCode = "en"

	fetcher := &translationAwareFetcher{translation: translation, original: original}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k&language=it")

	require.Equal(t, http.StatusNotFound, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "requested_language_missing", body["reason"])
	require.Equal(t, "it", body["requested_language"])
	require.Equal(t, []string{"it", ""}, fetcher.gotLangs)
}

// A verified original in the requested language (even a regional variant) is
// returned as 200 after the retry.
func TestTranscriptAcceptsVerifiedOriginalInRequestedLanguage(t *testing.T) {
	translation := sampleBundle()
	translation.LanguageCode = "it"
	translation.SourceLanguageCode = "en"
	translation.IsOriginal = false
	original := sampleBundle()
	original.LanguageCode = "it-IT"
	original.SourceLanguageCode = "it-IT"
	original.IsOriginal = true
	original.Provenance = "manual_original"

	fetcher := &translationAwareFetcher{translation: translation, original: original}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k&language=it")
	require.Equal(t, http.StatusOK, rec.Code)
	var resp TranscriptResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, "it-IT", resp.Language)
	require.True(t, resp.IsOriginal)
	require.Equal(t, "manual_original", resp.Provenance)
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
