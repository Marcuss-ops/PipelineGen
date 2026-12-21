// internal/platform/downloader/downloader_ytdlp.go —
// yt-dlp execution paths (Download / DownloadRange / DownloadSections).
// Extracted from downloader.go. Sectioned downloads intentionally keep
// yt-dlp/ffmpeg in control instead of selecting an external downloader.
package downloader

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/process"
	"github.com/Marcuss-ops/PipelineGen/pkg/security"
)

func shouldForceNoPlaylist(url string) bool {
	return strings.Contains(url, "youtube.com") ||
		strings.Contains(url, "youtu.be")
}

// DownloadWithSourceWindow stages the requested source section. On a mirror
// hit it copies the certified full source to the requested output and returns
// the absolute section identity so a downstream canonical cutter can do the
// only encode. Without a usable mirror it preserves Download's historical
// section-file behavior and returns a nil window.
func (d *YTDLPDownloader) DownloadWithSourceWindow(ctx context.Context, req *DownloadRequest) (*media.SourceWindow, error) {
	if req == nil {
		return nil, fmt.Errorf("download source window: request is required")
	}
	if req.ReturnSourceWindows && len(req.DownloadSections) == 1 {
		segments, ok := d.sourceWindowsViaMirror(ctx, req)
		if ok && len(segments) == 1 && segments[0].SourceWindow != nil {
			template := req.OutputPath
			if !strings.Contains(template, "%(ext)s") {
				template += ".%(ext)s"
			}
			dest := mirrorDestination(template, mirrorSectionExt(req.MergeFormat))
			if dest != "" {
				if err := os.MkdirAll(filepath.Dir(dest), 0o755); err == nil {
					_ = os.Remove(dest)
					if err := linkOrCopy(segments[0].Path, dest); err == nil {
						if err := d.verifier.VerifyFile(dest); err == nil {
							return segments[0].SourceWindow, nil
						}
						_ = os.Remove(dest)
					}
				}
			}
		}
	}
	if req.ReturnSourceWindows && len(req.DownloadSections) == 1 {
		// The source-window probe above already exercised the mirror; do not
		// repeat that full-source fetch on the fallback.
		return nil, d.download(ctx, req, false)
	}
	return nil, d.Download(ctx, req)
}

func (d *YTDLPDownloader) addExternalDownloaderArgs(args []string) []string {
	if _, err := exec.LookPath("aria2c"); err == nil {
		args = append(args, "--external-downloader", "aria2c", "--external-downloader-args", "aria2c:-j8 -s8 -x8 -k1M")
	}
	return args
}

// Download downloads a full video. Mirror attempts are enabled: a
// full-source request may be served from the per-video cache, and a
// single-section request from a mirrored full source with a local cut.
func (d *YTDLPDownloader) Download(ctx context.Context, req *DownloadRequest) error {
	return d.download(ctx, req, true)
}

