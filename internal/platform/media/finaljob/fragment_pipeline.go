package finaljob

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	segment "github.com/Marcuss-ops/PipelineGen/internal/kernel/media/finaljob"
)

// Fragment pipeline: what one handoff measured while producing fragments, and
// the ffmpeg commands that cut a certified window or encode one.

// Handoff-scoped attribution: the statistics a receipt reports and the scope that
// keeps two concurrent handoffs from reading each other's work.
// NewHandoffScope allocates the identity of one handoff. Everything recorded
// under it is readable through Timing(scope) and belongs to that handoff alone.
func (p *SegmentPreparer) NewHandoffScope() uint64 {
	if p == nil {
		return 0
	}
	return p.scopeSeq.Add(1)
}

// BeginHandoff allocates this handoff's scope and returns a context that
// carries it. Fragment work records under that scope, and Timing(scope) reads
// only this handoff's contribution, so two concurrent handoffs cannot report
// each other's bytes or milliseconds in their receipts.
func (p *SegmentPreparer) BeginHandoff(ctx context.Context) (context.Context, uint64) {
	scope := p.NewHandoffScope()
	return withFinalJobHandoffScope(ctx, scope), scope
}

// Timing returns the receipt block of ONE handoff: its own counters and its own
// windows. It is deliberately not a difference of process-wide snapshots, so a
// concurrent handoff finishing between two reads cannot leak into this receipt.
func (p *SegmentPreparer) Timing(scope uint64) segment.SegmentPrepTiming {
	if p == nil || scope == 0 {
		return segment.SegmentPrepTiming{}
	}
	p.mu.Lock()
	stats, ok := p.scoped[scope]
	p.mu.Unlock()
	if !ok {
		return segment.SegmentPrepTiming{}
	}
	return stats.timing()
}

func (p *SegmentPreparer) recordWindow(ctx context.Context, window finalJobSegmentWindow) {
	if p == nil {
		return
	}
	window.scope = finalJobHandoffScope(ctx)
	p.record(ctx, func(s *finalJobSegmentStats) {
		s.windows = append(s.windows, window)
		if over := len(s.windows) - finalJobMaxReportedWindows; over > 0 {
			s.windows = append([]finalJobSegmentWindow(nil), s.windows[over:]...)
		}
	})
}

// timing projects one accumulator onto the receipt block. The windows were
// recorded under this scope, so there is nothing to filter out here.
func (s finalJobSegmentStats) timing() segment.SegmentPrepTiming {
	timing := segment.SegmentPrepTiming{
		Segments:     s.segments,
		Reused:       s.reused,
		Cached:       s.cached,
		Derived:      s.derived,
		Copied:       s.copied,
		DownloadMS:   s.downloadMS,
		EncodeMS:     s.encodeMS,
		VerifyMS:     s.verifyMS,
		PublishMS:    s.publishMS,
		Bytes:        s.bytes,
		PaddedFrames: s.paddedFrames,
	}
	for _, window := range s.windows {
		timing.Windows = append(timing.Windows, segment.SegmentPrepWindow{
			SegmentID:    window.segmentID,
			SourceSHA256: window.sourceSHA,
			Normalized:   window.normalized,
			Reason:       window.reason,
			Path:         window.path,
			Frames:       window.frames,
			DownloadMS:   window.downloadMS,
			CopyMS:       window.copyMS,
			EncodeMS:     window.encodeMS,
			VerifyMS:     window.verifyMS,
			PublishMS:    window.publishMS,
			Bytes:        window.bytes,
			PaddedFrames: window.paddedFrames,
		})
	}
	// Deterministic receipt: four lanes finish in whatever order the CPU
	// decides, but the same work must serialize to the same payload.
	sort.SliceStable(timing.Windows, func(i, j int) bool {
		if timing.Windows[i].SegmentID != timing.Windows[j].SegmentID {
			return timing.Windows[i].SegmentID < timing.Windows[j].SegmentID
		}
		return timing.Windows[i].Path < timing.Windows[j].Path
	})
	return timing
}

