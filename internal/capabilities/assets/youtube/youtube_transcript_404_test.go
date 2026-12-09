package youtube

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// diagnosingTranscriptFetcher answers the empty bundle and exposes the
// optional diagnostic + requested-language surfaces.
type diagnosingTranscriptFetcher struct {
	stubSubtitleFetcher
	available []string
	gotLang   string
}

func (d *diagnosingTranscriptFetcher) AvailableSubtitleLanguages(_ context.Context, _ string) []string {
	return d.available
}

func (d *diagnosingTranscriptFetcher) FetchSegmentSubtitlesWithLanguage(_ context.Context, videoID, language string, startSec, endSec int) (*detail.ResolvedTextBundle, error) {
	d.gotLang = language
	d.calls++
	return d.bundle, d.err
}

func TestTranscript404ListsAvailableLanguages(t *testing.T) {
	fetcher := &diagnosingTranscriptFetcher{
		stubSubtitleFetcher: stubSubtitleFetcher{bundle: &detail.ResolvedTextBundle{}},
		available:           []string{"en", "it"},
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k")

	require.Equal(t, http.StatusNotFound, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, []any{"en", "it"}, body["available_subtitle_languages"])
	require.Equal(t, "configured_languages_missing", body["reason"])
	require.Equal(t, false, body["ok"])
}

func TestTranscriptRequestedLanguageIsForwarded(t *testing.T) {
	fetcher := &diagnosingTranscriptFetcher{
		stubSubtitleFetcher: stubSubtitleFetcher{bundle: &detail.ResolvedTextBundle{
			LanguageCode: "it", PlainText: "ciao", Cues: []detail.TimedCue{{StartMs: 0, EndMs: 1000, Text: "ciao"}},
			SourceType: detail.TextSourceYouTubeAutoCaption, IsOriginal: true,
		}},
	}
	h := NewYouTubeClipHandler(&recordingYouTubeClipService{}, zap.NewNop(), nil, nil, nil, nil, nil, nil)
	h.transcript = fetcher

	rec := invokeGetTranscript(t, h, "/api/clips/transcript?url=https%3A%2F%2Fyoutu.be%2F506AyzC7d-k&language=it")

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "it", fetcher.gotLang)
	require.Contains(t, rec.Body.String(), `"source_type":"auto_caption"`)
}
