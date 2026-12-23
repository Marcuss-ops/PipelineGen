// Package usecase — extraction_staging.go: the SOLE owner of "which seconds of
// the source do we download for a multi-segment YouTube extract?".
//
// Contract (September 2026, replaces the download-once full-source staging):
// an extraction downloads ONLY the seconds it publishes. The requested segment
// windows are merged into the fewest CONTIGUOUS blocks, every block is staged
// with ONE yt-dlp `--download-sections` call, and each segment is then cut
// locally from the block that contains it (a seek at
// `segmentStart - blockStart`, see ProcessSegmentCommand.PreDownloadedOffsetSec).
//
// Why not stage the whole source once (the previous P0.1 behaviour): it was the
// right answer to "N segments each spawn their own yt-dlp invocation" but the
// wrong answer to bytes. A 9-clip batch out of an hour-long interview pulled
// gigabytes to publish ~4 minutes, and the job's wall clock was dominated by
// that download. Merging the windows into blocks keeps the invocation count
// near 1 per request while fetching only the published seconds, so it dominates
// full-source staging on both axes.
//
// Why the block boundaries are exact source timestamps: the local cut subtracts
// the block start from an absolute segment timestamp, which is only correct if
// the staged file's PRESENTATION timeline starts exactly at the block start.
// yt-dlp stream-copies a plain section from the keyframe at or before the start
// (up to one GOP of padding), and its MP4 muxer hides that pre-roll behind the
// edit list so t=0 still presents the requested second (verified against the
// canonical ffmpeg 7.0.2 cutter). ForceKeyframes=true would also guarantee that
// timeline, but only by re-encoding the entire block with libx264 at staging
// time (~200 CPU-seconds per 40s 1080p block, measured 2026-12-21) for the
// canonical cutter to render it a second time. Staging therefore stream-copies
// and marks the block StreamCopied so the cutter renders (never -c copy, which
// would emit the hidden pre-roll).
//
// Network note (2026-12-21): googlevideo throttles any single open-ended HTTP
// response to ~1x playback bitrate (~155 KiB/s for 1080p DASH). ffmpeg's own
// default Range is open-ended, which made one 40s block take ~25s. The
// downloader passes -request_size (4 MiB) so ffmpeg fetches in bounded Ranges
// (~5-9 MiB/s measured) and the same block lands in ~0.5-1s.
//
// Concurrency contract: ExtractionService is a SHARED service across concurrent
// Extract() requests, so the staged receipts must never live on the service
// struct (a second request could overwrite or release the first request's
// token). stageSectionBlocks therefore returns the receipts to the caller,
// which keeps them on its OWN call stack and releases them (best-effort) after
// fanout completes. The FilesystemStager is already safe for concurrent access
// (keyed locking per stage ID), so no extra locking is needed here.
//
// The staged sections live with a 24h TTL (FilesystemStager default) and are
// released best-effort after fanout, so a hot retry within the TTL hits the
// cache instead of re-fetching the same window.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/acquisition"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

