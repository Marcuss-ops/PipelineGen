// internal/platform/downloader/mirror_sections.go —
//
// Section-via-mirror (October 2026 GPU cutover, plan A of
// YOUTUBE-EXTRACTION-PROBLEMS-2026-10-14.md §5).
//
// Problem: every --download-sections fetch re-downloads its window from the
// network (~130 MB per 600s block at ~9.3 MB/min) and re-pays a software
// AV1 decode + re-encode. Twenty-six contiguous blocks of one video fetched
// ~3.4 GB with wide overlaps, and every retry re-fetched the same bytes —
// while PIPELINEGEN_YTDLP_MIRROR_ROOT stayed empty because sectioned
// requests were explicitly excluded from mirroring.
//
// Fix: when mirroring is enabled, a sectioned request first ensures ONE
// full-source fetch per video (single-flighted, content-addressed, reused by
// every later window of the same video) and then cuts each window LOCALLY
// with ffmpeg (NVENC when available, libx264 fallback). The network is
// touched once per video instead of once per window, and retries never
// re-download anything.
//
// Fail-soft by design: any parse/fetch/cut failure returns ok=false and the
// caller falls through to the pre-existing per-section network path. A
// mirror optimization must never fail an extraction.
package downloader

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
)

// EnvYTDLPMirrorSections gates the section-via-mirror path
// (PIPELINEGEN_YTDLP_MIRROR_SECTIONS). Default is ON whenever the mirror
// root is configured; the literal value "off" restores the legacy
// per-section network behaviour without disabling full-source mirroring.
const EnvYTDLPMirrorSections = "PIPELINEGEN_YTDLP_MIRROR_SECTIONS"

// mirrorSectionsEnabled reports whether sectioned requests may be served
// from a mirrored full source. Mirroring itself stays opt-in via
// PIPELINEGEN_YTDLP_MIRROR_ROOT (see ytdlp_mirror.go).
func mirrorSectionsEnabled() bool {
	root := strings.TrimSpace(os.Getenv(EnvYTDLPMirrorRoot))
	if root == "" || strings.EqualFold(root, "off") {
		return false
	}
	if v := strings.TrimSpace(os.Getenv(EnvYTDLPMirrorSections)); strings.EqualFold(v, "off") {
		return false
	}
	return true
}

// sectionRange is one parsed --download-sections window in absolute source
// seconds: cutting [start,end) from the mirrored full source publishes
// exactly the window the network path would have fetched.
type sectionRange struct {
	start, end float64
}

// parseSectionRange parses a yt-dlp --download-sections value of the form
// "*START-END" (the "*" prefix selects an absolute time range; see
// sectionDownloadString in the youtube usecase and SanitizeTimestamp for the
// allowed alphabet). Each bound accepts SS[.frac], MM:SS[.frac] or
// HH:MM:SS[.frac]. ok=false means "unparseable — use the network path".
func parseSectionRange(s string) (r sectionRange, ok bool) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, "*")
	sep := strings.LastIndex(t, "-")
	if sep < 0 {
		return sectionRange{}, false
	}
	start, ok1 := parseSectionTimestamp(t[:sep])
	end, ok2 := parseSectionTimestamp(t[sep+1:])
	if !ok1 || !ok2 || end <= start || start < 0 {
		return sectionRange{}, false
	}
	return sectionRange{start: start, end: end}, true
}

// parseSectionTimestamp parses one SS / MM:SS / HH:MM:SS bound.
func parseSectionTimestamp(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, false
	}
	var total float64
	for _, p := range parts {
		if p == "" {
			return 0, false
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || v < 0 || v >= 360000 {
			return 0, false
		}
		total = total*60 + v
	}
	return total, true
}

