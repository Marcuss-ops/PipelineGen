package finaljob

// LocalClipSubmitter is the official local final assembler for clip-only runs
// (ST-02 / VS-17). It builds the final MP4 from the certified localized renders
// in canonical timeline order using EffectiveVideoSegments() and muxes the
// certified final audio, then returns the same durable receipt shape as the
// remote Master.
//
// It is selected by finalization.mode=local|auto (default remote). Plans that
// require stock window preparation (mixed/stock_only/stock_bindings), overlays,
// or segments lacking a rendered visual are refused (auto falls back to the
// Master).

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	mediaprobe "github.com/Marcuss-ops/PipelineGen/internal/platform/media/probe"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
)

// LocalClipFinalizerConfig wires the local assembler.
const (
	localClipFPS         = 24
	localClipTimescale   = 90000
	localClipHalfFrameUS = int64(20_000) // ~0.5 frame at 24fps (20.83ms)
)

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// usToFrame converts a canonical timeline timestamp in microseconds to the
// nearest 24fps frame index using exact integer half-up rounding.
func usToFrame(us int64) int64 {
	if us <= 0 {
		return 0
	}
	return (us*localClipFPS + 500_000) / 1_000_000
}

// FinalMediaProbe reports the presented stream durations of an assembled MP4.
type FinalMediaProbe struct {
	VideoDurationUS int64
	AudioDurationUS int64
}

// FinalMediaProber measures the assembled MP4 streams. It is injectable so
// tests can simulate a 48-frame mismatch without a real encode (CF-02).
type FinalMediaProber func(ctx context.Context, path string) (FinalMediaProbe, error)

type LocalClipFinalizerConfig struct {
	FFmpegPath string
	TempRoot   string
	// Runner is injectable for tests; nil uses os/exec directly.
	Runner func(ctx context.Context, name string, args ...string) error
	// Probe verifies the assembled MP4 stream durations before SUCCEEDED.
	// Nil uses ffprobe on the real path; when Runner is injected and Probe is
	// nil the verification is skipped so hermetic tests keep working.
	Probe FinalMediaProber
}

// LocalClipSubmitter implements FinalJobSubmitter for clip-only runs.
type LocalClipSubmitter struct {
	ffmpeg   string
	useNVENC bool
	tempRoot string
	run      func(ctx context.Context, name string, args ...string) error
	probe    FinalMediaProber
	// profileErr records a failed synthetic encode probe. A binary that merely
	// LISTS h264_nvenc can still reject the exact -rc/-cq combination used by
	// trim (SL-15); routing must know before the first real segment.
	profileErr error
}

func ffmpegSupportsNVENC(path string) bool {
	out, err := exec.Command(path, "-hide_banner", "-encoders").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "h264_nvenc")
}

// probeVideoEncodeProfile runs one synthetic black frame through the exact
// encode arguments used by trim. stdin/stdout are discarded and stderr is
// bounded by the injected runner, so a broken driver fails before any real
// source window has been cut.
func probeVideoEncodeProfile(ctx context.Context, ffmpeg string, encodeArgs []string, run func(context.Context, string, ...string) error) error {
	if run == nil {
		return nil
	}
	args := []string{"-hide_banner", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=16x16:r=1", "-frames:v", "1"}
	args = append(args, encodeArgs...)
	args = append(args, "-f", "null", "-")
	return run(ctx, ffmpeg, args...)
}

// NewLocalClipSubmitter wires the local submitter and verifies the selected
// encoder profile with a one-frame probe. The probe is skipped for injected
// runners so unit tests stay hermetic.
func NewLocalClipSubmitter(cfg LocalClipFinalizerConfig) *LocalClipSubmitter {
	ffmpeg := strings.TrimSpace(cfg.FFmpegPath)
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	useNVENC := true
	run := cfg.Runner
	if run == nil {
		if !ffmpegSupportsNVENC(ffmpeg) {
			if _, err := os.Stat("/usr/bin/ffmpeg"); err == nil && ffmpegSupportsNVENC("/usr/bin/ffmpeg") {
				ffmpeg = "/usr/bin/ffmpeg"
				useNVENC = true
			} else {
				useNVENC = false
			}
		}
		run = func(ctx context.Context, name string, args ...string) error {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdout = io.Discard
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				tail := strings.TrimSpace(stderr.String())
				if len(tail) > 800 {
					tail = tail[len(tail)-800:]
				}
				if tail != "" {
					return fmt.Errorf("%s %s: %w (stderr: %s)", name, strings.Join(args, " "), err, tail)
				}
				return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
			}
			return nil
		}
	}
	probe := cfg.Probe
	if probe == nil && cfg.Runner == nil {
		probe = ffprobeMP4Durations
	}
	submitter := &LocalClipSubmitter{ffmpeg: ffmpeg, useNVENC: useNVENC, tempRoot: strings.TrimSpace(cfg.TempRoot), run: run, probe: probe}
	if cfg.Runner == nil {
		probeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if useNVENC {
			if err := probeVideoEncodeProfile(probeCtx, ffmpeg, submitter.videoEncodeArgs("20", "4M"), run); err == nil {
				return submitter
			}
		}
		submitter.useNVENC = false
		if err := probeVideoEncodeProfile(probeCtx, ffmpeg, submitter.videoEncodeArgs("20", "4M"), run); err != nil {
			submitter.profileErr = err
		}
	}
	return submitter
}

