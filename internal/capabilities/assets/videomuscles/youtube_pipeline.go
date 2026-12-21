package videomuscles

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	coredl "github.com/Marcuss-ops/PipelineGen/internal/platform/downloader"
	fileutil "github.com/Marcuss-ops/PipelineGen/internal/platform/filesystem"
	metrics "github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// YouTubeCutRequest contains all parameters for downloading and cutting a YouTube clip.
type YouTubeCutRequest struct {
	URL            string
	VideoID        string
	Start          float64
	Duration       float64
	OutputName     string
	ForceKeyframes bool
	KeepAudio      bool
	// CutMode is the SINGLE media-operation decision resolved by the
	// canonical CutModeResolver (mediaexec) before this call. The pipeline
	// executes it verbatim: CutModeCopy stream-copies the source interval
	// straight to the final artifact; CutModeNormalize renders it exactly
	// once. Both operations are NEVER chained for one segment
	// (Sept 2026 single-pass contract). When empty (legacy caller), the
	// pipeline defaults to CutModeNormalize (fail-closed — the canonical
	// profile is mandatory).
	CutMode  mediaexec.CutMode
	Strategy string // verify (default), skip, replace
	// OutputDir is the target directory for the final clip.
	// When empty, falls back to DataDir/media/clips/general/{videoID}.
	OutputDir string
	// PreDownloadedPath is optional. When set, yt-dlp download is SKIPPED and
	// the clip is cut locally from this file (stream-copy when CutModeCopy,
	// one canonical render when CutModeNormalize). The file is a SECTION of the
	// source in the merged-window path, so it is only meaningful together with
	// SourceOffsetSec: it enables "stage only the requested windows, cut N
	// locally" (see youtube/usecase/extraction_staging.go).
	PreDownloadedPath string
	// SourceOffsetSec is the absolute SOURCE second that maps to t=0 of
	// PreDownloadedPath (the staged section's start). Start is an absolute
	// timestamp, so the local seek is (Start - SourceOffsetSec). MUST be 0 when
	// PreDownloadedPath is empty.
	SourceOffsetSec   float64
	SkipMetadataFetch bool
	// Copyright is the opt-in anti-rematch treatment applied at cut time.
	// nil keeps the historical byte-identical render; a non-nil, active block
	// forces the canonical re-encode path.
	Copyright *mediaexec.CopyrightTransform
}

// Pipeline represents the core video processing muscles.
// It orchestrates downloading via yt-dlp and rendering via FFmpeg.
type Pipeline struct {
	cfg         *config.Config
	log         *zap.Logger
	ytdlp       *coredl.YTDLPDownloader
	clipProcess ClipProcessor
}

// ClipProcessor is the execution port for YouTube media mechanics. The
// application owns download/cache/lifecycle policy; the injected adapter owns
// cutting and normalization execution. Watermark composition is NOT part of
// the ingest contract (Sept 2026): visual composition belongs to
// RenderingGen/Chronon, so ingest always produces clean source clips.
type ClipProcessor interface {
	CutCopy(context.Context, string, string, string, string, bool) error
	CutAndNormalize(context.Context, string, string, string, string, mediaexec.CutAndNormalizeOptions) error
}

// ReceiptClipProcessor is implemented by the production executor adapter. It
// returns the executor-confirmed copyright receipt alongside the cut result.
type ReceiptClipProcessor interface {
	CutAndNormalizeWithReceipt(context.Context, string, string, string, string, mediaexec.CutAndNormalizeOptions) (mediaexec.TransformReceipt, error)
}

func (p *Pipeline) cutAndNormalizeWithReceipt(ctx context.Context, input, output, start, end string, opts mediaexec.CutAndNormalizeOptions) (mediaexec.TransformReceipt, error) {
	if receiptProcessor, ok := p.clipProcess.(ReceiptClipProcessor); ok {
		return receiptProcessor.CutAndNormalizeWithReceipt(ctx, input, output, start, end, opts)
	}
	return mediaexec.TransformReceipt{}, p.clipProcess.CutAndNormalize(ctx, input, output, start, end, opts)
}

// YouTubeCutResult wraps the output of a YouTube cut operation with the local file path
// and the full video metadata captured from yt-dlp.
type YouTubeCutResult struct {
	LocalPath        string
	Metadata         *coredl.YouTubeMetadata
	CopyrightReceipt *mediaexec.TransformReceipt
}

// NewPipeline creates a new video processing pipeline.
func NewPipeline(cfg *config.Config, log *zap.Logger, clipProcess ClipProcessor) *Pipeline {
	return &Pipeline{
		cfg:         cfg,
		log:         log,
		ytdlp:       coredl.NewYTDLP(cfg),
		clipProcess: clipProcess,
	}
}

