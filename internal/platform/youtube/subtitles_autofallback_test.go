package youtube

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// autoOnlyRunner simulates yt-dlp on a video whose only track is outside the
// configured languages: the configured run writes nothing, the bounded
// --sub-langs all run writes the auto caption.
type autoOnlyRunner struct {
	cacheDir string
	videoID  string
	lang     string
	calls    int
	argvs    [][]string
}

func (r *autoOnlyRunner) Run(_ context.Context, _ string, args []string) (string, string, error) {
	r.calls++
	r.argvs = append(r.argvs, append([]string(nil), args...))
	if !containsArg(args, "all") {
		return "", "", nil
	}
	p := filepath.Join(r.cacheDir, r.videoID+"."+r.lang+".vtt")
	if err := os.WriteFile(p, []byte(sampleVTT), 0o644); err != nil {
		return "", "", err
	}
	return "", "", nil
}

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// TestTranscriptFallsBackToAutoCaptions: configured language misses, the ONE
// bounded auto attempt lands the track, and the bundle says auto_caption — not
// youtube_subtitle (which would claim a manual track) and not whisper.
func TestTranscriptFallsBackToAutoCaptions(t *testing.T) {
	dir := t.TempDir()
	runner := &autoOnlyRunner{cacheDir: dir, videoID: "506AyzC7d-k", lang: "it"}
	a := newSubtitleAdapterForTest(t, runner, dir, "en")

	bundle, err := a.FetchSegmentSubtitles(context.Background(), "506AyzC7d-k", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, bundle)
	require.Equal(t, detail.TextSourceYouTubeAutoCaption, bundle.SourceType)
	require.Equal(t, "it", bundle.LanguageCode)
	require.NotEmpty(t, bundle.Cues)
	require.Equal(t, "yt-dlp:auto-fallback", bundle.Provider)

	require.Equal(t, 2, runner.calls, "exactly one fallback attempt")
	fallback := runner.argvs[1]
	require.True(t, containsArg(fallback, "--write-auto-subs"))
	require.False(t, containsArg(fallback, "--write-subs"), "the fallback must not fetch manual tracks again")
	require.True(t, containsArg(fallback, "--sub-langs"))
	require.True(t, containsArg(fallback, "all"))
	require.True(t, containsArg(fallback, "10"), "the fallback must be bounded to 10 files")
}

// TestTranscriptDoesNotDownloadWhenManualTrackExists is the fast path: a
// configured cached VTT is used with zero yt-dlp calls and keeps the manual
// provenance.
func TestTranscriptDoesNotDownloadWhenManualTrackExists(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "506AyzC7d-k.it.vtt"), []byte(sampleVTT), 0o644))
	runner := &subtitleCaptureRunner{}
	a := newSubtitleAdapterForTest(t, runner, dir, "it,en")

	bundle, err := a.FetchSegmentSubtitles(context.Background(), "506AyzC7d-k", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, bundle)
	require.Equal(t, detail.TextSourceYouTubeSubtitle, bundle.SourceType)
	require.Equal(t, 0, runner.calls)
}

// TestTranscriptPrefersRequestedLanguage: ?language=en wins over the configured
// it order, without any download because both tracks are cached.
func TestTranscriptPrefersRequestedLanguage(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "506AyzC7d-k.it.vtt"), []byte(sampleVTT), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "506AyzC7d-k.en.vtt"), []byte(sampleVTT), 0o644))
	runner := &subtitleCaptureRunner{}
	a := newSubtitleAdapterForTest(t, runner, dir, "it")

	bundle, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "en", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, bundle)
	require.Equal(t, "en", bundle.LanguageCode)
	require.Equal(t, 0, runner.calls)
}

func TestAvailableSubtitleLanguagesListsCodes(t *testing.T) {
	runner := &subtitleCaptureRunner{stdout: strings.Join([]string{
		"Available automatic captions for 506AyzC7d-k:",
		"Language  Name    Formats",
		"it        Italian vtt, ttml",
		"en        English vtt",
		"Available subtitles for 506AyzC7d-k:",
		"fr        French  vtt",
	}, "\n")}
	a := newSubtitleAdapterForTest(t, runner, t.TempDir(), "it")

	langs := a.AvailableSubtitleLanguages(context.Background(), "https://youtu.be/506AyzC7d-k")
	require.Equal(t, []string{"en", "fr", "it"}, langs)
}

func TestAvailableSubtitleLanguagesIsBestEffort(t *testing.T) {
	a := newSubtitleAdapterForTest(t, &subtitleCaptureRunner{err: os.ErrDeadlineExceeded}, t.TempDir(), "it")
	require.Empty(t, a.AvailableSubtitleLanguages(context.Background(), "https://youtu.be/506AyzC7d-k"))
}