func (s *LocalClipSubmitter) videoEncodeArgs(cq string, maxRate string) []string {
	if s.useNVENC {
		args := []string{"-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-cq", cq, "-b:v", "0", "-profile:v", "high"}
		if maxRate != "" {
			args = append(args, "-maxrate", maxRate, "-bufsize", "8M")
		}
		return args
	}
	args := []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", cq, "-profile:v", "high"}
	if maxRate != "" {
		args = append(args, "-maxrate", maxRate, "-bufsize", "8M")
	}
	return args
}

type renderIndex struct {
	bySceneExact map[string]contract.LocalizedRenderResult
	bySceneClip  map[string]contract.LocalizedRenderResult
	byExact      map[string]contract.LocalizedRenderResult
	byClip       map[string]contract.LocalizedRenderResult
}

func buildRenderIndex(renders []contract.LocalizedRenderResult) renderIndex {
	idx := renderIndex{
		bySceneExact: make(map[string]contract.LocalizedRenderResult, len(renders)),
		bySceneClip:  make(map[string]contract.LocalizedRenderResult, len(renders)),
		byExact:      make(map[string]contract.LocalizedRenderResult, len(renders)),
		byClip:       make(map[string]contract.LocalizedRenderResult, len(renders)),
	}
	for _, r := range renders {
		if !strings.EqualFold(strings.TrimSpace(r.Status), "RENDERED") || strings.TrimSpace(r.LocalPath) == "" {
			continue
		}
		clip := strings.TrimSpace(r.ClipID)
		if clip == "" {
			continue
		}
		scene := strings.TrimSpace(r.SceneID)
		if scene != "" {
			sKey := fmt.Sprintf("%s|%s|%d", scene, clip, r.SourceInUS)
			if _, ok := idx.bySceneExact[sKey]; !ok {
				idx.bySceneExact[sKey] = r
			}
			scKey := fmt.Sprintf("%s|%s", scene, clip)
			if prev, ok := idx.bySceneClip[scKey]; !ok || r.DurationUS > prev.DurationUS {
				idx.bySceneClip[scKey] = r
			}
		}
		key := fmt.Sprintf("%s|%d", clip, r.SourceInUS)
		if _, ok := idx.byExact[key]; !ok {
			idx.byExact[key] = r
		}
		if prev, ok := idx.byClip[clip]; !ok || r.DurationUS > prev.DurationUS {
			idx.byClip[clip] = r
		}
	}
	return idx
}

func (idx renderIndex) lookup(sceneID, clipID string, sourceInUS int64) (contract.LocalizedRenderResult, bool) {
	sceneID = strings.TrimSpace(sceneID)
	clipID = strings.TrimSpace(clipID)
	if sceneID != "" {
		if r, ok := idx.bySceneExact[fmt.Sprintf("%s|%s|%d", sceneID, clipID, sourceInUS)]; ok {
			return r, true
		}
		if r, ok := idx.bySceneClip[fmt.Sprintf("%s|%s", sceneID, clipID)]; ok && sourceInUS >= 0 && (r.DurationUS == 0 || sourceInUS <= r.DurationUS) {
			return r, true
		}
	}
	if r, ok := idx.byExact[fmt.Sprintf("%s|%d", clipID, sourceInUS)]; ok {
		return r, true
	}
	if r, ok := idx.byClip[clipID]; ok && sourceInUS >= 0 && (r.DurationUS == 0 || sourceInUS <= r.DurationUS) {
		return r, true
	}
	return contract.LocalizedRenderResult{}, false
}