// defaultSectionDownloadTimeout is the historical per-section bound, kept as
// the fallback so a composition that leaves the knob unset downloads exactly
// as before.
const defaultSectionDownloadTimeout = 10 * time.Minute

// sectionDownloadTimeout resolves the per-section download bound from the
// configured knob. A hardcoded 10 minutes fits a <=60s window comfortably but
// not a 10-minute one — the section is ~10x the bytes and YouTube throttles
// long ranges, so the command was killed mid-transfer and the block failed
// terminally. Raising VELOX_YOUTUBE_SECTION_DOWNLOAD_TIMEOUT_SECONDS in step
// with VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS is what lets a long block
// finish.
func (p *Pipeline) sectionDownloadTimeout() time.Duration {
	if p != nil && p.cfg != nil && p.cfg.Jobs.YoutubeSectionDownloadTimeoutSeconds > 0 {
		return time.Duration(p.cfg.Jobs.YoutubeSectionDownloadTimeoutSeconds) * time.Second
	}
	return defaultSectionDownloadTimeout
}

// buildYouTubeSectionDownloadRequest keeps section acquisition stream-copy-only.
// The downloaded section may include keyframe padding; CutAndNormalize below
// trims that padding and performs the single canonical encode. Setting
// ForceKeyframes here would make yt-dlp invoke its own ffmpeg re-encode first,
// creating a hidden double encode before the canonical render.
//
// The Timeout is the configured section bound, never a literal: an explicit
// request Timeout overrides the downloader's configured default, so a
// hardcoded value here would silently cap the largest downloadable window.
func (p *Pipeline) buildYouTubeSectionDownloadRequest(req YouTubeCutRequest, outputPath, section string, useCookies bool) *coredl.DownloadRequest {
	return &coredl.DownloadRequest{
		URL:                  req.URL,
		OutputPath:           outputPath,
		MergeFormat:          "mp4",
		DownloadSections:     []string{section},
		ReturnSourceWindows:  true,
		ForceKeyframes:       false,
		UseCookies:           useCookies,
		ReuseSectionMetadata: true,
		Timeout:              p.sectionDownloadTimeout(),
	}
}

// canonicalYouTubeCutOptions keeps encoder selection in the FFmpeg processor's
// configured policy. The videomuscles application owns the clip intent (duration
// and audio), but must not select a concrete video encoder such as libx264.
func canonicalYouTubeCutOptions(keepAudio bool, copyright *mediaexec.CopyrightTransform) mediaexec.CutAndNormalizeOptions {
	return mediaexec.CutAndNormalizeOptions{
		NoAudio:   !keepAudio,
		Copyright: copyright,
	}
}

func youtubeSectionBoundaryUS(seconds float64) int64 {
	return int64(time.Duration(seconds*float64(time.Second))/time.Millisecond) * 1_000
}