const (
	// sectionBlockGapToleranceSec merges two requested windows into ONE block
	// when they are separated by at most this many seconds.
	//
	// The trade is explicit: a second invocation has a fixed cost, while the
	// extra seconds ride along inside a download that is already running. That
	// fixed cost USED to be ~15-20s (repeated JS challenge/player API per
	// block); with the per-video metadata cache it is ~1-2s, so widening this
	// default is no longer automatically cheaper — 15s of extra 1080p is
	// several MiB. The EnvSectionBlockGapSeconds knob exists to benchmark the
	// trade on live jobs before changing the default (see the staging ticket).
	sectionBlockGapToleranceSec = 15

	// sectionStageConcurrency bounds how many blocks are staged in parallel.
	// Blocks are independent downloads, so they overlap; the process-wide
	// YouTube IP budget (downloader's youtube_gate) is what actually protects
	// the upstream, and this bound only keeps one request from opening an
	// unbounded number of ffmpeg/yt-dlp processes.
	sectionStageConcurrency = 4

	// sectionStageDownloadTimeout is the fallback bound for ONE staged section
	// fetch when RuntimeConfig leaves the knob unset. It is the historical
	// literal value, kept so a composition that does not configure the knob
	// behaves exactly as before.
	sectionStageDownloadTimeout = 12 * time.Minute

	// EnvSectionBlockGapSeconds / EnvSectionStageConcurrency expose the two
	// staging tuning knobs (15s merge tolerance and 4 parallel blocks) to the
	// deployment without a rebuild, so the tolerance/concurrency matrix can be
	// benchmarked in production. Unset/invalid keeps the defaults below.
	EnvSectionBlockGapSeconds  = "PIPELINEGEN_YOUTUBE_SECTION_BLOCK_GAP_SECONDS"
	EnvSectionStageConcurrency = "PIPELINEGEN_YOUTUBE_SECTION_STAGE_CONCURRENCY"
)

// sectionBlockGapTolerance resolves the merge tolerance (seconds) from the
// environment, falling back to sectionBlockGapToleranceSec.
func sectionBlockGapTolerance() float64 {
	if raw := strings.TrimSpace(os.Getenv(EnvSectionBlockGapSeconds)); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			return parsed
		}
	}
	return sectionBlockGapToleranceSec
}

// sectionStageConcurrencyLimit resolves the per-request block concurrency from
// the environment, falling back to sectionStageConcurrency.
func sectionStageConcurrencyLimit() int {
	if raw := strings.TrimSpace(os.Getenv(EnvSectionStageConcurrency)); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return sectionStageConcurrency
}

// sectionBlock is one merged, contiguous download window plus the segments it
// covers. StartSec/EndSec are ABSOLUTE source seconds; the staged file for this
// block maps t=0 to StartSec.
type sectionBlock struct {
	StartSec       float64
	EndSec         float64
	SegmentIndexes []int
}

// stagedSection is the staged file for one block. Path is the file the segments
// cut from locally; CleanupToken is the acquisition receipt the CALLER releases
// after fanout (concurrency contract in the package doc).
type stagedSection struct {
	Block        sectionBlock
	Path         string
	Facts        *mediaexec.MediaFacts
	CleanupToken string
	// StreamCopied is true when the block was fetched with ForceKeyframes=false:
	// yt-dlp stream-copies from the keyframe at or before Block.StartSec and the
	// MP4 muxer hides the pre-roll behind the presentation timeline (edit list),
	// so t=0 of the file still IS Block.StartSec — verified with the canonical
	// ffmpeg 7.0.2 cutter. The accurate-seek canonical render trims the hidden
	// pre-roll; a stream copy (CutCopy) would emit it instead, so consumers of a
	// StreamCopied block must render (CutModeNormalize), never cut-copy.
	StreamCopied bool
	// WholeSource is true when the staged bytes are the COMPLETE raw source
	// (acquisition reported a certified SourceWindow) instead of the block.
	// It is not cosmetic: a whole source maps segment seconds to the SAME
	// absolute seconds in the file, while a block maps them to (start - block
	// start). Mixing the two silently publishes the wrong seconds of the
	// video, so the offset every consumer uses is derived from this flag and
	// nowhere else.
	WholeSource bool
}

// stagedBlockOutcome distinguishes a block for which shared acquisition was
// attempted and failed from a block that could not be staged at all (for
// example, because no stager is configured). Only the latter may use the
// legacy per-segment downloader: retrying every segment after one shared
// failure multiplies requests to the same source.
type stagedBlockOutcome struct {
	Section   *stagedSection
	Source    segmentSource
	Err       error
	Attempted bool
}

func sectionStagingRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}

// segmentSource is the per-segment resolution of stagedSection: the file the
// segment is cut from and the absolute source second that maps to its t=0.
// The zero value means "no staged section for this segment", which every
// consumer MUST treat as "fall back to the per-segment yt-dlp path".
type segmentSource struct {
	Path         string
	OffsetSec    float64
	Facts        *mediaexec.MediaFacts
	StreamCopied bool
}