func buildResolvedSceneIndex(scenes []contract.ResolvedScene) map[string]contract.ResolvedScene {
	out := make(map[string]contract.ResolvedScene, len(scenes))
	for _, s := range scenes {
		id := strings.TrimSpace(s.ID)
		if id == "" {
			continue
		}
		out[id] = s
	}
	return out
}

// videoSegmentsForTimelineSegment returns the video segments for a canonical
// timeline segment and the scene ID whose certified localized renders own them.
// At runtime, CanonicalTimeline.Segments does not carry VideoSegments — they
// live on result.ResolvedScenes (matching segment.ID). For clip-only narration
// scenes whose clips live in the immediately following post-segment coda
// (finaljob-post-segment-<id>), we borrow those exact chapter clips so narration
// displays its own footage without falling back to the remote Master.
func videoSegmentsForTimelineSegment(segment capabilityaudio.TimelineSegment, resolvedByID map[string]contract.ResolvedScene) ([]capabilityaudio.VideoSegment, string) {
	if videos := segment.EffectiveVideoSegments(); len(videos) > 0 {
		return videos, segment.ID
	}
	if rs, ok := resolvedByID[strings.TrimSpace(segment.ID)]; ok {
		if len(rs.VideoSegments) > 0 {
			return rs.VideoSegments, segment.ID
		}
		if strings.TrimSpace(rs.Video.AssetID) != "" {
			return []capabilityaudio.VideoSegment{rs.Video}, segment.ID
		}
	}
	postID := finalJobPostSegmentScenePrefix + strings.TrimSpace(segment.ID)
	if postRS, ok := resolvedByID[postID]; ok {
		if len(postRS.VideoSegments) > 0 {
			return postRS.VideoSegments, postID
		}
		if strings.TrimSpace(postRS.Video.AssetID) != "" {
			return []capabilityaudio.VideoSegment{postRS.Video}, postID
		}
	}
	return nil, segment.ID
}

// CanAssemble reports whether this result is a pure clip-only plan the local
// assembler can join without losing overlays or skipping narration visuals:
// certified renders exist for EVERY video segment on the canonical timeline
// (falling back to ResolvedScenes when the canonical segment omits them), and
// no overlay composition is pending.
func (s *LocalClipSubmitter) CanAssemble(result *contract.GenerateResult) bool {
	ok, _ := s.CanAssembleReason(result)
	return ok
}

// CanAssembleReason is the diagnostic form of CanAssemble: it explains why a
// plan was refused so finalization routing never guesses.
func (s *LocalClipSubmitter) CanAssembleReason(result *contract.GenerateResult) (bool, string) {
	if s == nil || result == nil {
		return false, "submitter or result is nil"
	}
	if result.CanonicalTimeline == nil {
		return false, "canonical_timeline is nil"
	}
	if result.FinalAudio == nil || strings.TrimSpace(result.FinalAudio.Path) == "" {
		return false, "final_audio path is missing"
	}
	if result.OverlayPlan != nil && len(result.OverlayPlan.Items) > 0 {
		return false, fmt.Sprintf("overlay_plan has %d items", len(result.OverlayPlan.Items))
	}
	if len(result.CanonicalTimeline.Segments) == 0 {
		return false, "canonical_timeline has no segments"
	}
	idx := buildRenderIndex(result.LocalizedRenders)
	if len(idx.byClip) == 0 {
		return false, fmt.Sprintf("no RENDERED localized_renders (total=%d)", len(result.LocalizedRenders))
	}
	resolvedByID := buildResolvedSceneIndex(result.ResolvedScenes)
	for _, segment := range result.CanonicalTimeline.Segments {
		videos, visualSceneID := videoSegmentsForTimelineSegment(segment, resolvedByID)
		if len(videos) == 0 {
			return false, fmt.Sprintf("segment %q has no video segments (resolved_scenes=%d)", segment.ID, len(result.ResolvedScenes))
		}
		for _, v := range videos {
			clipID := strings.TrimSpace(v.AssetID)
			if clipID == "" {
				return false, fmt.Sprintf("segment %q has video segment with empty asset_id", segment.ID)
			}
			inUS := v.SourceInUS
			if v.Freeze {
				inUS = 0
			}
			r, ok := idx.lookup(visualSceneID, clipID, inUS)
			if !ok || strings.TrimSpace(r.LocalPath) == "" {
				return false, fmt.Sprintf("no RENDERED localized render for segment %q (visual_scene=%q) clip %q source_in=%d", segment.ID, visualSceneID, clipID, inUS)
			}
		}
	}
	return true, "ok"
}