// fullSourceFormatSignature is the mirror-key signature for the canonical
// full-source fetch backing section cuts: the SECTION format argument (both
// callers are section requests, so the avc1 → vp09 → any preference applies
// to the mirrored source too) plus the caller's format override and merge
// policy, so two requests that would produce different bytes never share a
// full-source entry.
func (d *YTDLPDownloader) fullSourceFormatSignature(formatOverride, mergeFormat string) string {
	parts := append([]string{}, d.cmdBuilder.SectionFormatArg(true)...)
	parts = append(parts, formatOverride, mergeFormat)
	return strings.Join(parts, "\x1f")
}

// mirrorFullSourceEntry validates the cached full-source entry for key and
// returns its path. ok=false means "no usable entry; fetch from network".
func mirrorFullSourceEntry(root, key string) (entry string, ok bool) {
	metaPath := filepath.Join(root, key+".json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return "", false
	}
	var meta mirrorEntryMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.Ext == "" || meta.Size <= 0 {
		_ = os.Remove(metaPath)
		return "", false
	}
	entry = filepath.Join(root, key+"."+meta.Ext)
	info, err := os.Stat(entry)
	if err != nil || info.Size() != meta.Size {
		_ = os.Remove(entry)
		_ = os.Remove(metaPath)
		return "", false
	}
	return entry, true
}

// cleanupFetchArtifacts removes the temporary .fetch-<key> outputs of one
// mirror fetch: the .fetch-<key>.<ext> twin after a successful store, and
// any .part/.ytdl debris after a failed one. The glob is keyed on the full
// 32-char content key so it can never touch another video's files. Failures
// are ignored: this is hygiene, never delivery.
func cleanupFetchArtifacts(root, key string) {
	if root == "" || key == "" {
		return
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".fetch-"+key+".*"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}

// ffmpegPath resolves the ffmpeg binary for local section cuts.
func ffmpegPath() string {
	if p := strings.TrimSpace(os.Getenv("FFMPEG_PATH")); p != "" {
		return p
	}
	return "ffmpeg"
}

// ffprobePath resolves the ffprobe used to certify a local cut's avcC. When
// ffmpeg is configured by absolute path, its sibling ffprobe is preferred (the
// two binaries of one build share demuxers/parsers), but only if that file
// actually exists: a sibling miss must degrade to PATH instead of failing the
// probe — a failed probe silently sends every window of the video back to the
// slow per-section network path.
func ffprobePath(ffmpeg string) string {
	if strings.ContainsRune(ffmpeg, filepath.Separator) {
		sibling := filepath.Join(filepath.Dir(ffmpeg), "ffprobe")
		if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
			return sibling
		}
	}
	return "ffprobe"
}

// EnvNVENCPreset is the operator knob for the NVENC speed/quality tradeoff
// on local section cuts (PIPELINEGEN_YTDLP_NVENC_PRESET). NVENC presets run
// p1 (fastest) .. p7 (slowest/best); p1 is the default because a section cut
// is an intermediate artifact that the canonical CutAndNormalize re-encodes
// downstream — cut speed dominates, cut fidelity does not. Values outside
// p1..p7 (or garbage) fall back to p1 so a typo can never fail a cut.
const EnvNVENCPreset = "PIPELINEGEN_YTDLP_NVENC_PRESET"

// nvencPreset resolves the NVENC -preset value for local section cuts.
func nvencPreset() string {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(EnvNVENCPreset)))
	if len(raw) == 2 && raw[0] == 'p' && raw[1] >= '1' && raw[1] <= '7' {
		return raw
	}
	return "p1"
}