// download is Download with the mirror attempts under caller control.
// DownloadWithSourceWindow already ran the source-window mirror probe, so it
// calls this with tryMirror=false: a mirror failure must fall through to the
// per-section network path, not repeat the full-source fetch that just
// failed.
func (d *YTDLPDownloader) download(ctx context.Context, req *DownloadRequest, tryMirror bool) error {
	if err := security.ValidateDownloadURL(req.URL); err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	if parsed, err := url.Parse(req.URL); err == nil && parsed.Scheme == "file" {
		return d.downloadLocalFile(req, parsed)
	}

	// Section-via-mirror (October 2026 GPU cutover): a single-section
	// request is cut locally from the mirrored full source when available.
	// Fail-soft — any miss or cut failure falls through to the network path.
	if tryMirror && len(req.DownloadSections) == 1 {
		template := outputTemplateFor(req.OutputPath)
		dest := strings.Replace(template, "%(ext)s", mirrorSectionExt(req.MergeFormat), 1)
		if ok, _ := d.tryDownloadSectionsViaMirror(ctx, req, []string{dest}); ok {
			return nil
		}
	}

	// Local per-video-ID mirror (F1, TODO-pipeline-100x-velocita): a full-source
	// YouTube download is served from the content-addressed mirror when the
	// same source+format was already fetched, and every fresh download is
	// recorded for the next caller. Same-key requests are single-flighted, so
	// concurrent jobs share one download instead of racing YouTube. Sectioned
	// requests keep the network path: their output is a cut, not the source.
	videoID := youtubeVideoID(req.URL)
	mirrorRootDir, mirroring := "", false
	if tryMirror {
		mirrorRootDir, mirroring = d.mirrorRoot()
	}
	mirrorKeyStr := ""
	if mirroring && videoID != "" && len(req.DownloadSections) == 0 {
		mirrorKeyStr = mirrorKey(videoID, d.mirrorFormatSignature(req))
		unlock := lockMirrorKey(mirrorKeyStr)
		defer unlock()
		if _, ok := d.mirrorLookup(mirrorRootDir, mirrorKeyStr, req.OutputPath); ok {
			return nil
		}
	}

	// Sectioned YouTube fetches resolve the video's metadata ONCE per video
	// (short-TTL cache) and pass --load-info-json to each block download: a
	// sectioned invocation otherwise pays the ~9s extraction (JS challenge,
	// player API) for every single block of the same video.
	loadInfoPath := ""
	infoKey := ""
	if req.ReuseSectionMetadata && len(req.DownloadSections) > 0 && isYouTubeURL(req.URL) {
		infoKey = youtubeInfoKey(req.URL, req.UseCookies)
		if infoKey != "" {
			if cached, infoErr := d.ensureYouTubeInfo(ctx, req); infoErr == nil {
				loadInfoPath = cached
			} else {
				log.Printf("downloader: YouTube metadata cache unavailable for %s, using live extraction: %v", req.URL, infoErr)
			}
		}
	}
	// RJ-03: when the cached info publishes a duration, reject windows that
	// end past EOF BEFORE spawning yt-dlp/ffmpeg. The old path downloaded the
	// (truncated) section and discovered the short clip only at the ffprobe
	// gate, after paying the network and two retries. Unknown duration is not
	// an error — the existing post-cut validation stays authoritative there.
	if err := validateSectionsAgainstInfo(loadInfoPath, req.DownloadSections); err != nil {
		return err
	}

	// buildArgs is called once per player-client attempt so the fallback
	// loop can re-run a bot-checked download with an alternate client
	// without duplicating the command construction.
	buildArgs := func(playerClient string) []string {
		args := []string{}
		if req.NoPlaylist || shouldForceNoPlaylist(req.URL) {
			args = append(args, "--no-playlist")
		}

		// Resume interrupted downloads from yt-dlp's on-disk .part files
		// instead of restarting from 0%. The stock pipeline's staging root
		// is persistent across process restarts (acquisition
		// FilesystemStager), so a job re-claimed after a graceful server
		// restart continues the in-flight download rather than re-fetching
		// the whole source (PR-STOCK-RESUME, August 2026). Explicit flag
		// (rather than relying on yt-dlp's default) documents the intent
		// and survives any future config/flag drift.
		args = append(args, "--continue")

		// Blocco 5 (July 2026): BaseArgs centralizes cookies, JS runtime,
		// --no-warnings, and extractor-args. Format selection is via
		// FormatArg so the downloader doesn't inline the -f string.
		args = append(args, d.cmdBuilder.BaseArgsForClient(req.URL, req.UseCookies, playerClient)...)
		sectioned := len(req.DownloadSections) > 0
		if sectioned {
			args = append(args, d.cmdBuilder.SectionFormatArg(true)...)
		} else {
			args = append(args, d.cmdBuilder.FormatArg(true)...)
		}
		// Native fragment concurrency: inert when aria2c takes over below,
		// decisive when the native downloader handles a DASH source.
		// Sectioned fetches use the wider section budget (8) with no
		// sleep pacing — a bounded range, not a scrape (Oct 2026 cutover).
		if sectioned {
			args = append(args, d.cmdBuilder.SectionConcurrentFragmentsArg()...)
		} else {
			args = append(args, d.cmdBuilder.ConcurrentFragmentsArg()...)
		}

		// aria2c is intentionally limited to full-source downloads. Section
		// downloads must remain under yt-dlp/ffmpeg control so the time window
		// is preserved; see DownloadRange and DownloadSections below.
		if len(req.DownloadSections) == 0 {
			args = d.addExternalDownloaderArgs(args)
		}

		if req.Format != "" {
			args = append(args, "-f", req.Format)
		}
		mergeFormat := req.MergeFormat
		// YouTube's best format is commonly a separate video+audio pair. Always
		// merge that pair into one deterministic file; otherwise the resolver can
		// return the video-only .mp4 member before the audio merge completes.
		if mergeFormat == "" && (strings.Contains(req.URL, "youtube.com") || strings.Contains(req.URL, "youtu.be")) {
			mergeFormat = "mp4"
		}
		if mergeFormat != "" {
			args = append(args, "--merge-output-format", mergeFormat)
		}

		outputTemplate := req.OutputPath
		if !strings.Contains(outputTemplate, "%(ext)s") {
			outputTemplate = outputTemplate + ".%(ext)s"
		}
		args = append(args, "-o", outputTemplate)

		if len(req.DownloadSections) > 0 {
			for _, section := range req.DownloadSections {
				args = append(args, "--download-sections", section)
			}
			if req.ForceKeyframes {
				args = append(args, "--force-keyframes-at-cuts")
			}
			// GPU input decode + bounded HTTP Range chunking (ffmpeg_i: phase —
			// inert on the native downloader, valid placement when ffmpeg owns
			// the fetch).
			args = append(args, d.cmdBuilder.SectionInputDownloaderArgs()...)
			if req.StreamCopy && !req.ForceKeyframes {
				args = append(args, "--downloader-args", "ffmpeg:-c copy")
			}
		}

		// August 2026 rate-limit pacing: random sleep before each YouTube
		// download keeps a hot IP from being hammered back-to-back.
		// Sectioned fetches skip it (bounded range, not a scrape).
		if len(req.DownloadSections) > 0 {
			args = append(args, d.youtubeSectionSleepIntervalArgs()...)
		} else {
			args = append(args, d.youtubeSleepIntervalArgs(req.URL)...)
		}

		if loadInfoPath != "" {
			args = append(args, "--load-info-json", loadInfoPath)
		} else {
			args = append(args, req.URL)
		}
		return args
	}

	timeout := d.effectiveDownloadTimeout(req.Timeout)
	opts := process.Options{
		Timeout:        timeout,
		CombinedOutput: true,
	}
	runAttempt := func() (*process.Result, error) {
		if loadInfoPath != "" {
			// Cached metadata already names the formats: a player-client fallback
			// cannot change them (it would just retry the same expired URLs). One
			// failure invalidates the cache and re-runs the full live ladder below.
			clients := d.ytdlpClients()
			return d.runYouTube(ctx, req.URL, buildArgs(clients[0]), opts)
		}
		return d.runWithClientFallback(ctx, req.URL, opts, buildArgs)
	}

	_, err := d.runWithTransportRetrySectioned(ctx, req.URL, len(req.DownloadSections) > 0, runAttempt)
	if err != nil && loadInfoPath != "" {
		log.Printf("downloader: section fetch with cached metadata failed for %s, retrying with live extraction: %v", req.URL, err)
		d.invalidateYouTubeInfo(infoKey, loadInfoPath)
		loadInfoPath = ""
		_, err = d.runWithTransportRetrySectioned(ctx, req.URL, len(req.DownloadSections) > 0, runAttempt)
	}
	if err != nil {
		return err
	}

	// Blocco 5 (July 2026): verify the output file exists and is
	// non-empty after a successful yt-dlp exit (yt-dlp can exit zero
	// but leave no output).
	resolvedPath, resolveErr := ResolveDownloadedSegmentPath(outputTemplateFor(req.OutputPath))
	if resolveErr != nil {
		return fmt.Errorf("download succeeded but output file not found: %w", resolveErr)
	}
	if verifyErr := d.verifier.VerifyFile(resolvedPath); verifyErr != nil {
		return verifyErr
	}
	if mirrorKeyStr != "" {
		mirrorStore(mirrorRootDir, mirrorKeyStr, videoID, resolvedPath)
	}
	return nil
}