// LocalClipPlacement is one certified localized render on the final timeline.
type LocalClipPlacement struct {
	SceneID  string
	ClipID   string
	SourceIn int64
	OffsetUS int64
	Duration int64
	Freeze   bool
	Render   contract.LocalizedRenderResult
}

// AssembleClipPlan maps the canonical timeline's video segments (falling back
// to ResolvedScenes when CanonicalTimeline omits them) onto the certified
// localized renders in exact timeline order. CanonicalTimeline segment
// boundaries (TimelineStartUS, DurationUS) are the timing authority; when a
// single clip is shorter than its narration segment, it is tiled in bounded
// chunks to preserve exact audio/video sync without freezing a single frame.
func AssembleClipPlan(result *contract.GenerateResult) ([]LocalClipPlacement, error) {
	if result == nil || result.CanonicalTimeline == nil {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline is missing")
	}
	idx := buildRenderIndex(result.LocalizedRenders)
	resolvedByID := buildResolvedSceneIndex(result.ResolvedScenes)
	var placements []LocalClipPlacement
	var totalUS int64
	for _, segment := range result.CanonicalTimeline.Segments {
		videos, visualSceneID := videoSegmentsForTimelineSegment(segment, resolvedByID)
		if len(videos) == 0 {
			return nil, fmt.Errorf("local clip finalizer: segment %q has no visual video segments", segment.ID)
		}
		// Single-clip segment: bind directly to the authoritative canonical
		// segment duration so pre-coda ResolvedScene durations (e.g. 52s vs 40s
		// on a post-segment) never drift the timeline, and narration longer than
		// the clip loops smoothly instead of truncating or freezing.
		if len(videos) == 1 && segment.DurationUS > 0 {
			v := videos[0]
			clipID := strings.TrimSpace(v.AssetID)
			if clipID == "" {
				return nil, fmt.Errorf("local clip finalizer: segment %q has a video segment with empty asset_id", segment.ID)
			}
			lookupIn := v.SourceInUS
			if v.Freeze {
				lookupIn = 0
			}
			render, ok := idx.lookup(visualSceneID, clipID, lookupIn)
			if !ok {
				return nil, fmt.Errorf("local clip finalizer: no certified render for clip %q source_in=%d (scene %s)", clipID, v.SourceInUS, segment.ID)
			}
			if _, err := os.Stat(render.LocalPath); err != nil {
				return nil, fmt.Errorf("local clip finalizer: certified render %q missing on disk at %s: %w", clipID, render.LocalPath, err)
			}
			remaining := segment.DurationUS
			offset := segment.TimelineStartUS
			avail := render.DurationUS
			if v.SourceInUS > render.SourceInUS && avail > (v.SourceInUS-render.SourceInUS) {
				avail -= v.SourceInUS - render.SourceInUS
			}
			if v.Freeze || avail <= 0 || remaining <= avail+localClipHalfFrameUS {
				placements = append(placements, LocalClipPlacement{
					SceneID:  segment.ID,
					ClipID:   clipID,
					SourceIn: v.SourceInUS,
					OffsetUS: offset,
					Duration: remaining,
					Freeze:   v.Freeze,
					Render:   render,
				})
				totalUS += remaining
			} else {
				first := true
				for remaining > 0 {
					chunkSrcIn := render.SourceInUS
					chunkAvail := render.DurationUS
					if first {
						chunkSrcIn = v.SourceInUS
						chunkAvail = avail
						first = false
					}
					if chunkAvail <= 0 {
						chunkAvail = remaining
					}
					chunk := remaining
					if chunk > chunkAvail {
						chunk = chunkAvail
					}
					// Avoid emitting a tiny sub-250ms loop tail if a previous
					// chunk exists — extend the previous placement instead.
					if chunk < 250_000 && len(placements) > 0 && placements[len(placements)-1].SceneID == segment.ID {
						placements[len(placements)-1].Duration += chunk
						totalUS += chunk
						break
					}
					placements = append(placements, LocalClipPlacement{
						SceneID:  segment.ID,
						ClipID:   clipID,
						SourceIn: chunkSrcIn,
						OffsetUS: offset,
						Duration: chunk,
						Freeze:   false,
						Render:   render,
					})
					offset += chunk
					remaining -= chunk
					totalUS += chunk
				}
			}
			continue
		}
		segStart := segment.TimelineStartUS
		var segTotal int64
		for pass := 0; pass < 16; pass++ {
			added := false
			for _, v := range videos {
				if segment.DurationUS > 0 && segTotal >= segment.DurationUS {
					break
				}
				clipID := strings.TrimSpace(v.AssetID)
				if clipID == "" {
					return nil, fmt.Errorf("local clip finalizer: segment %q has a video segment with empty asset_id", segment.ID)
				}
				lookupIn := v.SourceInUS
				if v.Freeze {
					lookupIn = 0
				}
				render, ok := idx.lookup(visualSceneID, clipID, lookupIn)
				if !ok {
					return nil, fmt.Errorf("local clip finalizer: no certified render for clip %q source_in=%d (scene %s)", clipID, v.SourceInUS, segment.ID)
				}
				if _, err := os.Stat(render.LocalPath); err != nil {
					return nil, fmt.Errorf("local clip finalizer: certified render %q missing on disk at %s: %w", clipID, render.LocalPath, err)
				}
				duration := v.TimelineDurationUS
				if duration <= 0 {
					duration = v.SourceDurationUS
				}
				if duration <= 0 {
					duration = render.DurationUS
				}
				avail := render.DurationUS
				if v.SourceInUS > render.SourceInUS && avail > (v.SourceInUS-render.SourceInUS) {
					avail -= v.SourceInUS - render.SourceInUS
				}
				if avail > 0 && duration > avail {
					duration = avail
				}
				if duration <= 0 {
					return nil, fmt.Errorf("local clip finalizer: clip %q has no duration on the timeline", clipID)
				}
				if segment.DurationUS > 0 && segTotal+duration > segment.DurationUS {
					duration = segment.DurationUS - segTotal
					if duration < 250_000 && len(placements) > 0 && placements[len(placements)-1].SceneID == segment.ID {
						placements[len(placements)-1].Duration += duration
						segTotal += duration
						totalUS += duration
						break
					}
					if duration <= 0 {
						break
					}
				}
				placements = append(placements, LocalClipPlacement{
					SceneID:  segment.ID,
					ClipID:   clipID,
					SourceIn: v.SourceInUS,
					OffsetUS: segStart + segTotal,
					Duration: duration,
					Freeze:   v.Freeze,
					Render:   render,
				})
				segTotal += duration
				totalUS += duration
				added = true
			}
			if segment.DurationUS <= 0 || segTotal >= segment.DurationUS-localClipHalfFrameUS || !added {
				if segment.DurationUS > 0 && segTotal < segment.DurationUS && segment.DurationUS-segTotal <= 250_000 && len(placements) > 0 && placements[len(placements)-1].SceneID == segment.ID {
					rem := segment.DurationUS - segTotal
					placements[len(placements)-1].Duration += rem
					segTotal += rem
					totalUS += rem
				}
				break
			}
		}
	}
	if len(placements) == 0 {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline has no clip placements")
	}
	sort.SliceStable(placements, func(i, j int) bool {
		return placements[i].OffsetUS < placements[j].OffsetUS
	})
	_ = totalUS
	if err := validateClipPlacements(placements, result.CanonicalTimeline, finalAudioDurationUS(result)); err != nil {
		return nil, err
	}
	return placements, nil
}