// Totals snapshots the accumulator (copy-on-read: the caller keeps a value).
func (p *SegmentPreparer) Totals() finalJobSegmentStats {
	if p == nil {
		return finalJobSegmentStats{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats
}

// record applies one update to the process aggregate AND to the handoff that
// produced it. The aggregate is the log surface; the scoped entry is what a
// receipt reads, so the two can never disagree about whose work this was.
func (p *SegmentPreparer) record(ctx context.Context, update func(*finalJobSegmentStats)) {
	scope := finalJobHandoffScope(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	update(&p.stats)
	if scope == 0 {
		return
	}
	if p.scoped == nil {
		p.scoped = make(map[uint64]finalJobSegmentStats)
	}
	entry := p.scoped[scope]
	update(&entry)
	p.scoped[scope] = entry
	p.evictScopesLocked(scope)
}

// evictScopesLocked drops the oldest handoff that is not the one being written,
// so the map stays bounded without a slow handoff losing its own receipt.
func (p *SegmentPreparer) evictScopesLocked(current uint64) {
	if len(p.scoped) <= finalJobMaxScopedHandoffs {
		return
	}
	var victim uint64
	found := false
	for scope := range p.scoped {
		if scope == current {
			continue
		}
		if !found || scope < victim {
			victim, found = scope, true
		}
	}
	if found {
		delete(p.scoped, victim)
	}
}

const finalJobMaxScopedHandoffs = 64

// finalJobSegmentStats is one handoff's accumulator behind the receipt's
// segment_prep block (and, as the process aggregate, the log surface): every
// field is only ever added to by work recorded under that scope, so two
// concurrent runs can never report each other's fragments as their own.
type finalJobSegmentStats struct {
	segments   int
	reused     int
	cached     int
	derived    int
	copied     int
	downloadMS int64
	encodeMS   int64
	verifyMS   int64
	publishMS  int64
	bytes      int64
	// paddedFrames counts tail frames cloned to reach a window the source could
	// not supply. It stays zero when every requested frame existed.
	paddedFrames int64
	// windows is the per-fragment attribution behind the aggregate above.
	windows []finalJobSegmentWindow
}

// finalJobSegmentWindow is one fragment's measured cost, tagged with the handoff
// scope that asked for it. The aggregate accumulator cannot answer "was this
// window copied or encoded?": `encode_ms` sums both, because a packet copy is
// reported there to keep one meaning per field. These records keep the two
// apart without changing that meaning.
type finalJobSegmentWindow struct {
	scope     uint64
	segmentID string
	// sourceSHA names the bytes this window was cut from, so a slow window can
	// be tied back to a source instead of only to its own duration. The receipt
	// is the only place that mapping exists once the temp files are gone.
	sourceSHA string
	// normalized records that the encoder rebuilt the delivery geometry for this
	// window (resolution, frame rate, chroma). It distinguishes a slow scale from
	// a slow cut without a second probe.
	normalized bool
	path       string
	// reason names the fact that blocked the cheapest lane for this window.
	// Empty on a reused, cached, copied or derived window: those did not fall
	// back, so there is nothing to explain.
	reason       string
	frames       int64
	downloadMS   int64
	copyMS       int64
	encodeMS     int64
	verifyMS     int64
	publishMS    int64
	bytes        int64
	paddedFrames int64
}

// finalJobMaxReportedWindows bounds the per-window list a single receipt can
// carry. It is a diagnostic surface: a run with more wins than this keeps the
// most recent ones instead of growing the receipt without limit.
const finalJobMaxReportedWindows = 4096

// finalJobHandoffScopeKey carries the handoff identity to the prepare calls, so
// a window is attributed to the run that asked for it rather than to whichever
// run happened to snapshot the accumulator next.
type finalJobHandoffScopeKey struct{}

func withFinalJobHandoffScope(ctx context.Context, scope uint64) context.Context {
	if scope == 0 || ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, finalJobHandoffScopeKey{}, scope)
}

func finalJobHandoffScope(ctx context.Context) uint64 {
	if ctx == nil {
		return 0
	}
	scope, _ := ctx.Value(finalJobHandoffScopeKey{}).(uint64)
	return scope
}

// Fragment production: the ffmpeg commands that cut a certified window by packet copy
// or encode one into an assembly-ready fragment.
// remuxTaggedFragment copies the certified bitstream into a distinct container.
// No pixel is decoded: the tag lives in the container metadata, so the pictures,
// the keyframes and the closed GOP are exactly the ones the source certified.
func (p *SegmentPreparer) remuxTaggedFragment(ctx context.Context, source, output, tag string) error {
	ffmpeg := p.ffmpeg
	if ffmpeg == "" {
		var err error
		ffmpeg, err = exec.LookPath("ffmpeg")
		if err != nil {
			return fmt.Errorf("ffmpeg is required to derive a duplicate placement: %w", err)
		}
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", source,
		"-map", "0:v:0", "-an", "-c", "copy",
		// Same timing grid as the encoder path, so a downstream probe sees the
		// certified fraction-of-a-second timing and not a rounded one.
		"-video_track_timescale", strconv.Itoa(finalJobDelivery.VideoTimeBase.Den),
		"-map_metadata", "-1",
		"-metadata", "chronon_placement=" + tag,
		// MP4 only writes a non-standard key when use_metadata_tags is set;
		// without it the tag is silently dropped and the copy would certify the
		// SAME bytes as its source, which the plan refuses.
		"-avoid_negative_ts", "make_zero",
		"-movflags", "+faststart+use_metadata_tags",
		output,
	}
	outputBytes, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("derive duplicate placement by packet copy: %w: %s", err, strings.TrimSpace(string(outputBytes)))
	}
	return nil
}

func (p *SegmentPreparer) fragmentEncoderSettings() (string, string, error) {
	codec := strings.TrimSpace(p.policy.Codec)
	preset := strings.TrimSpace(p.policy.Preset)
	// A fragment certificate compares the emitted avcC to the canonical
	// libx264 identity. NVENC (and any other libx264 preset) emits a different
	// SPS/PPS under the same nominal profile, so admitting it here would move
	// the rejection to the remote mux. Fail before writing a single frame.
	if !kernelmedia.IsCanonicalVideoEncoder(codec, preset, p.policy.CRF) {
		return "", "", fmt.Errorf("final-job fragment requires the canonical %s/%s/%d encoder, got %q/%q/%d: only that lane emits the certified avcC",
			kernelmedia.CanonicalVideoCodec, kernelmedia.CanonicalVideoPreset, kernelmedia.CanonicalVideoCRF,
			codec, preset, p.policy.CRF)
	}
	return kernelmedia.CanonicalVideoCodec, kernelmedia.CanonicalVideoPreset, nil
}

// finalJobFragmentVideoFilter is the ONE composition of the encoder's video
// filters. Geometry normalization is optional; tpad is added ONLY for the frames
// the source does not have, so a window fully inside the source is encoded with
// no tail-cloning filter at all. It is pure so the padding contract can be
// pinned without running ffmpeg.
func finalJobFragmentVideoFilter(normalizeGeometry bool, padFrames int64) string {
	filters := make([]string, 0, 2)
	if normalizeGeometry {
		filters = append(filters, fmt.Sprintf("fps=%d/%d,scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,format=%s",
			finalJobDelivery.FPS.Num, finalJobDelivery.FPS.Den,
			finalJobDelivery.Width, finalJobDelivery.Height,
			finalJobDelivery.Width, finalJobDelivery.Height,
			finalJobDelivery.PixelFormat))
	}
	if padFrames > 0 {
		filters = append(filters, "tpad=stop_mode=clone:stop_duration="+
			strconv.FormatFloat(float64(padFrames)/float64(finalJobSegmentFPS), 'f', 6, 64))
	}
	return strings.Join(filters, ",")
}

func (p *SegmentPreparer) encodeFragment(ctx context.Context, source, output string, request segment.VideoSegmentRequest, normalizeGeometry bool, padFrames int64) error {
	ffmpeg := p.ffmpeg
	if ffmpeg == "" {
		var err error
		ffmpeg, err = exec.LookPath("ffmpeg")
		if err != nil {
			return fmt.Errorf("ffmpeg is required to prepare local final-job fragments: %w", err)
		}
	}
	codec, preset, err := p.fragmentEncoderSettings()
	if err != nil {
		return err
	}
	hardware := strings.Contains(strings.ToLower(codec), "nvenc")
	start := float64(request.SourceInUS) / 1_000_000
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-ss", strconv.FormatFloat(start, 'f', 6, 64), "-i", source,
	}
	if videoFilter := finalJobFragmentVideoFilter(normalizeGeometry, padFrames); videoFilter != "" {
		args = append(args, "-vf", videoFilter)
	}
	args = append(args, "-map", "0:v:0", "-an")
	args = append(args,
		// Bound output by the plan's exact frame count. Do not use -t here:
		// timestamp rounding at a short source boundary can cut the last planned
		// frame. tpad, when present, only supplies the MEASURED shortfall (see
		// finalJobFragmentVideoFilter); the cap prevents any longer freeze.
		"-frames:v", strconv.FormatInt(request.FrameCount, 10), "-vsync", "cfr",
		"-c:v", codec, "-preset", preset,
	)
	if hardware {
		args = append(args, "-rc", "vbr", "-cq", strconv.Itoa(p.policy.CRF), "-b:v", "0")
	} else {
		args = append(args, "-crf", strconv.Itoa(p.policy.CRF))
	}
	args = append(args,
		"-profile:v", finalJobDelivery.VideoProfile, "-level:v", finalJobDelivery.VideoLevel,
		"-pix_fmt", finalJobDelivery.PixelFormat, "-r", strconv.Itoa(finalJobDelivery.FPS.Num),
		"-g", strconv.FormatInt(finalJobSegmentGOP, 10),
	)
	// sc_threshold and keyint_min are libx264 private options; NVENC has its own
	// scene-cut switch. The certified stream needs the same fixed GOP either way.
	if hardware {
		args = append(args, "-no-scenecut", "1")
	} else {
		// The colour VUI and refs count are part of the certified avcC. A
		// re-encode of a legacy overlay (for example one carrying the sRGB
		// transfer tag) must overwrite them, not inherit them from the source.
		args = append(args,
			"-keyint_min", strconv.FormatInt(finalJobSegmentGOP, 10),
			"-sc_threshold", "0",
			"-refs", "1",
			"-x264-params", fmt.Sprintf("scenecut=0:open-gop=0:keyint=%d:min-keyint=%d", finalJobSegmentGOP, finalJobSegmentGOP),
		)
	}
	args = append(args,
		"-bf", "0", "-flags", "+cgop",
		"-colorspace", finalJobDelivery.ColorSpace,
		"-color_primaries", finalJobDelivery.ColorPrimaries,
		"-color_trc", finalJobDelivery.ColorTransfer,
		"-color_range", finalJobDelivery.ColorRange,
		"-video_track_timescale", strconv.Itoa(finalJobDelivery.VideoTimeBase.Den), "-map_metadata", "-1",
	)
	movflags := "+faststart"
	if tag := strings.TrimSpace(request.PlacementTag); tag != "" {
		// Same pictures, distinct container: a placement tag gives a second
		// placement its own certified object without touching a pixel. The
		// metadata flag is required, or MP4 drops the key and the copy would
		// certify the source bytes.
		args = append(args, "-metadata", "chronon_placement="+tag)
		movflags = "+faststart+use_metadata_tags"
	}
	args = append(args, "-movflags", movflags, output)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	outputBytes, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("encode assembly-ready fragment: %w: %s", err, strings.TrimSpace(string(outputBytes)))
	}
	return nil
}