// FullSourceStager exposes the acquisition stager that stages source windows,
// without breaking encapsulation. Returns nil when the use case is nil.
func (u *ProcessYouTubeSegmentUseCase) FullSourceStager() acquisition.SourceStager {
	if u == nil {
		return nil
	}
	return u.media.Stager
}

// ProbeSourceFacts probes a staged section ONCE and returns the immutable facts
// the CutModeResolver needs. It is the single-probe owner of the extraction
// fanout: every segment of a block reads the SAME immutable facts instead of
// re-probing the file per segment. A nil FFProbe port or any probe error
// returns (nil, err) — the caller degrades the segment to CutModeNormalize
// (fail-closed, no unproven stream-copy).
func (u *ProcessYouTubeSegmentUseCase) ProbeSourceFacts(ctx context.Context, localPath string) (*mediaexec.MediaFacts, error) {
	if u == nil || u.media.FFProbe == nil || localPath == "" {
		return nil, nil
	}
	facts, err := u.media.FFProbe.ProbeFacts(ctx, localPath)
	if err != nil {
		return nil, err
	}
	return facts, nil
}

// sectionBlocksForSegments merges the requested segment windows into the fewest
// contiguous blocks, in ascending start order.
//
// Two windows land in the same block when the later one starts at most
// sectionBlockGapToleranceSec after the block currently ends; overlapping and
// touching windows always merge. A segment whose timestamps do not parse, or
// whose window is inverted/empty, is DELIBERATELY left out of every block: it
// then gets no staged source and falls back to the per-segment yt-dlp path,
// where step1_BuildClipID reports the typed invalid-timestamp error exactly as
// before. Guessing a window for an unparseable segment would download the wrong
// seconds and silently publish them.
//
// SegmentIndexes keeps the CALLER's segment order, so a consumer can map
// `segmentSources[i]` back onto `segments[i]` without re-sorting.
func sectionBlocksForSegments(segments []youtubetypes.Segment) []sectionBlock {
	indexes := make([]int, len(segments))
	for i := range segments {
		indexes[i] = i
	}
	return sectionBlocksForSegmentIndexes(segments, indexes)
}

// sectionBlocksForSegmentIndexes plans only the selected segments while keeping
// their indexes in the original request slice. This lets callers avoid staging
// cache hits without changing the block-to-result mapping used by fanout.
func sectionBlocksForSegmentIndexes(segments []youtubetypes.Segment, indexes []int) []sectionBlock {
	type window struct {
		start, end float64
		index      int
	}
	windows := make([]window, 0, len(indexes))
	for _, i := range indexes {
		if i < 0 || i >= len(segments) {
			continue
		}
		seg := segments[i]
		// ParseTimestamp is the SAME parser step1_BuildClipID uses, so the block
		// boundaries can never disagree with the windows the clips are cut at.
		start, startErr := textutil.ParseTimestamp(seg.Start)
		if startErr != nil {
			continue
		}
		end, endErr := textutil.ParseTimestamp(seg.End)
		if endErr != nil || end <= start || start < 0 {
			continue
		}
		windows = append(windows, window{start: float64(start), end: float64(end), index: i})
	}
	if len(windows) == 0 {
		return nil
	}
	sort.SliceStable(windows, func(a, b int) bool {
		if windows[a].start != windows[b].start {
			return windows[a].start < windows[b].start
		}
		return windows[a].end < windows[b].end
	})

	blocks := make([]sectionBlock, 0, len(windows))
	for _, w := range windows {
		last := len(blocks) - 1
		if last >= 0 && w.start <= blocks[last].EndSec+sectionBlockGapTolerance() {
			if w.end > blocks[last].EndSec {
				blocks[last].EndSec = w.end
			}
			blocks[last].SegmentIndexes = append(blocks[last].SegmentIndexes, w.index)
			continue
		}
		blocks = append(blocks, sectionBlock{
			StartSec:       w.start,
			EndSec:         w.end,
			SegmentIndexes: []int{w.index},
		})
	}
	return blocks
}