func finalAudioDurationUS(result *contract.GenerateResult) int64 {
	if result == nil || result.FinalAudio == nil {
		return 0
	}
	if result.FinalAudio.DurationUS > 0 {
		return result.FinalAudio.DurationUS
	}
	return result.FinalAudio.DurationMS * 1000
}

// validateClipPlacements is the CF-02 fail-closed frame-grid check. It rejects
// gaps and overlaps inside a canonical segment, and any trailing coverage
// shortfall larger than one 24fps frame. Gaps BETWEEN declared segments are
// canonical (the assembler fills them with an explicit freeze); a gap inside a
// segment was previously masked by a later overlap and let a two-second audio
// tail reach SUCCEEDED.
func validateClipPlacements(placements []LocalClipPlacement, timeline *capabilityaudio.CanonicalTimeline, audioDurationUS int64) error {
	if timeline == nil || len(timeline.Segments) == 0 || len(placements) == 0 {
		return fmt.Errorf("local clip finalizer: canonical timeline has no clip placements")
	}
	ordered := append([]LocalClipPlacement(nil), placements...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].OffsetUS < ordered[j].OffsetUS })
	for _, segment := range timeline.Segments {
		segEnd := segment.TimelineStartUS + segment.DurationUS
		coveredFrom := segment.TimelineStartUS
		coveredTo := segment.TimelineStartUS
		count := 0
		for _, p := range ordered {
			if p.OffsetUS < segment.TimelineStartUS || p.OffsetUS >= segEnd {
				continue
			}
			count++
			startFrame := usToFrame(p.OffsetUS)
			endFrame := usToFrame(p.OffsetUS + p.Duration)
			if endFrame <= startFrame {
				return fmt.Errorf("local clip finalizer: placement %d (%s) covers zero frames at %dus", count-1, p.ClipID, p.OffsetUS)
			}
			if startFrame > usToFrame(coveredTo) && count > 1 {
				return fmt.Errorf("local clip finalizer: gap of %d frame(s) inside segment %s before %s", startFrame-usToFrame(coveredTo), segment.ID, p.ClipID)
			}
			if coveredTo > segment.TimelineStartUS && startFrame < usToFrame(coveredTo) {
				return fmt.Errorf("local clip finalizer: overlap of %d frame(s) inside segment %s at %s", usToFrame(coveredTo)-startFrame, segment.ID, p.ClipID)
			}
			coveredFrom = p.OffsetUS
			coveredTo = p.OffsetUS + p.Duration
		}
		if count == 0 {
			continue // segment without visuals is refused by CanAssembleReason
		}
		_ = coveredFrom
		if delta := abs64(usToFrame(coveredTo) - usToFrame(segEnd)); delta > 1 {
			return fmt.Errorf("local clip finalizer: segment %s ends at frame %d but canonical boundary is frame %d (delta %d frames)", segment.ID, usToFrame(coveredTo), usToFrame(segEnd), delta)
		}
	}
	lastEnd := timeline.Segments[len(timeline.Segments)-1].TimelineStartUS + timeline.Segments[len(timeline.Segments)-1].DurationUS
	if timeline.DurationUS > 0 {
		if delta := abs64(usToFrame(lastEnd) - usToFrame(timeline.DurationUS)); delta > 1 {
			return fmt.Errorf("local clip finalizer: canonical segments end at frame %d but timeline ends at frame %d (delta %d frames)", usToFrame(lastEnd), usToFrame(timeline.DurationUS), delta)
		}
	}
	if audioDurationUS > 0 {
		if delta := abs64(usToFrame(audioDurationUS) - usToFrame(timeline.DurationUS)); delta > 1 {
			return fmt.Errorf("local clip finalizer: video/timeline ends at frame %d but final audio ends at frame %d (delta %d frames)", usToFrame(timeline.DurationUS), usToFrame(audioDurationUS), delta)
		}
	}
	return nil
}