// ensureFullSourceCached returns the local path of the mirrored full source
// for videoID, fetching it once (single-flighted per key) on a miss. The
// fetch reuses the SECTION path's argv — the avc1 → vp09 → any preference,
// fragment concurrency, and aria2c acceleration — so the mirrored bytes do
// not reintroduce the AV1 software decode the section selector exists to
// avoid during the local cut. Failures are returned; the caller degrades to
// the per-section network path.
//
// useCookies mirrors the caller's cookie policy (stock sets it on every
// request): a cookie-gated video must fetch its full source WITH cookies,
// otherwise the mirror fetch fails and every window of that video pays the
// slow per-section network path forever without ever populating the cache.
// The cache key is unchanged — cookies never alter the produced bytes.
func (d *YTDLPDownloader) ensureFullSourceCached(ctx context.Context, videoURL, videoID, formatOverride, mergeFormat string, useCookies bool, timeout time.Duration) (string, error) {
	root, ok := d.mirrorRoot()
	if !ok || videoID == "" {
		return "", fmt.Errorf("mirror unavailable")
	}
	key := mirrorKey(videoID, d.fullSourceFormatSignature(formatOverride, mergeFormat))
	unlock := lockMirrorKey(key)
	defer unlock()
	// The fetch below writes .fetch-<key>.* twins (plus .part debris on
	// failure). Without cleanup every mirrored video occupies 2x disk — the
	// twin plus the entry — forever. The entry is an independent link/copy
	// verified before return, so removing the fetch outputs on the way out
	// (success AND failure) is always safe under this key's lock.
	defer cleanupFetchArtifacts(root, key)

	if entry, ok := mirrorFullSourceEntry(root, key); ok {
		return entry, nil
	}

	fetchTemplate := filepath.Join(root, ".fetch-"+key+".%(ext)s")
	buildArgs := func(playerClient string) []string {
		args := []string{"--no-playlist", "--continue"}
		args = append(args, d.cmdBuilder.BaseArgsForClient(videoURL, useCookies, playerClient)...)
		args = append(args, d.cmdBuilder.SectionFormatArg(true)...)
		args = append(args, d.cmdBuilder.ConcurrentFragmentsArg()...)
		args = d.addExternalDownloaderArgs(args)
		if formatOverride != "" {
			args = append(args, "-f", formatOverride)
		}
		mf := mergeFormat
		if mf == "" {
			mf = "mp4"
		}
		args = append(args, "--merge-output-format", mf)
		args = append(args, "-o", fetchTemplate)
		args = append(args, d.youtubeSleepIntervalArgs(videoURL)...)
		args = append(args, videoURL)
		return args
	}

	fullTimeout := timeout * 2
	if fullTimeout <= 0 {
		fullTimeout = 2 * defaultDownloadTimeout
	}
	_, err := d.runWithTransportRetry(ctx, videoURL, func() (*process.Result, error) {
		return d.runWithClientFallback(ctx, videoURL, process.Options{
			Timeout:        fullTimeout,
			CombinedOutput: true,
		}, buildArgs)
	})
	if err != nil {
		return "", fmt.Errorf("mirror full-source fetch: %w", err)
	}
	resolved, resolveErr := ResolveDownloadedSegmentPath(fetchTemplate)
	if resolveErr != nil {
		return "", fmt.Errorf("mirror full-source fetch succeeded but output missing: %w", resolveErr)
	}
	if verifyErr := d.verifier.VerifyFile(resolved); verifyErr != nil {
		return "", verifyErr
	}
	mirrorStore(root, key, videoID, resolved)
	entry, ok := mirrorFullSourceEntry(root, key)
	if !ok {
		return "", fmt.Errorf("mirror full-source store unverifiable")
	}
	return entry, nil
}

