package downloader

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
)

// YouTube metadata cache for sectioned downloads.
//
// Why: a sectioned yt-dlp call pays a fixed extraction overhead on every
// invocation — webpage, player JS challenge (node), player API JSON — measured
// at ~9.4s per block on this host on 2026-12-21. A 14-segment job spread over
// a long video is 13 separate blocks, so ~2 minutes of pure extraction for
// the SAME video were paid again and again (and every job held the shared
// YouTube IP gate for it). Resolving the video info ONCE per video and passing
// `--load-info-json` to each section fetch cuts that per-block overhead to
// ~2s total (including the ffmpeg copy) with the same download bytes.
//
// Correctness: the info JSON carries direct googlevideo URLs whose signature
// expires after hours (and is bound to the host IP). The entry is valid for a
// short TTL (20 min) — far below the URL lifetime — and is invalidated and
// re-resolved on the first failed download, so a stale or rejected info can
// only cost one retry, never a failed job. Extraction is single-flighted per
// (videoID, cookies) key, so parallel blocks of the same video share one
// extraction instead of multiplying it.

const (
	youtubeInfoTTL          = 20 * time.Minute
	youtubeInfoDumpTimeout  = 2 * time.Minute
	youtubeInfoCacheDirName = "pipelinegen-ytdlp-info"
)

type youtubeInfoEntry struct {
	path      string
	expiresAt time.Time
}

var (
	youtubeInfoMu    sync.Mutex
	youtubeInfoCache = map[string]youtubeInfoEntry{}
	youtubeInfoLocks sync.Map // cache key -> *sync.Mutex
)

func youtubeInfoKey(url string, useCookies bool) string {
	id := youtubeVideoID(url)
	if id == "" {
		return ""
	}
	return fmt.Sprintf("%s|cookies=%t", id, useCookies)
}

// youtubeInfoCachePath resolves the metadata cache under the configured
// StorageConfig.TempPath(), never under a raw os.TempDir() call. Manually
// assembled downloaders (test fixtures) get the canonical default temp root.
func (d *YTDLPDownloader) youtubeInfoCachePath(key string) string {
	keyDigest := digest.SHA256String(key)[:32]
	tempRoot := ""
	if d != nil {
		tempRoot = d.tempPath
	}
	if tempRoot == "" {
		tempRoot = config.StorageConfig{}.TempPath()
	}
	return filepath.Join(tempRoot, youtubeInfoCacheDirName, keyDigest+".json")
}

