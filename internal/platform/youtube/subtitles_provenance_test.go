package youtube

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

type provenanceRunner struct {
	dir    string
	id     string
	track  string
	manual bool
	auto   bool
	audio  string
	calls  int
}

func (r *provenanceRunner) Run(_ context.Context, _ string, args []string) (string, string, error) {
	r.calls++
	// Write the VTT only when the requested sub-langs include the track.
	for i, a := range args {
		if a == "--sub-langs" && i+1 < len(args) {
			if args[i+1] != r.track && args[i+1] != "all" {
				return "", "", nil
			}
		}
	}
	if err := os.WriteFile(filepath.Join(r.dir, r.id+"."+r.track+".vtt"), []byte(sampleVTT), 0o644); err != nil {
		return "", "", err
	}
	info := map[string]any{"language": r.audio}
	if r.manual {
		info["subtitles"] = map[string]any{r.track: []any{}}
	}
	if r.auto {
		info["automatic_captions"] = map[string]any{r.track: []any{}}
	}
	raw, _ := json.Marshal(info)
	_ = os.WriteFile(filepath.Join(r.dir, r.id+".info.json"), raw, 0o644)
	return "", "", nil
}

func TestSubtitleProvenanceManualItalianOriginal(t *testing.T) {
	dir := t.TempDir()
	r := &provenanceRunner{dir: dir, id: "506AyzC7d-k", track: "it", manual: true, audio: "it"}
	a := newSubtitleAdapterForTest(t, r, dir, "en")
	b, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "it", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, b)
	assert.Equal(t, "manual_original", b.Provenance)
	assert.True(t, b.IsOriginal)
	assert.Equal(t, detail.TextSourceYouTubeSubtitle, b.SourceType)
	assert.Equal(t, "it", b.LanguageCode)
	assert.FileExists(t, filepath.Join(dir, "506AyzC7d-k.it.vtt.provenance.json"))
	rec, ok := loadSubtitleProvenance(filepath.Join(dir, "506AyzC7d-k.it.vtt"))
	require.True(t, ok)
	assert.Equal(t, 1, rec.Version)
	assert.Equal(t, SubtitleProvenanceManualOriginal, rec.Kind)
}

func TestSubtitleProvenanceNativeAutoOriginal(t *testing.T) {
	dir := t.TempDir()
	r := &provenanceRunner{dir: dir, id: "506AyzC7d-k", track: "it", auto: true, audio: "it"}
	a := newSubtitleAdapterForTest(t, r, dir, "it")
	b, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "it", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, b)
	assert.Equal(t, "auto_original", b.Provenance)
	assert.True(t, b.IsOriginal)
	assert.Equal(t, detail.TextSourceYouTubeAutoCaption, b.SourceType)
}

func TestSubtitleProvenanceAutoTranslatedToRequestedLanguage(t *testing.T) {
	dir := t.TempDir()
	r := &provenanceRunner{dir: dir, id: "506AyzC7d-k", track: "it", auto: true, audio: "en"}
	a := newSubtitleAdapterForTest(t, r, dir, "en")
	b, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "it", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, b)
	assert.Equal(t, "auto_translated", b.Provenance)
	assert.False(t, b.IsOriginal, "a translated auto caption must not claim original")
	assert.Equal(t, "en", b.SourceLanguageCode)
	assert.Equal(t, "it", b.LanguageCode)
}

func TestSubtitleProvenanceEnglishOnlyRejectedForItalianRequest(t *testing.T) {
	dir := t.TempDir()
	r := &provenanceRunner{dir: dir, id: "506AyzC7d-k", track: "en", auto: true, audio: "en"}
	a := newSubtitleAdapterForTest(t, r, dir, "en")
	b, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "it", 0, 0)
	require.NoError(t, err)
	assert.Nil(t, b, "English-only tracks must not answer an explicit Italian request")
}

func TestSubtitleProvenanceEnglishCacheRejectedForItalianRequest(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "506AyzC7d-k.en.vtt"), []byte(sampleVTT), 0o644))
	r := &captureNoneRunner{}
	a := newSubtitleAdapterForTest(t, r, dir, "en")
	b, err := a.FetchSegmentSubtitlesWithLanguage(context.Background(), "506AyzC7d-k", "it", 0, 0)
	require.NoError(t, err)
	assert.Nil(t, b)
}

type captureNoneRunner struct{ calls int }

func (r *captureNoneRunner) Run(_ context.Context, _ string, _ []string) (string, string, error) {
	r.calls++
	return "", "", nil
}

func TestSubtitleProvenanceLegacyCacheWithoutRecord(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "506AyzC7d-k.it.vtt"), []byte(sampleVTT), 0o644))
	r := &captureNoneRunner{}
	a := newSubtitleAdapterForTest(t, r, dir, "it,en")
	b, err := a.FetchSegmentSubtitles(context.Background(), "506AyzC7d-k", 0, 0)
	require.NoError(t, err)
	require.NotNil(t, b)
	assert.Equal(t, "legacy_unknown", b.Provenance)
	assert.False(t, b.IsOriginal)
}

func TestSubtitleLanguageCompatibilityRegionalVariants(t *testing.T) {
	assert.True(t, subtitleLanguageCompatible("it", "it-IT"))
	assert.True(t, subtitleLanguageCompatible("it", "it-CH"))
	assert.True(t, subtitleLanguageCompatible("it-IT", "it"))
	assert.True(t, subtitleLanguageCompatible("it-IT", "it-IT"))
	assert.False(t, subtitleLanguageCompatible("it-IT", "it-CH"))
	assert.False(t, subtitleLanguageCompatible("it", "en"))
	assert.False(t, subtitleLanguageCompatible("it", "fr-FR"))
	assert.False(t, subtitleLanguageCompatible("", "it"))
}