// cutSectionLocal cuts [r.start,r.end) from the mirrored full source into a
// canonical, assembly-ready fragment. These files may flow into final-job
// assets, so an intermediate NVENC lane is not safe here.
func (d *YTDLPDownloader) cutSectionLocal(ctx context.Context, srcPath, destPath string, r sectionRange) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("cut section mkdir: %w", err)
	}
	duration := r.end - r.start
	startArg := strconv.FormatFloat(r.start, 'f', 3, 64)
	durArg := strconv.FormatFloat(duration, 'f', 3, 64)
	ff := ffmpegPath()
	cutTimeout := 20 * time.Minute
	contract := media.DefaultAssemblyMediaContractV2()
	args := []string{
		"-hide_banner", "-y",
		"-ss", startArg,
		"-i", srcPath,
		"-t", durArg,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-vf", "scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2,fps=24/1,setsar=1",
		// -vsync cfr is the cross-version spelling of -fps_mode cfr: the
		// deployment ffmpeg 4.4.2 (the binary the pipeline is pinned to) does
		// not know -fps_mode, while 5.1+ accepts both. The canonical cut must
		// work on the configured ffmpeg, not only on a newer one.
		"-vsync", "cfr",
	}
	args = append(args, media.CanonicalVideoEncoderArgs()...)
	args = append(args, "-c:a", contract.AudioCodec, "-b:a", contract.AudioBitrate,
		"-ar", strconv.Itoa(contract.AudioSampleRate), "-ac", strconv.Itoa(contract.AudioChannels),
		destPath)
	if _, err := d.runner.Run(ctx, ff, args, process.Options{Timeout: cutTimeout, CombinedOutput: true}); err != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("cut section canonical encode: %w", err)
	}
	if verifyErr := d.verifier.VerifyFile(destPath); verifyErr != nil {
		_ = os.Remove(destPath)
		return verifyErr
	}
	probe, err := d.runner.Run(ctx, ffprobePath(ff), []string{"-v", "error", "-select_streams", "v:0", "-show_streams", "-show_data_hash", "sha256", "-of", "json", destPath}, process.Options{Timeout: time.Minute, CombinedOutput: false})
	if err != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("probe canonical section output: %w", err)
	}
	if probe == nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("probe canonical section output: process runner returned no result")
	}
	var report struct {
		Streams []struct {
			ExtradataHash string `json:"extradata_hash"`
		} `json:"streams"`
	}
	if err := json.Unmarshal([]byte(probe.Stdout), &report); err != nil || len(report.Streams) != 1 {
		_ = os.Remove(destPath)
		return fmt.Errorf("probe canonical section output metadata: invalid ffprobe response")
	}
	// Encoder-output gate: the section was just re-encoded with the canonical
	// libx264 recipe above, so only that record is acceptable. A second
	// certified SOURCE identity (NVENC) cannot be produced by this code and
	// would mean the recipe did not take effect.
	got := strings.TrimPrefix(strings.TrimSpace(report.Streams[0].ExtradataHash), "SHA256:")
	if got != media.CanonicalVideoExtradataSHA256 {
		_ = os.Remove(destPath)
		return fmt.Errorf("canonical section avcC mismatch: got %q, expected %s", got, media.CanonicalVideoExtradataSHA256)
	}
	return nil
}

// mirrorColdCoverageThreshold is the share of the source that the requested
// windows must cover before a COLD (not yet mirrored) full-source fetch is
// worth its bytes. Measured 2026-12-21: with the bounded-Range section
// downloader one 40s 1080p block costs ~2s and ~5 MB, so a 94-minute video
// with 14 sparse clips (~10% coverage, ~60 MB of sections) is several times
// faster as sections than as a ~1.4 GB full-source fetch. Dense clips on a
// short source (e.g. ten 30s clips out of a 5-minute video) are the case where
// one full-source download wins.
const mirrorColdCoverageThreshold = 0.5

// fullSourceMirrorAllowed gates the full-source section mirror.
//   - warmEntry: a cached source costs no network at all, so always allowed.
//   - videoBlockCount == 1: a cold one-block request is one sectioned yt-dlp
//     call, cheaper than fetching the whole source to cut that one window.
//   - videoBlockCount == 0: legacy "caller did not declare a block count"
//     value; keeps the historical mirror behavior.
//   - multi-block cold: only when the requested windows cover at least
//     mirrorColdCoverageThreshold of the source (coverageFraction, 0 when the
//     duration is unknown -> conservative no).
func fullSourceMirrorAllowed(videoBlockCount int, warmEntry bool, coverageFraction float64) bool {
	if warmEntry {
		return true
	}
	if videoBlockCount == 1 {
		return false
	}
	if videoBlockCount == 0 {
		return true
	}
	return coverageFraction >= mirrorColdCoverageThreshold
}