func (s *LocalClipSubmitter) SubmitFinalJob(ctx context.Context, runID string, req contract.GenerateRequest, result *contract.GenerateResult) (contract.RemoteFinalJobResult, error) {
	started := time.Now()
	if s == nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer is nil")
	}
	if !s.CanAssemble(result) {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: result is not a clip-only plan with certified renders and audio")
	}
	if s.tempRoot == "" {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: persistent temp root is not configured")
	}
	planStarted := time.Now()
	placements, err := AssembleClipPlan(result)
	observability.ObserveFinalJobPhase("plan", time.Since(planStarted))
	if err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	assemblyStarted := time.Now()
	defer func() { observability.ObserveFinalJobPhase("trim_and_concat", time.Since(assemblyStarted)) }()
	joinDir := filepath.Join(s.tempRoot, "pipelinegen-local-final", runID)
	if err := os.MkdirAll(joinDir, 0o755); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: mkdir %s: %w", joinDir, err)
	}
	needsReencode := false
	var tempSegments []string
	var concat strings.Builder
	var emittedFrames int64
	prevRenderPath := ""
	for i, p := range placements {
		startFrame := usToFrame(p.OffsetUS)
		endFrame := usToFrame(p.OffsetUS + p.Duration)
		if startFrame > emittedFrames {
			gapFrames := startFrame - emittedFrames
			needsReencode = true
			gapPath := filepath.Join(joinDir, fmt.Sprintf("gap_%04d.mp4", i))
			gapSrc := p.Render.LocalPath
			gapArgs := []string{"-hide_banner", "-loglevel", "error", "-y"}
			if prevRenderPath != "" {
				gapSrc = prevRenderPath
				gapArgs = append(gapArgs, "-sseof", "-0.1")
			}
			gapDurSec := float64(gapFrames)/float64(localClipFPS) + 1.0
			gapArgs = append(gapArgs,
				"-i", gapSrc,
				"-vf", fmt.Sprintf("tpad=stop_mode=clone:stop_duration=%.6f", gapDurSec),
				"-frames:v", fmt.Sprintf("%d", gapFrames),
				"-an",
			)
			gapArgs = append(gapArgs, s.videoEncodeArgs("20", "")...)
			gapArgs = append(gapArgs, "-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", localClipFPS), "-vsync", "cfr", "-video_track_timescale", fmt.Sprintf("%d", localClipTimescale), gapPath)
			if err := s.run(ctx, s.ffmpeg, gapArgs...); err != nil {
				return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: fill gap before segment %d (%s): %w", i, p.ClipID, err)
			}
			tempSegments = append(tempSegments, gapPath)
			fmt.Fprintf(&concat, "file '%s'\n", strings.ReplaceAll(gapPath, "'", "'\\''"))
			emittedFrames = startFrame
		} else if emittedFrames > startFrame {
			startFrame = emittedFrames
		}
		frameCount := endFrame - startFrame
		if frameCount <= 0 {
			continue
		}

		segPath := p.Render.LocalPath
		srcIn := p.SourceIn - p.Render.SourceInUS
		if srcIn < 0 {
			srcIn = 0
		}
		renderFrames := usToFrame(p.Render.DurationUS)
		renderExactGrid := p.Render.DurationUS > 0 && abs64(p.Render.DurationUS*localClipFPS-renderFrames*1_000_000) <= localClipFPS*1_000
		if p.Freeze || srcIn > localClipHalfFrameUS || !renderExactGrid || renderFrames != frameCount {
			needsReencode = true
			trimmed := filepath.Join(joinDir, fmt.Sprintf("seg_%04d.mp4", i))
			var args []string
			if p.Freeze {
				durSec := float64(frameCount)/float64(localClipFPS) + 1.0
				args = []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-sseof", "-0.1", "-i", p.Render.LocalPath,
					"-vf", fmt.Sprintf("tpad=stop_mode=clone:stop_duration=%.6f", durSec),
					"-frames:v", fmt.Sprintf("%d", frameCount),
					"-an",
				}
			} else {
				args = []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-ss", fmt.Sprintf("%.6f", float64(srcIn)/1_000_000),
					"-i", p.Render.LocalPath,
				}
				availUS := p.Render.DurationUS - srcIn
				availFrames := usToFrame(availUS)
				if p.Render.DurationUS <= 0 || availFrames < frameCount {
					padSec := float64(frameCount-availFrames)/float64(localClipFPS) + 1.0
					if p.Render.DurationUS <= 0 {
						padSec = float64(frameCount)/float64(localClipFPS) + 1.0
					}
					args = append(args, "-vf", fmt.Sprintf("tpad=stop_mode=clone:stop_duration=%.6f", padSec))
				}
				args = append(args, "-frames:v", fmt.Sprintf("%d", frameCount), "-an")
			}
			args = append(args, s.videoEncodeArgs("20", "")...)
			args = append(args, "-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", localClipFPS), "-vsync", "cfr", "-video_track_timescale", fmt.Sprintf("%d", localClipTimescale), trimmed)
			if err := s.run(ctx, s.ffmpeg, args...); err != nil {
				return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: trim segment %d (%s): %w", i, p.ClipID, err)
			}
			segPath = trimmed
			tempSegments = append(tempSegments, trimmed)
		}
		fmt.Fprintf(&concat, "file '%s'\n", strings.ReplaceAll(segPath, "'", "'\\''"))
		emittedFrames = endFrame
		prevRenderPath = p.Render.LocalPath
	}
	concatPath := filepath.Join(joinDir, "concat.txt")
	if err := os.WriteFile(concatPath, []byte(concat.String()), 0o644); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: write concat list: %w", err)
	}
	outputPath := filepath.Join(joinDir, "final_video.mp4")
	var args []string
	if needsReencode {
		args = []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-f", "concat", "-safe", "0", "-i", concatPath,
			"-i", result.FinalAudio.Path,
			"-map", "0:v:0", "-map", "1:a:0",
		}
		args = append(args, s.videoEncodeArgs("26", "4M")...)
		args = append(args, "-pix_fmt", "yuv420p", "-r", fmt.Sprintf("%d", localClipFPS), "-vsync", "cfr", "-c:a", "copy", "-movflags", "+faststart", outputPath)
	} else {
		args = []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-f", "concat", "-safe", "0", "-i", concatPath,
			"-i", result.FinalAudio.Path,
			"-map", "0:v:0", "-map", "1:a:0",
			"-c:v", "copy", "-c:a", "copy",
			"-movflags", "+faststart",
			outputPath,
		}
	}
	if err := s.run(ctx, s.ffmpeg, args...); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: ffmpeg concat/mux: %w", err)
	}
	if err := s.verifyAssembledMP4(ctx, outputPath, result); err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	// CF-07: the local assembler is a finalization owner too; run the same
	// clip-effects certificate and decoded audio/visual evidence gates that
	// the remote Master path runs, so a local render cannot bypass them.
	info, statErr := os.Stat(outputPath)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: output missing or empty at %s", outputPath)
	}
	result.LocalFinalVideo = &contract.LocalFinalVideoArtifact{Path: outputPath, SizeBytes: info.Size()}
	if err := BuildAndValidateClipEffectsReceipt(req, result); err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	if err := CertifyClipEffectsAudio(ctx, result, nil); err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	if err := CertifyClipEffectsVisual(ctx, result, nil); err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	for _, seg := range tempSegments {
		_ = os.Remove(seg)
	}
	_ = os.Remove(concatPath)
	sha, err := fileSHA256Hex(outputPath)
	if err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: sha256 output: %w", err)
	}
	finished := time.Now()
	return contract.RemoteFinalJobResult{
		JobID:             "local-" + strings.TrimSpace(runID),
		Status:            "SUCCEEDED",
		ArtifactPath:      outputPath,
		ArtifactSizeBytes: info.Size(),
		SHA256:            sha,
		DeliveryStatus:    "local",
		Timing: &contract.RemoteFinalJobTiming{
			HandoffMS:   finished.Sub(started).Milliseconds(),
			ExecutionMS: finished.Sub(started).Milliseconds(),
			PrepareMS:   finished.Sub(started).Milliseconds(),
		},
	}, nil
}