// sectionDownloadString renders the yt-dlp `--download-sections` value for one
// block: `*HH:MM:SS-HH:MM:SS` (the `*` prefix selects an absolute time range).
//
// Whole-second precision is exact here, not a rounding: segment timestamps are
// parsed with textutil.ParseTimestamp (integer seconds) and the block
// boundaries are those same integers, so no sub-second information exists to
// lose. FormatSecondsToTimestamp is the canonical HH:MM:SS formatter (pkg
// textutil is the leaf owner; the stock sections_only path renders the same
// shape via its own millisecond formatter).
func sectionDownloadString(start, end float64) string {
	return fmt.Sprintf("*%s-%s",
		textutil.FormatSecondsToTimestamp(int(start)),
		textutil.FormatSecondsToTimestamp(int(end)),
	)
}

// stageSectionBlocks stages every merged block with ONE sectioned download
// each, in parallel (bounded by sectionStageConcurrency).
//
// Fail-soft by design (godlike/07 honest degradation, not fake availability):
// a block whose Prepare fails is reported as an attempted failure, so only
// its windows fail and the request does not multiply one shared failure into
// per-segment downloads. If staging is not applicable or wired, the zero
// outcome preserves the pre-existing per-segment path. A staging failure is
// never silently reported as "staged".
//
// Returns nil when staging is not applicable at all: nil service/request, no
// blocks, or no stager wired. Nothing is stored on the shared service — the
// receipts belong to the caller's stack (concurrency contract).
func (s *ExtractionService) stageSectionBlocks(ctx context.Context, req *youtubetypes.ExtractRequest, videoID string, blocks []sectionBlock) []stagedSection {
	return s.stageSectionBlocksStreaming(ctx, req, videoID, blocks, nil)
}

