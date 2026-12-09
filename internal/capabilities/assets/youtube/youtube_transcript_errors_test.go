package youtube

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestTranscriptAuthFailureIs503 pins ticket 19: a bot-check/cookie failure
// must not be reported as "no captions" (404). It is an operator-actionable
// 503 with a machine-readable reason.
func TestTranscriptAuthFailureIs503(t *testing.T) {
	fetcher := &stubSubtitleFetcher{
		err: errors.New("subtitles: yt-dlp failed: exit status 1: ERROR: Sign in to confirm you’re not a bot"),
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "auth_required", body["reason"])
	require.Equal(t, false, body["retryable"])
	require.Equal(t, false, body["ok"])
	require.Equal(t, "506AyzC7d-k", body["video_id"])
}

// TestTranscriptGenericAcquisitionFailureIs502 pins the transient class:
// network/parse failures are retryable and must not masquerade as 404.
func TestTranscriptGenericAcquisitionFailureIs502(t *testing.T) {
	fetcher := &stubSubtitleFetcher{err: errors.New("subtitles: fetch: connection reset")}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusBadGateway, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "acquisition_failed", body["reason"])
	require.Equal(t, true, body["retryable"])
}

// TestTranscript404CarriesVideoID keeps the true-absence envelope
// diagnosable without re-parsing the URL.
func TestTranscript404CarriesVideoID(t *testing.T) {
	fetcher := &stubSubtitleFetcher{bundle: nil}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusNotFound, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "506AyzC7d-k", body["video_id"])
	require.Equal(t, "no_captions_on_video", body["reason"])
}