// mirrorSectionExt resolves the container extension a mirror-served section
// cut lands in: the caller's merge policy, defaulting to mp4 (the same
// default tryDownloadSectionsViaMirror applies). YouTube callers always merge
// to mp4 today, so this is behaviour-preserving; it only keeps the mirror
// dest naming indistinguishable from the network path if a caller ever
// merges to another container.
func mirrorSectionExt(mergeFormat string) string {
	ext := strings.TrimSpace(strings.TrimPrefix(mergeFormat, "."))
	if ext == "" {
		return "mp4"
	}
	return ext
}

// outputTemplateFor expands a bare output path into the yt-dlp template
// form (appending .%(ext)s) that ResolveDownloadedSegmentPath expects.
func outputTemplateFor(outputPath string) string {
	if !strings.Contains(outputPath, "%(ext)s") {
		return outputPath + ".%(ext)s"
	}
	return outputPath
}

// DownloadRange downloads a single contiguous time range from a video.
// Unlike DownloadSections which makes N separate yt-dlp calls for N sections,
// this method makes ONE yt-dlp call for a single range.
// Returns the path to the downloaded file.
func (d *YTDLPDownloader) DownloadRange(ctx context.Context, req *DownloadRequest) (string, error) {
	if err := security.ValidateDownloadURL(req.URL); err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	if len(req.DownloadSections) == 0 {
		return "", fmt.Errorf("no download sections specified")
	}

	// Create output directory if needed
	outputDir := filepath.Dir(req.OutputPath)
	if outputDir != "." && outputDir != "" {
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			return "", fmt.Errorf("failed to create output dir: %w", err)
		}
	}

	outputTemplate := req.OutputPath
	if !strings.Contains(outputTemplate, "%(ext)s") {
		outputTemplate = outputTemplate + ".%(ext)s"
	}

	// Section-via-mirror first (fail-soft to the network path below).
	mirrorDest := strings.Replace(outputTemplate, "%(ext)s", mirrorSectionExt(req.MergeFormat), 1)
	if ok, _ := d.tryDownloadSectionsViaMirror(ctx, req, []string{mirrorDest}); ok {
		return mirrorDest, nil
	}

	buildArgs := func(playerClient string) []string {
		args := []string{}
		if req.NoPlaylist || shouldForceNoPlaylist(req.URL) {
			args = append(args, "--no-playlist")
		}
		args = append(args, d.cmdBuilder.BaseArgsForClient(req.URL, req.UseCookies, playerClient)...)
		args = append(args, d.cmdBuilder.SectionFormatArg(true)...)
		// Native fragment concurrency for sectioned DASH sources; the section
		// cut stays under yt-dlp/ffmpeg control (no external downloader here).
		// Wider section budget (8) with no sleep pacing (Oct 2026 cutover).
		args = append(args, d.cmdBuilder.SectionConcurrentFragmentsArg()...)
		// Do not add aria2c here. yt-dlp must retain control of the
		// sectioned download and ffmpeg cut; an external downloader can
		// bypass or interfere with the requested time range.

		if req.Format != "" {
			args = append(args, "-f", req.Format)
		}
		if req.MergeFormat != "" {
			args = append(args, "--merge-output-format", req.MergeFormat)
		}

		for _, section := range req.DownloadSections {
			args = append(args, "--download-sections", section)
		}

		if req.ForceKeyframes {
			args = append(args, "--force-keyframes-at-cuts")
		}
		args = append(args, d.cmdBuilder.SectionInputDownloaderArgs()...)
		args = append(args, "-o", outputTemplate)

		args = append(args, d.youtubeSectionSleepIntervalArgs()...)
		args = append(args, req.URL)
		return args
	}

	_, err := d.runWithTransportRetrySectioned(ctx, req.URL, true, func() (*process.Result, error) {
		return d.runWithClientFallback(ctx, req.URL, process.Options{
			Timeout:        d.effectiveDownloadTimeout(req.Timeout),
			CombinedOutput: true,
		}, buildArgs)
	})
	if err != nil {
		return "", fmt.Errorf("failed to download range: %w", err)
	}

	path, pathErr := ResolveDownloadedSegmentPath(outputTemplate)
	if pathErr != nil {
		return "", fmt.Errorf("download range succeeded but output file not found: %w", pathErr)
	}
	// Verify the downloaded artifact like Download does: yt-dlp can exit
	// zero while leaving an empty/truncated file, and a bot-checked
	// section download can write a stub container with no media data.
	// VerifyFile catches missing/empty files; the Step 5a ffprobe gate
	// catches zero-stream stubs downstream.
	if verifyErr := d.verifier.VerifyFile(path); verifyErr != nil {
		return "", verifyErr
	}
	return path, nil
}