// stageSectionBlocksStreaming reports each block as soon as it succeeds or
// fails, allowing dependent cuts to begin while other blocks are downloading.
// Receipts remain returned to and owned by the caller's Extract invocation.
func (s *ExtractionService) stageSectionBlocksStreaming(
	ctx context.Context,
	req *youtubetypes.ExtractRequest,
	videoID string,
	blocks []sectionBlock,
	onReady func(sectionBlock, stagedBlockOutcome),
) []stagedSection {
	notify := func(block sectionBlock, outcome stagedBlockOutcome) {
		if onReady != nil {
			onReady(block, outcome)
		}
	}
	if s == nil || req == nil || s.processSeg == nil || len(blocks) == 0 {
		for _, block := range blocks {
			notify(block, stagedBlockOutcome{})
		}
		return nil
	}
	stager := s.processSeg.FullSourceStager()
	if stager == nil {
		if s.log != nil {
			s.log.Debug("youtube section staging skipped: SourceStager not wired; segments use per-segment yt-dlp",
				zap.String("video_id", videoID))
		}
		for _, block := range blocks {
			notify(block, stagedBlockOutcome{})
		}
		return nil
	}
	url := strings.TrimSpace(req.URL)
	if url == "" {
		for _, block := range blocks {
			notify(block, stagedBlockOutcome{})
		}
		return nil
	}

	// A staged section is the same time-range fetch the per-segment path runs,
	// so it is bounded by the same configured knob; the 12m default is the
	// historical value kept for compositions that leave the knob unset.
	sectionTimeout := sectionStageDownloadTimeout
	if s.cfg.SectionDownloadTimeoutSeconds > 0 {
		sectionTimeout = time.Duration(s.cfg.SectionDownloadTimeoutSeconds) * time.Second
	}

	concurrency := sectionStageConcurrencyLimit()
	if concurrency > len(blocks) {
		concurrency = len(blocks)
	}
	// blocks are already merged and non-overlapping, so their durations sum to
	// the whole-video coverage the cold mirror gate needs. Without this, each
	// block would see only its own window and a dense multi-block video would
	// never authorize the single full-source fetch (RJ-02 mirror follow-up).
	var requestedCoverageSeconds float64
	for _, block := range blocks {
		if block.EndSec > block.StartSec {
			requestedCoverageSeconds += block.EndSec - block.StartSec
		}
	}
	sem := make(chan struct{}, concurrency)
	staged := make([]*stagedSection, len(blocks))
	var wg sync.WaitGroup
	// Count finished blocks (successful or not) so the broker job shows the
	// download phase moving instead of a frozen 5%.
	var stagedBlocks atomic.Int64
	for i, block := range blocks {
		i, block := i, block
		wg.Add(1)
		go func() {
			defer func() {
				counted := stagedBlocks.Add(1)
				youtubetypes.ReportProgress(ctx, youtubetypes.ProgressStageStaging, int(counted), len(blocks))
			}()
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				notify(block, stagedBlockOutcome{Err: ctx.Err()})
				return
			}
			defer func() { <-sem }()

			section := sectionDownloadString(block.StartSec, block.EndSec)
			// Stream-copy the section (ForceKeyframes=false) instead of forcing
			// keyframes: --force-keyframes-at-cuts makes yt-dlp re-encode the
			// whole block with libx264 (~200 CPU-seconds per 40s 1080p block at
			// default settings) only for the canonical cutter to render it again.
			// With stream copy the muxer keeps the requested second as the
			// presentation origin (the keyframe pre-roll is hidden behind the MP4
			// edit list), so t=0 of the staged file is still block.StartSec and
			// the block-relative seek model is unchanged. Consumers are told it
			// was stream-copied so they render instead of cut-copying the
			// hidden pre-roll.
			source := acquisition.SourceRef{
				URL:             url,
				DownloadSection: section,
				ForceKeyframes:  false,
				MergeFormat:     "mp4",
				PolicyVersion:   ProcessSegmentPolicyVersion,
			}
			prepareCtx, err := stager.Prepare(ctx, acquisition.PrepareRequest{
				Source:                   source,
				CallerRef:                "youtube.extract.section:" + videoID,
				IdempotencyKey:           acquisition.DeriveIdempotencyKey(source),
				Timeout:                  sectionTimeout,
				TTL:                      24 * time.Hour,
				VideoBlockCount:          len(blocks),
				RequestedCoverageSeconds: requestedCoverageSeconds,
			})
			if err != nil {
				if s.log != nil {
					s.log.Warn("youtube section staging failed; those segments fail without per-segment download fan-out",
						zap.String("video_id", videoID),
						zap.String("section", section),
						zap.Error(err))
				}
				notify(block, stagedBlockOutcome{Err: err, Attempted: true})
				return
			}
			if prepareCtx == nil || prepareCtx.LocalPath == "" {
				notify(block, stagedBlockOutcome{Err: errors.New("source stager returned no local path"), Attempted: true})
				return
			}
			var facts *mediaexec.MediaFacts
			if probed, probeErr := s.processSeg.ProbeSourceFacts(ctx, prepareCtx.LocalPath); probeErr != nil {
				if s.log != nil {
					s.log.Debug("staged section probe failed; its segments normalize (fail-closed, no unproven stream-copy)",
						zap.String("video_id", videoID),
						zap.String("section", section),
						zap.Error(probeErr))
				}
			} else {
				facts = probed
			}
			// The acquisition layer certifies a SourceWindow ONLY when the staged
			// bytes are the whole source (mirror hit). Without it the file starts at
			// the block, and consumers must seek block-relative instead.
			streamCopied := prepareCtx.SourceWindow == nil && !source.ForceKeyframes
			// A block file that came back shorter than its window means the source
			// ended before the window did (EOF truncation). Refuse the block here
			// instead of cutting a short clip that only fails later in ffprobe.
			if facts != nil {
				if shortfall, truncated := stagedBlockTruncated(block, facts.DurationSeconds, block.EndSec-block.StartSec, prepareCtx.SourceWindow != nil); truncated {
					truncErr := NewExtractionError(
						FailureCodeSectionStagingTruncated, false,
						fmt.Sprintf("staged section %s truncated by the source EOF: requested %.1fs, got %.1fs (shortfall %.1fs)",
							section, block.EndSec-block.StartSec, facts.DurationSeconds, shortfall), nil)
					if s.log != nil {
						s.log.Warn("youtube staged section truncated; refusing to cut a short clip",
							zap.String("video_id", videoID),
							zap.String("section", section),
							zap.Float64("requested_seconds", block.EndSec-block.StartSec),
							zap.Float64("staged_seconds", facts.DurationSeconds))
					}
					notify(block, stagedBlockOutcome{Err: truncErr, Attempted: true})
					return
				}
			}
			ready := &stagedSection{
				Block:        block,
				Path:         prepareCtx.LocalPath,
				Facts:        facts,
				CleanupToken: prepareCtx.CleanupToken,
				StreamCopied: streamCopied,
				WholeSource:  prepareCtx.SourceWindow != nil,
			}
			staged[i] = ready
			notify(block, stagedBlockOutcome{Section: ready, Attempted: true})
			if s.log != nil {
				s.log.Info("youtube section staged",
					zap.String("video_id", videoID),
					zap.String("section", section),
					zap.String("local_path", prepareCtx.LocalPath),
					zap.Int64("size_bytes", prepareCtx.SizeBytes),
					zap.Int("segments", len(block.SegmentIndexes)),
					zap.Bool("stream_copied", streamCopied),
					// whole_source=true means the block was served by the full-source
					// mirror: no block encode happened and segments seek absolutely.
					zap.Bool("whole_source", prepareCtx.SourceWindow != nil))
			}
		}()
	}
	wg.Wait()

	out := make([]stagedSection, 0, len(blocks))
	for _, sec := range staged {
		if sec != nil {
			out = append(out, *sec)
		}
	}
	return out
}