func (p *SegmentPreparer) copyCertifiedWindow(ctx context.Context, source, output string, request segment.VideoSegmentRequest) error {
	ffmpeg := p.ffmpeg
	if ffmpeg == "" {
		var err error
		ffmpeg, err = exec.LookPath("ffmpeg")
		if err != nil {
			return fmt.Errorf("ffmpeg is required to copy final-job windows: %w", err)
		}
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-ss", strconv.FormatFloat(float64(request.SourceInUS)/1_000_000, 'f', 6, 64), "-i", source,
		"-map", "0:v:0", "-an", "-c", "copy", "-frames:v", strconv.FormatInt(request.FrameCount, 10),
		"-video_track_timescale", strconv.Itoa(finalJobDelivery.VideoTimeBase.Den), "-map_metadata", "-1",
		// The certificate is derived, so the zero start it promises is forced
		// by the muxer instead of being re-probed afterwards.
		"-avoid_negative_ts", "make_zero", "-movflags", "+faststart", output}
	out, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("copy certified final-job window: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// finalJobWindowOnGOPGrid reports whether the requested window starts exactly on
// a GOP boundary. Only the geometry is checked here, because whether that
// boundary is a real keyframe is a property of the bytes, not of the request:
// it is answered by the source census immediately before the copy.
func finalJobWindowOnGOPGrid(request segment.VideoSegmentRequest) bool {
	return request.SourceInUS >= 0 && request.SourceInUS%2_000_000 == 0 && request.FrameCount > 0
}