// DownloadSections downloads specific time sections from a video.
// Returns paths to downloaded segment files.
//
// The output template is derived from req.OutputPath so that concurrent
// calls targeting different segments write to different files. Previously
// every call used a hardcoded "001_segment.%(ext)s" in the output directory,
// which caused a race condition when multiple segments ran in parallel:
// all goroutines wrote to the same temp file, producing identical output
// for every segment.
func (d *YTDLPDownloader) DownloadSections(ctx context.Context, req *DownloadRequest) ([]DownloadedSegment, error) {
	if err := security.ValidateDownloadURL(req.URL); err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	if len(req.DownloadSections) == 0 {
		return nil, fmt.Errorf("no download sections specified")
	}

	// Create output directory if needed
	outputDir := filepath.Dir(req.OutputPath)
	if outputDir != "." && outputDir != "" {
		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			return nil, fmt.Errorf("failed to create output dir: %w", err)
		}
	}

	// Derive the output template from req.OutputPath so each call gets its
	// own file.  E.g. req.OutputPath = "/tmp/raw_clip_name.mp4" produces
	// "/tmp/raw_clip_name.%(ext)s" — unique per segment name, not a shared
	// "001_segment.%(ext)s" that would collide in concurrent runs.
	basePath := strings.TrimSuffix(req.OutputPath, filepath.Ext(req.OutputPath)) // Section-via-mirror first: one full-source fetch, N local GPU cuts.
	// Fail-soft — any miss or cut failure falls through to per-section
	// network downloads below.
	if req.ReturnSourceWindows {
		if results, ok := d.sourceWindowsViaMirror(ctx, req); ok {
			return results, nil
		}
	}
	mirrorDests := sectionDestPaths(req)
	if ok, _ := d.tryDownloadSectionsViaMirror(ctx, req, mirrorDests); ok {
		results := make([]DownloadedSegment, len(req.DownloadSections))
		for i, dest := range mirrorDests {
			results[i] = DownloadedSegment{
				Path:  dest,
				Name:  fmt.Sprintf("segment_%03d", i+1),
				Index: i,
			}
		}
		return results, nil
	}

	concurrency := d.sectionConcurrency
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > len(req.DownloadSections) {
		concurrency = len(req.DownloadSections)
	}
	results := make([]DownloadedSegment, len(req.DownloadSections))
	errs := make([]error, len(req.DownloadSections))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, section := range req.DownloadSections {
		i, section := i, section
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				errs[i] = ctx.Err()
				return
			}
			defer func() { <-sem }()

			// Validate timestamp format
			if err := security.SanitizeTimestamp(section); err != nil {
				errs[i] = fmt.Errorf("invalid section %d: %w", i, err)
				return
			}

			var outputTemplate string
			if len(req.DownloadSections) == 1 {
				outputTemplate = basePath + ".%(ext)s"
			} else {
				outputTemplate = fmt.Sprintf("%s_%03d.%%(ext)s", basePath, i+1)
			}

			buildArgs := func(playerClient string) []string {
				args := []string{}
				if req.NoPlaylist || shouldForceNoPlaylist(req.URL) {
					args = append(args, "--no-playlist")
				}
				args = append(args, d.cmdBuilder.BaseArgsForClient(req.URL, req.UseCookies, playerClient)...)
				args = append(args, d.cmdBuilder.SectionFormatArg(true)...)
				// Wider section fragment budget (8), no sleep pacing.
				args = append(args, d.cmdBuilder.SectionConcurrentFragmentsArg()...)
				// Keep section downloads on yt-dlp/ffmpeg. aria2c is reserved
				// for full-source downloads because it cannot own the time-range
				// cut without risking a full or incorrectly bounded output.

				if req.Format != "" {
					args = append(args, "-f", req.Format)
				}
				if req.MergeFormat != "" {
					args = append(args, "--merge-output-format", req.MergeFormat)
				}

				args = append(args, "--download-sections", section)
				if req.ForceKeyframes {
					args = append(args, "--force-keyframes-at-cuts")
				}
				args = append(args, d.cmdBuilder.SectionInputDownloaderArgs()...)
				args = append(args, "-o", outputTemplate)

				args = append(args, d.youtubeSectionSleepIntervalArgs()...)
				args = append(args, req.URL)
				return args
			}

			_, err := d.runWithTransportRetrySectioned(ctx, req.URL, true, func() (*process.Result, error) {
				return d.runWithClientFallback(ctx, req.URL, process.Options{
					Timeout:        d.effectiveDownloadTimeout(req.Timeout),
					CombinedOutput: true,
				}, buildArgs)
			})
			if err != nil {
				errs[i] = fmt.Errorf("failed to download section %d: %w", i, err)
				return
			}

			resolvedPath, pathErr := ResolveDownloadedSegmentPath(outputTemplate)
			if pathErr != nil {
				errs[i] = fmt.Errorf("section %d: %w", i, pathErr)
				return
			}
			// Verify the downloaded section like Download does: yt-dlp can exit
			// zero while leaving an empty/truncated file, and a bot-checked
			// section download can write a stub container with no media data.
			// VerifyFile catches missing/empty files; the Step 5a ffprobe gate
			// catches zero-stream stubs downstream.
			if verifyErr := d.verifier.VerifyFile(resolvedPath); verifyErr != nil {
				errs[i] = fmt.Errorf("section %d: %w", i, verifyErr)
				return
			}
			results[i] = DownloadedSegment{
				Path:  resolvedPath,
				Name:  fmt.Sprintf("segment_%03d", i+1),
				Index: i,
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return nil, err
		}
		if results[i].Path == "" {
			return nil, fmt.Errorf("section %d completed without an output", i)
		}
	}

	return results, nil
}
