package downloader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	ytcfg "github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
)

func resetYouTubeInfoCacheForTest(t *testing.T) {
	t.Helper()
	youtubeInfoMu.Lock()
	for k, entry := range youtubeInfoCache {
		delete(youtubeInfoCache, k)
		_ = entry
	}
	youtubeInfoMu.Unlock()
}

// newInfoCacheTestDownloaderCfg isolates the yt-dlp metadata cache under a
// configured StorageConfig.TempPath(), matching production construction.
func newInfoCacheTestDownloaderCfg(t *testing.T, runner ProcessRunner) *YTDLPDownloader {
	t.Helper()
	cfg := &ytcfg.Config{Storage: ytcfg.StorageConfig{DataDir: t.TempDir(), TempDir: "tmp"}}
	return newTestDownloaderCfg(t, cfg, runner)
}

func sectionArgvHas(argv []string, want string) bool {
	for _, a := range argv {
		if a == want {
			return true
		}
	}
	return false
}

// TestDownload_SectionReusesCachedMetadata pins the sectioned-download metadata
// cache: the first sectioned YouTube fetch resolves the video info once
// (--dump-json), every later fetch of the same video loads that JSON
// (--load-info-json) without re-running the ~9s JS-challenge extraction, and a
// failed cached fetch invalidates the entry and retries with live extraction.
func TestDownload_SectionReusesCachedMetadata(t *testing.T) {
	setupTestAllowlist(t)
	resetYouTubeInfoCacheForTest(t)
	t.Setenv(EnvYTDLPMirrorRoot, "off")
	t.Setenv(EnvYTDLPMirrorSections, "off")

	const url = "https://www.youtube.com/watch?v=infoCache01"
	infoJSON := `{"id":"infoCache01","formats":[{"format_id":"137"},{"format_id":"140"}]}`
	runner := &scriptedRunner{script: []scriptedCall{
		{result: &process.Result{ExitCode: 0, Stdout: infoJSON}},     // --dump-json
		{result: &process.Result{ExitCode: 0}},                       // first section (load-info-json)
		{result: &process.Result{ExitCode: 0}},                       // second section (cache hit)
		{err: fmt.Errorf("HTTP Error 403: Forbidden (googlevideo)")}, // stale cached info
		{result: &process.Result{ExitCode: 0}},                       // live retry without cache
		{result: &process.Result{ExitCode: 0, Stdout: infoJSON}},     // next download re-extracts
		{result: &process.Result{ExitCode: 0}},
	}}
	d := newInfoCacheTestDownloaderCfg(t, runner)

	workDir := t.TempDir()
	sectionDownload := func(name string) error {
		out := filepath.Join(workDir, name)
		writeDummyOutputFile(t, out)
		return d.Download(context.Background(), &DownloadRequest{
			URL:                  url,
			OutputPath:           out,
			DownloadSections:     []string{"*00:01:00-00:01:40"},
			ReuseSectionMetadata: true,
		})
	}

	require.NoError(t, sectionDownload("one.mp4"))
	require.Equal(t, 2, runner.calls, "first fetch = metadata dump + section download")
	require.True(t, sectionArgvHas(runner.argv[0], "--dump-json"), "call 1 must resolve metadata: %v", runner.argv[0])
	require.True(t, sectionArgvHas(runner.argv[1], "--load-info-json"), "section fetch must reuse cached metadata: %v", runner.argv[1])
	require.False(t, sectionArgvHas(runner.argv[1], url), "cached-info fetch must not also pass the watch URL: %v", runner.argv[1])

	require.NoError(t, sectionDownload("two.mp4"))
	require.Equal(t, 3, runner.calls, "second fetch must not re-extract metadata")
	require.True(t, sectionArgvHas(runner.argv[2], "--load-info-json"), "second fetch must load cached metadata: %v", runner.argv[2])
	require.False(t, strings.Contains(strings.Join(runner.argv[2], " "), "--dump-json"))

	// Cached info rejected: invalidate and retry live (no dump inside the same
	// call; the live retry carries the watch URL).
	require.NoError(t, sectionDownload("three.mp4"))
	require.Equal(t, 5, runner.calls, "stale cached info must cost one live retry")
	require.True(t, sectionArgvHas(runner.argv[3], "--load-info-json"), "failed attempt used cached metadata: %v", runner.argv[3])
	require.False(t, sectionArgvHas(runner.argv[4], "--load-info-json"), "retry must be a live fetch: %v", runner.argv[4])
	require.True(t, sectionArgvHas(runner.argv[4], url), "live retry must pass the watch URL: %v", runner.argv[4])

	// The invalidation cleared the entry, so the next fetch extracts again.
	require.NoError(t, sectionDownload("four.mp4"))
	require.Equal(t, 7, runner.calls, "invalidated cache must re-extract metadata")
	require.True(t, sectionArgvHas(runner.argv[5], "--dump-json"), "post-invalidation fetch must re-extract: %v", runner.argv[5])
	require.True(t, sectionArgvHas(runner.argv[6], "--load-info-json"), "post-invalidation download uses the fresh cache: %v", runner.argv[6])
}