// fullSourceMirrorCoverage returns the fraction of the source covered by the
// requested ranges, reading the duration from the cached yt-dlp metadata. It
// returns 0 when the metadata/duration is unavailable, which keeps a cold
// full-source fetch off (conservative: sections are cheap after 2026-12-21).
// ensureYouTubeInfo is the same short-TTL cache the section path uses next, so
// resolving metadata here is not an extra extraction for the request.
func (d *YTDLPDownloader) fullSourceMirrorCoverage(ctx context.Context, req *DownloadRequest, ranges []sectionRange) float64 {
	if d == nil || req == nil || !req.ReuseSectionMetadata || len(ranges) == 0 {
		return 0
	}
	infoPath, err := d.ensureYouTubeInfo(ctx, req)
	if err != nil {
		return 0
	}
	raw, err := os.ReadFile(infoPath)
	if err != nil {
		return 0
	}
	var meta struct {
		Duration float64 `json:"duration"`
	}
	if json.Unmarshal(raw, &meta) != nil || meta.Duration <= 0 {
		return 0
	}
	requested := coveredSeconds(ranges)
	// Staging knows every block of the video; a single per-block request does
	// not. Prefer that whole-video union when supplied, otherwise the gate
	// would evaluate one 40s window against a 207s source and never authorize
	// the full-source fetch for a dense multi-block job.
	if req.RequestedCoverageSeconds > 0 {
		requested = req.RequestedCoverageSeconds
	}
	frac := requested / meta.Duration
	if frac > 1 {
		frac = 1
	}
	return frac
}

// mirrorFullSourceWarmAt reports whether key already has a usable full-source
// entry, i.e. whether a single-block request can be served with zero network.
// coveredSeconds is the UNION length of the requested windows. A caller may
// pass overlapping ranges (e.g. two stock windows from one source); summing
// them would overstate the coverage and could authorize a full-source fetch
// that is not actually cheaper than the sections.
func coveredSeconds(ranges []sectionRange) float64 {
	if len(ranges) == 0 {
		return 0
	}
	merged := make([]sectionRange, len(ranges))
	copy(merged, ranges)
	sort.Slice(merged, func(i, j int) bool { return merged[i].start < merged[j].start })
	var total float64
	cur := merged[0]
	for _, r := range merged[1:] {
		if r.start <= cur.end {
			if r.end > cur.end {
				cur.end = r.end
			}
			continue
		}
		if cur.end > cur.start {
			total += cur.end - cur.start
		}
		cur = r
	}
	if cur.end > cur.start {
		total += cur.end - cur.start
	}
	return total
}

func mirrorFullSourceWarmAt(root, key string) bool {
	_, warm := mirrorFullSourceEntry(root, key)
	return warm
}

// tryDownloadSectionsViaMirror serves every requested section from the
// mirrored full source. ok=false (with nil error) means "not applicable or
// failed — caller must use the network path"; a non-nil error is only
// returned when destPaths could not even be derived.
func (d *YTDLPDownloader) tryDownloadSectionsViaMirror(ctx context.Context, req *DownloadRequest, destPaths []string) (ok bool, err error) {
	if !mirrorSectionsEnabled() || req == nil || len(req.DownloadSections) == 0 || len(destPaths) != len(req.DownloadSections) {
		return false, nil
	}
	videoID := youtubeVideoID(req.URL)
	if videoID == "" {
		return false, nil
	}
	mergeFormat := req.MergeFormat
	if mergeFormat == "" {
		mergeFormat = "mp4"
	}
	root, available := d.mirrorRoot()
	if !available {
		return false, nil
	}
	warm := mirrorFullSourceWarmAt(root, mirrorKey(videoID, d.fullSourceFormatSignature(req.Format, mergeFormat)))
	ranges := make([]sectionRange, len(req.DownloadSections))
	for i, s := range req.DownloadSections {
		r, ok := parseSectionRange(s)
		if !ok {
			return false, nil
		}
		ranges[i] = r
	}
	coverage := 0.0
	if !warm && req.VideoBlockCount > 1 {
		coverage = d.fullSourceMirrorCoverage(ctx, req, ranges)
	}
	if !fullSourceMirrorAllowed(req.VideoBlockCount, warm, coverage) {
		return false, nil
	}
	src, err := d.ensureFullSourceCached(ctx, req.URL, videoID, req.Format, mergeFormat, req.UseCookies, d.effectiveDownloadTimeout(req.Timeout))
	if err != nil {
		log.Printf("downloader: mirror full-source unavailable for %s (%v); using per-section network path", videoID, err)
		return false, nil
	}
	for i, r := range ranges {
		if err := ctx.Err(); err != nil {
			return false, nil
		}
		if err := d.cutSectionLocal(ctx, src, destPaths[i], r); err != nil {
			log.Printf("downloader: local section cut failed for %s (%v); using per-section network path", videoID, err)
			return false, nil
		}
	}
	return true, nil
}