func youtubeInfoLock(key string) func() {
	actual, _ := youtubeInfoLocks.LoadOrStore(key, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ensureYouTubeInfo returns the path to a fresh `yt-dlp --dump-json` record for
// this video, extracting it once (single-flight) when absent or expired.
func (d *YTDLPDownloader) ensureYouTubeInfo(ctx context.Context, req *DownloadRequest) (string, error) {
	if d == nil || req == nil || d.cmdBuilder == nil || d.path == "" {
		return "", fmt.Errorf("youtube info cache unavailable: downloader not wired")
	}
	key := youtubeInfoKey(req.URL, req.UseCookies)
	if key == "" {
		return "", fmt.Errorf("youtube info cache: not a video URL")
	}
	unlock := youtubeInfoLock(key)
	defer unlock()

	dest := d.youtubeInfoCachePath(key)
	youtubeInfoMu.Lock()
	entry, ok := youtubeInfoCache[key]
	youtubeInfoMu.Unlock()
	if ok && time.Now().Before(entry.expiresAt) {
		if info, err := os.Stat(entry.path); err == nil && info.Size() > 0 {
			return entry.path, nil
		}
	}
	// The entry may survive a process restart (the configured temp root is
	// persistent in production). Reuse a file still inside the TTL instead of paying the ~9s
	// extraction again just because this process's in-memory map is cold.
	if info, statErr := os.Stat(dest); statErr == nil && info.Size() > 0 {
		if age := time.Since(info.ModTime()); age >= 0 && age < youtubeInfoTTL {
			youtubeInfoMu.Lock()
			youtubeInfoCache[key] = youtubeInfoEntry{path: dest, expiresAt: info.ModTime().Add(youtubeInfoTTL)}
			youtubeInfoMu.Unlock()
			return dest, nil
		}
	}

	// CombinedOutput MUST be false: --dump-json writes the JSON to stdout, and
	// with CombinedOutput=true process.Run folds stdout+stderr into Result.Output
	// while Result.Stdout stays empty.
	opts := process.Options{Timeout: youtubeInfoDumpTimeout, CombinedOutput: false}
	result, err := d.runWithClientFallback(ctx, req.URL, opts, func(playerClient string) []string {
		args := []string{"--no-playlist", "--no-warnings"}
		args = append(args, d.cmdBuilder.BaseArgsForClient(req.URL, req.UseCookies, playerClient)...)
		args = append(args, "--dump-json", "--skip-download")
		args = append(args, req.URL)
		return args
	})
	if err != nil {
		if result != nil && strings.TrimSpace(result.Stderr) != "" {
			return "", fmt.Errorf("youtube info extraction: %w (stderr: %s)", err, strings.TrimSpace(result.Stderr))
		}
		return "", fmt.Errorf("youtube info extraction: %w", err)
	}
	if result == nil || strings.TrimSpace(result.Stdout) == "" {
		return "", fmt.Errorf("youtube info extraction returned no JSON")
	}
	raw := strings.TrimSpace(result.Stdout)
	// --dump-json writes one JSON document; if the ladder somehow produced more
	// than one line, keep only the first complete object by validating the
	// first line (yt-dlp writes compact JSON on a single line).
	if nl := strings.IndexByte(raw, '\n'); nl >= 0 {
		raw = raw[:nl]
	}
	var probe struct {
		Formats []json.RawMessage `json:"formats"`
	}
	if err := json.Unmarshal([]byte(raw), &probe); err != nil || len(probe.Formats) == 0 {
		return "", fmt.Errorf("youtube info extraction: invalid or empty JSON (formats=%d, err=%v)", len(probe.Formats), err)
	}

	cacheDir := filepath.Dir(dest)
	if err := os.MkdirAll(cacheDir, 0o750); err != nil {
		return "", fmt.Errorf("youtube info cache mkdir: %w", err)
	}
	sweepYouTubeInfoCacheDir(cacheDir)
	tmp := dest + fmt.Sprintf(".tmp-%d", time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(raw), 0o640); err != nil {
		return "", fmt.Errorf("youtube info cache write: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("youtube info cache rename: %w", err)
	}
	youtubeInfoMu.Lock()
	youtubeInfoCache[key] = youtubeInfoEntry{path: dest, expiresAt: time.Now().Add(youtubeInfoTTL)}
	youtubeInfoMu.Unlock()
	log.Printf("downloader: cached YouTube metadata for %s (section fetches reuse it for %s)", youtubeVideoID(req.URL), youtubeInfoTTL)
	return dest, nil
}

// invalidateYouTubeInfo drops the cached metadata entry (and its file) so the
// caller can retry the section with a live extraction. Best-effort.
func (d *YTDLPDownloader) invalidateYouTubeInfo(key, path string) {
	if key == "" {
		return
	}
	youtubeInfoMu.Lock()
	entry, ok := youtubeInfoCache[key]
	if ok && (path == "" || entry.path == path) {
		delete(youtubeInfoCache, key)
	}
	youtubeInfoMu.Unlock()
	if ok && (path == "" || entry.path == path) {
		_ = os.Remove(entry.path)
	}
}

// sweepYouTubeInfoCacheDir removes metadata files left behind by earlier
// videos/restarts once they are far past the TTL. Entries are ~1 MiB each and
// the configured temp root may be persistent, so without a
// sweep the cache would grow one file per video forever. Best-effort: any
// readdir/remove error is ignored (the cache still works).
func sweepYouTubeInfoCacheDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-3 * youtubeInfoTTL)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".json") && !strings.Contains(name, ".tmp-") {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// sectionEOFSlackSec is the tolerance applied to the metadata duration before
// rejecting a window as impossible. The canonical clip validator also allows
// one second (or 5% of the clip, whichever is larger), so a window that ends
// within this margin of the published duration is still attempted. The 2026-
// 12-20 failures were 2-2.4s short on a 4-11s clip, far beyond this margin.
const sectionEOFSlackSec = 1.0

// SectionPastEOFError is a deterministic rejection: the requested window ends
// after the source duration published by yt-dlp. No network fetch can produce
// the requested seconds, so the caller must fail this segment without retrying
// it (RJ-03 — clip windows beyond EOF).
type SectionPastEOFError struct {
	Section           string
	EndSec            float64
	SourceDurationSec float64
}

func (e *SectionPastEOFError) Error() string {
	return fmt.Sprintf("youtube section %s ends at %.3fs, source duration is %.3fs (tolerance %.1fs)",
		e.Section, e.EndSec, e.SourceDurationSec, sectionEOFSlackSec)
}

// validateSectionsAgainstInfo rejects only windows that cannot exist in the
// source. A missing/zero duration is NOT an error: some yt-dlp info records
// omit it (live streams, partial metadata), and an optimistic rejection there
// would break valid extractions. The caller then falls back to the historical
// path and the ffprobe clip gate remains authoritative.
func validateSectionsAgainstInfo(infoPath string, sections []string) error {
	if infoPath == "" || len(sections) == 0 {
		return nil
	}
	raw, err := os.ReadFile(infoPath)
	if err != nil {
		return nil
	}
	var meta struct {
		Duration float64 `json:"duration"`
	}
	if json.Unmarshal(raw, &meta) != nil || meta.Duration <= 0 {
		return nil
	}
	for _, section := range sections {
		r, ok := parseSectionRange(section)
		if !ok || r.end <= meta.Duration+sectionEOFSlackSec {
			continue
		}
		return &SectionPastEOFError{Section: section, EndSec: r.end, SourceDurationSec: meta.Duration}
	}
	return nil
}