// verifyAssembledMP4 enforces the CF-02 delivery gate: the assembled MP4 must
// have both streams and their presented ends must agree within one frame at
// 24fps, and the video must cover the canonical timeline within the same
// tolerance. A silent mismatch never reaches SUCCEEDED.
func (s *LocalClipSubmitter) verifyAssembledMP4(ctx context.Context, path string, result *contract.GenerateResult) error {
	if s.probe == nil {
		return nil
	}
	probe, err := s.probe(ctx, path)
	if err != nil {
		return fmt.Errorf("local clip finalizer: probe assembled mp4: %w", err)
	}
	frameUS := int64(1_000_000) / localClipFPS // 41,666us
	if probe.VideoDurationUS <= 0 {
		return fmt.Errorf("local clip finalizer: assembled mp4 has no video stream duration")
	}
	if probe.AudioDurationUS <= 0 {
		return fmt.Errorf("local clip finalizer: assembled mp4 has no audio stream duration")
	}
	if delta := abs64(probe.AudioDurationUS - probe.VideoDurationUS); delta > frameUS {
		return fmt.Errorf("local clip finalizer: assembled audio/video drift %dus (%d frames) exceeds one frame", delta, delta/frameUS)
	}
	if result != nil && result.CanonicalTimeline != nil && result.CanonicalTimeline.DurationUS > 0 {
		if delta := abs64(probe.VideoDurationUS - result.CanonicalTimeline.DurationUS); delta > frameUS {
			return fmt.Errorf("local clip finalizer: assembled video %dus diverges from canonical timeline %dus by %dus", probe.VideoDurationUS, result.CanonicalTimeline.DurationUS, delta)
		}
	}
	return nil
}

// ffprobeMP4Durations reads the presented stream durations through the
// canonical media probe boundary (direct subprocesses stay in platform/media).
func ffprobeMP4Durations(ctx context.Context, path string) (FinalMediaProbe, error) {
	videoUS, audioUS, err := mediaprobe.MP4Durations(ctx, path)
	if err != nil {
		return FinalMediaProbe{}, err
	}
	if videoUS < 0 {
		videoUS = 0
	}
	if audioUS < 0 {
		audioUS = 0
	}
	return FinalMediaProbe{VideoDurationUS: videoUS, AudioDurationUS: audioUS}, nil
}

func fileSHA256Hex(path string) (string, error) {
	sum, _, err := digest.SHA256File(path)
	return sum, err
}