// sourceWindowsViaMirror returns the immutable full source plus certified
// absolute ranges. The consumer performs the one canonical encode directly
// from this source, avoiding a mirror cut followed by a second encode.
func (d *YTDLPDownloader) sourceWindowsViaMirror(ctx context.Context, req *DownloadRequest) ([]DownloadedSegment, bool) {
	if req == nil || len(req.DownloadSections) == 0 || !mirrorSectionsEnabled() {
		return nil, false
	}
	videoID := youtubeVideoID(req.URL)
	if videoID == "" {
		return nil, false
	}
	mergeFormat := req.MergeFormat
	if mergeFormat == "" {
		mergeFormat = "mp4"
	}
	root, available := d.mirrorRoot()
	if !available {
		return nil, false
	}
	key := mirrorKey(videoID, d.fullSourceFormatSignature(req.Format, mergeFormat))
	warm := mirrorFullSourceWarmAt(root, key)
	ranges := make([]sectionRange, len(req.DownloadSections))
	for i, section := range req.DownloadSections {
		r, ok := parseSectionRange(section)
		if !ok {
			return nil, false
		}
		ranges[i] = r
	}
	coverage := 0.0
	if !warm && req.VideoBlockCount > 1 {
		coverage = d.fullSourceMirrorCoverage(ctx, req, ranges)
	}
	if !fullSourceMirrorAllowed(req.VideoBlockCount, warm, coverage) {
		return nil, false
	}
	source, err := d.ensureFullSourceCached(ctx, req.URL, videoID, req.Format, mergeFormat, req.UseCookies, d.effectiveDownloadTimeout(req.Timeout))
	if err != nil {
		log.Printf("downloader: mirror source-window unavailable for %s (%v); using section path", videoID, err)
		return nil, false
	}
	sha, size, err := mirrorContentIdentity(root, key, source)
	if err != nil {
		log.Printf("downloader: mirror source-window identity unavailable for %s (%v); using section path", videoID, err)
		return nil, false
	}
	out := make([]DownloadedSegment, len(ranges))
	for i, r := range ranges {
		window := &media.SourceWindow{
			AssetSHA256: sha,
			SizeBytes:   size,
			StartUS:     int64(math.Round(r.start * 1_000_000)),
			EndUS:       int64(math.Round(r.end * 1_000_000)),
		}
		if err := window.Validate(); err != nil {
			return nil, false
		}
		out[i] = DownloadedSegment{Path: source, Name: fmt.Sprintf("segment_%03d", i+1), Index: i, SourceWindow: window}
	}
	return out, true
}

// sectionDestPaths derives the exact output files the network section path
// would produce, so a mirror hit is indistinguishable to callers.
func sectionDestPaths(req *DownloadRequest) []string {
	basePath := strings.TrimSuffix(req.OutputPath, filepath.Ext(req.OutputPath))
	ext := mirrorSectionExt(req.MergeFormat)
	out := make([]string, len(req.DownloadSections))
	for i := range req.DownloadSections {
		if len(req.DownloadSections) == 1 {
			out[i] = basePath + "." + ext
		} else {
			out[i] = fmt.Sprintf("%s_%03d.%s", basePath, i+1, ext)
		}
	}
	return out
}