// DownloadAndCutYouTubeVideo downloads a specific section of a YouTube video and uses FFmpeg to process it.
// Returns the local path and full YouTube metadata (title, description, tags, language, etc.).
func (p *Pipeline) DownloadAndCutYouTubeVideo(ctx context.Context, req YouTubeCutRequest) (*YouTubeCutResult, error) {
	startTimer := time.Now()
	p.log.Info("starting youtube download and cut", zap.String("url", req.URL), zap.String("video_id", req.VideoID))

	videoID := req.VideoID
	if videoID == "" {
		videoID = "unknown"
	}

	videoDir := req.OutputDir
	if videoDir == "" {
		videoDir = filepath.Join(p.cfg.Storage.DataDir, "media", "clips", "general", videoID)
	}
	if err := os.MkdirAll(videoDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output dir: %w", err)
	}

	// 1. Check Cache
	safeOutputName := filepath.Base(strings.TrimSpace(req.OutputName))
	if safeOutputName == "." || safeOutputName == string(filepath.Separator) || safeOutputName == "" {
		safeOutputName = "clip"
	}
	outputPath := filepath.Join(videoDir, safeOutputName+".mp4")

	// Strategy: replace always skips cache. A copyright treatment also skips it:
	// a cached artifact was rendered WITHOUT the treatment, and serving it
	// would report success while publishing an untreated copy of the source.
	if req.Strategy != "replace" && !req.Copyright.Active() {
		if ok, err := fileutil.UsableCachedClip(outputPath); err != nil {
			p.log.Warn("failed to inspect cached youtube clip", zap.String("path", outputPath), zap.Error(err))
		} else if ok {
			p.log.Info("cache hit for youtube clip", zap.String("path", outputPath), zap.String("strategy", req.Strategy))
			return &YouTubeCutResult{
				LocalPath: outputPath,
				Metadata:  nil,
			}, nil
		}
	}

	// 2. Metadata is optional for explicit clip extraction: the segment payload
	// already carries summary/topics/speakers and the canonical asset builder
	// persists them. Avoid putting a second yt-dlp subprocess on the critical
	// path when the caller explicitly opted out.
	var meta *coredl.YouTubeMetadata
	if !req.SkipMetadataFetch {
		meta, _ = p.ytdlp.GetVideoMetadata(ctx, req.URL)
	}

	// 3. Get the raw video file — either from a pre-downloaded source or via yt-dlp.
	//
	// Single-pass contract (Sept 2026): the CutModeResolver has ALREADY
	// decided copy-vs-render for this segment (req.CutMode). The executor
	// below performs EXACTLY ONE media operation per segment — never a
	// copy-then-render chain. This removes the old CutCopy→temp→
	// CutAndNormalize double pass that cost 1 extra temp file, 1 remux and
	// 1 extra full decode/encode per segment on the staged-source path.
	if p.clipProcess == nil {
		return nil, fmt.Errorf("ffmpeg clip processor not configured")
	}
	// A source offset without a staged file is a caller bug, not a degraded
	// mode: the offset is only applied when cutting locally, so honouring it
	// here is impossible and ignoring it would publish the wrong seconds
	// silently. Fail closed instead.
	if req.PreDownloadedPath == "" && req.SourceOffsetSec != 0 {
		return nil, fmt.Errorf("source offset %.3fs set without a pre-downloaded path", req.SourceOffsetSec)
	}

	var receipt *mediaexec.TransformReceipt
	if req.PreDownloadedPath != "" {
		p.log.Info("using pre-downloaded video, cutting locally",
			zap.String("source", req.PreDownloadedPath),
			zap.Float64("source_offset_sec", req.SourceOffsetSec),
			zap.String("cut_mode", string(req.CutMode)))

		// The staged file starts at req.SourceOffsetSec (0 for a whole-source
		// stage), so the absolute segment start becomes a seek inside the file.
		// A negative seek would silently publish different seconds than the
		// caller asked for; blocks cover their segments by construction, so this
		// only fires on a caller bug or a stale/mismatched receipt.
		cutStart := req.Start - req.SourceOffsetSec
		if cutStart < 0 {
			return nil, fmt.Errorf("segment start %.3fs precedes the staged section start %.3fs", req.Start, req.SourceOffsetSec)
		}
		startStr := p.formatTime(cutStart)
		endStr := p.formatTime(cutStart + req.Duration)

		renderTimer := time.Now()
		var cutErr error
		var cutReceipt mediaexec.TransformReceipt
		if req.CutMode == mediaexec.CutModeCopy && !req.Copyright.Active() {
			// Stream-copy the segment straight to the final artifact: the
			// source is already canonical (resolver-verified conformance),
			// so no re-encode is needed.
			cutErr = p.clipProcess.CutCopy(ctx, req.PreDownloadedPath, outputPath, startStr, endStr, !req.KeepAudio)
		} else {
			// Single canonical render DIRECTLY from the staged file (never
			// through a temp copy). The source interval is exact; encoder
			// selection is delegated to clipProcess (central VideoConfig
			// policy).
			cutReceipt, cutErr = p.cutAndNormalizeWithReceipt(ctx, req.PreDownloadedPath, outputPath, startStr, endStr, canonicalYouTubeCutOptions(req.KeepAudio, req.Copyright))
		}

		status := "success"
		if cutErr != nil {
			status = "failed"
		}
		metrics.VideoRenderDuration.WithLabelValues(status, "false").Observe(time.Since(renderTimer).Seconds())
		metrics.VideoRenderTotal.WithLabelValues(status, "false").Inc()

		if cutErr != nil {
			p.log.Error("local cut from pre-downloaded source failed", zap.Error(cutErr))
			return nil, fmt.Errorf("failed to cut segment from pre-downloaded file: %w", cutErr)
		}
		if req.Copyright.Active() {
			receipt = &cutReceipt
		}
	} else {
		// Download the specific section using yt-dlp
		tempVideoPath := p.tempRawPath(req.OutputName)

		startStr := p.formatTime(req.Start)
		endStr := p.formatTime(req.Start + req.Duration)
		section := fmt.Sprintf("*%s-%s", startStr, endStr)

		dlReq := p.buildYouTubeSectionDownloadRequest(req, tempVideoPath, section, p.hasYouTubeCookies())

		downloadTimer := time.Now()
		segments, err := p.ytdlp.DownloadSections(ctx, dlReq)
		if err != nil {
			metrics.DownloadTotal.WithLabelValues("youtube", "failed").Inc()
			p.log.Error("ytdlp download failed", zap.Error(err))
			return nil, fmt.Errorf("failed to download youtube clip: %w", err)
		}
		metrics.DownloadDuration.WithLabelValues("youtube", "success").Observe(time.Since(downloadTimer).Seconds())
		metrics.DownloadTotal.WithLabelValues("youtube", "success").Inc()

		if len(segments) == 0 {
			return nil, fmt.Errorf("no segments downloaded")
		}

		rawFile := segments[0].Path
		cutStart := 0.0
		cutEnd := req.Duration
		removeRawAfterCut := true
		if window := segments[0].SourceWindow; window != nil {
			removeRawAfterCut = false // Path is the persistent mirrored source.
			if err := window.Validate(); err != nil {
				return nil, fmt.Errorf("invalid certified source window: %w", err)
			}
			wantStartUS := youtubeSectionBoundaryUS(req.Start)
			wantEndUS := youtubeSectionBoundaryUS(req.Start + req.Duration)
			if window.StartUS != wantStartUS || window.EndUS != wantEndUS {
				return nil, fmt.Errorf("certified source window [%d,%d) does not match request [%d,%d)", window.StartUS, window.EndUS, wantStartUS, wantEndUS)
			}
			// The mirror returned the complete source. Apply the certified
			// absolute window in the canonical encode; avoid encoding an
			// intermediate section and encoding it again downstream.
			cutStart = float64(window.StartUS) / 1_000_000
			cutEnd = float64(window.EndUS) / 1_000_000
		}

		// 4. Process the downloaded section with ffmpeg.
		//
		// Every persisted YouTube clip must be materialized through the
		// canonical profile. yt-dlp's download section may include keyframe
		// padding, so the raw section is NOT itself a trustworthy clip:
		// bound the canonical render to the requested duration so the
		// persisted artifact, Drive object, and SQLite metadata agree
		// physically. Exactly ONE render — no copy chain. (The per-segment
		// download path is the fallback when section staging is
		// unavailable; the segment is always normalized here.)
		renderTimer := time.Now()
		normalizeReceipt, normalizeErr := p.cutAndNormalizeWithReceipt(ctx, rawFile, outputPath, p.formatTime(cutStart), p.formatTime(cutEnd), canonicalYouTubeCutOptions(req.KeepAudio, req.Copyright))

		status := "success"
		if normalizeErr != nil {
			status = "failed"
		}
		metrics.VideoRenderDuration.WithLabelValues(status, "false").Observe(time.Since(renderTimer).Seconds())
		metrics.VideoRenderTotal.WithLabelValues(status, "false").Inc()

		if normalizeErr == nil && req.Copyright.Active() {
			receipt = &normalizeReceipt
		}
		if normalizeErr != nil {
			p.log.Error("ffmpeg clip processing failed", zap.Error(normalizeErr))
			if removeRawAfterCut {
				_ = os.Remove(rawFile)
			}
			return nil, fmt.Errorf("video processing failed: %w", normalizeErr)
		}
		if removeRawAfterCut {
			_ = os.Remove(rawFile)
		}
	}

	// 5. (REMOVED — Sept 2026) The legacy YouTube watermark overlay
	// (ApplyWatermark + VELOX_YOUTUBE_WATERMARK_ENABLED) is gone from the
	// ingest path: watermark composition is owned by RenderingGen/Chronon,
	// and ingest must produce clean source clips. No second full re-encode
	// is ever performed here.

	p.log.Info("successfully processed youtube clip", zap.Duration("total_duration", time.Since(startTimer)))

	return &YouTubeCutResult{
		LocalPath:        outputPath,
		Metadata:         meta,
		CopyrightReceipt: receipt,
	}, nil
}

func (p *Pipeline) hasYouTubeCookies() bool {
	if p == nil || p.cfg == nil {
		return strings.TrimSpace(os.Getenv("VELOX_YOUTUBE_COOKIES_FILE")) != ""
	}
	return p.cfg.External.ResolveYouTubeCookiesPath() != "" ||
		strings.TrimSpace(os.Getenv("VELOX_YOUTUBE_COOKIES_FILE")) != ""
}

// tempRawPath returns a unique temp file path for yt-dlp downloads.
// The random suffix prevents concurrent requests for the same video ID
// from colliding (e.g. normal download + no_audio download on same video).
func (p *Pipeline) tempRawPath(outputName string) string {
	return filepath.Join(p.cfg.Storage.TempPath(), fmt.Sprintf("raw_%s_%s.mp4", outputName, fileutil.RandomString(8)))
}

func (p *Pipeline) formatTime(sec float64) string {
	d := time.Duration(sec * float64(time.Second))
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	ms := (d - s*time.Second) / time.Millisecond
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}