// TestDownload_SectionWithoutOptInSkipsMetadataCache pins the opt-in boundary:
// a plain DownloadRequest keeps the historical single-invocation argv.
func TestDownload_SectionWithoutOptInSkipsMetadataCache(t *testing.T) {
	setupTestAllowlist(t)
	resetYouTubeInfoCacheForTest(t)
	t.Setenv(EnvYTDLPMirrorRoot, "off")
	t.Setenv(EnvYTDLPMirrorSections, "off")

	runner := &scriptedRunner{script: []scriptedCall{{result: &process.Result{ExitCode: 0}}}}
	d := newInfoCacheTestDownloaderCfg(t, runner)
	out := filepath.Join(t.TempDir(), "clip.mp4")
	writeDummyOutputFile(t, out)

	require.NoError(t, d.Download(context.Background(), &DownloadRequest{
		URL:              "https://www.youtube.com/watch?v=noInfoCache1",
		OutputPath:       out,
		DownloadSections: []string{"*00:01:00-00:01:40"},
	}))
	require.Equal(t, 1, runner.calls)
	require.False(t, sectionArgvHas(runner.argv[0], "--load-info-json"))
	require.False(t, sectionArgvHas(runner.argv[0], "--dump-json"))
}

// TestEnsureYouTubeInfoReusesFreshDiskEntryAcrossRestart pins the disk-level
// reuse: a fresh info JSON from an earlier process (the configured temp root
// persists in production) is returned without running yt-dlp again just because
// the in-memory map is cold.
func TestEnsureYouTubeInfoReusesFreshDiskEntryAcrossRestart(t *testing.T) {
	setupTestAllowlist(t)
	resetYouTubeInfoCacheForTest(t)

	const url = "https://www.youtube.com/watch?v=diskInfo01"
	key := youtubeInfoKey(url, false)
	require.NotEmpty(t, key)
	runner := &scriptedRunner{}
	d := newInfoCacheTestDownloaderCfg(t, runner)
	dest := d.youtubeInfoCachePath(key)
	require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0o750))
	require.NoError(t, os.WriteFile(dest, []byte(`{"id":"diskInfo01","duration":120,"formats":[{"format_id":"137"}]}`), 0o640))
	got, err := d.ensureYouTubeInfo(context.Background(), &DownloadRequest{URL: url})
	require.NoError(t, err)
	require.Equal(t, dest, got)
	require.Zero(t, runner.calls, "fresh disk entry must not trigger a yt-dlp extraction")
}

// TestDownload_RejectsSectionPastSourceEOF pins RJ-03 on the extraction path:
// a window that cannot exist in the published source is rejected after the
// (already required) metadata extraction and before any section download.
func TestDownload_RejectsSectionPastSourceEOF(t *testing.T) {
	setupTestAllowlist(t)
	resetYouTubeInfoCacheForTest(t)
	t.Setenv(EnvYTDLPMirrorRoot, "off")
	t.Setenv(EnvYTDLPMirrorSections, "off")

	const url = "https://www.youtube.com/watch?v=eofCheck01"
	infoJSON := `{"id":"eofCheck01","duration":120,"formats":[{"format_id":"137"}]}`
	runner := &scriptedRunner{script: []scriptedCall{
		{result: &process.Result{ExitCode: 0, Stdout: infoJSON}},
	}}
	d := newInfoCacheTestDownloaderCfg(t, runner)

	err := d.Download(context.Background(), &DownloadRequest{
		URL:                  url,
		OutputPath:           filepath.Join(t.TempDir(), "clip.mp4"),
		DownloadSections:     []string{"*00:02:00-00:02:10"},
		ReuseSectionMetadata: true,
	})
	var eofErr *SectionPastEOFError
	require.ErrorAs(t, err, &eofErr)
	require.Equal(t, 130.0, eofErr.EndSec)
	require.Equal(t, 120.0, eofErr.SourceDurationSec)
	require.Equal(t, 1, runner.calls, "no section download may start for an impossible window")
}

// TestDownload_AllowsSectionAtPublishedEOF pins the boundary: a window ending
// exactly at the published duration is still attempted (the upstream duration
// is rounded, and the post-cut ffprobe gate stays authoritative).
func TestDownload_AllowsSectionAtPublishedEOF(t *testing.T) {
	setupTestAllowlist(t)
	resetYouTubeInfoCacheForTest(t)
	t.Setenv(EnvYTDLPMirrorRoot, "off")
	t.Setenv(EnvYTDLPMirrorSections, "off")

	const url = "https://www.youtube.com/watch?v=eofCheck02"
	infoJSON := `{"id":"eofCheck02","duration":120,"formats":[{"format_id":"137"}]}`
	runner := &scriptedRunner{script: []scriptedCall{
		{result: &process.Result{ExitCode: 0, Stdout: infoJSON}},
		{result: &process.Result{ExitCode: 0}},
	}}
	d := newInfoCacheTestDownloaderCfg(t, runner)
	out := filepath.Join(t.TempDir(), "clip.mp4")
	writeDummyOutputFile(t, out)

	require.NoError(t, d.Download(context.Background(), &DownloadRequest{
		URL:                  url,
		OutputPath:           out,
		DownloadSections:     []string{"*00:01:50-00:02:00"},
		ReuseSectionMetadata: true,
	}))
	require.Equal(t, 2, runner.calls)
	require.True(t, sectionArgvHas(runner.argv[1], "--load-info-json"))
}