// segmentSourcesFromStaged projects the staged blocks onto the CALLER's segment
// slice: entry i describes the file segment i is cut from and the absolute
// source second that maps to t=0 of that file. Segments covered by no staged
// block (staging skipped or failed) keep the zero value, which every consumer
// reads as "download this one per-segment".
func segmentSourcesFromStaged(segmentCount int, staged []stagedSection) []segmentSource {
	sources := make([]segmentSource, segmentCount)
	for _, sec := range staged {
		for _, idx := range sec.Block.SegmentIndexes {
			if idx < 0 || idx >= segmentCount {
				continue
			}
			// Whole source: t=0 of the file is t=0 of the video, so the segment is
			// cut at its ABSOLUTE second. Block file: presentation t=0 is the block
			// start, so the seek is relative to the block start.
			offsetSec := sec.Block.StartSec
			if sec.WholeSource {
				offsetSec = 0
			}
			sources[idx] = segmentSource{
				Path:         sec.Path,
				OffsetSec:    offsetSec,
				Facts:        sec.Facts,
				StreamCopied: sec.StreamCopied,
			}
		}
	}
	return sources
}

// releaseStagedSections releases every staged receipt, best-effort: the fanout
// has already produced its artifacts, so a release error is logged and never
// turned into a job failure (the 24h TTL sweeps anything left behind).
func (s *ExtractionService) releaseStagedSections(ctx context.Context, stager acquisition.SourceStager, staged []stagedSection) {
	if stager == nil {
		return
	}
	for _, sec := range staged {
		if sec.CleanupToken == "" {
			continue
		}
		if err := stager.Release(ctx, sec.CleanupToken); err != nil && s != nil && s.log != nil {
			s.log.Debug("release staged youtube section after fanout", zap.Error(err))
		}
	}
}
