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
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// LocalClipFinalizerConfig wires the local assembler.
type LocalClipFinalizerConfig struct {
	FFmpegPath string
	TempRoot   string
	// Runner is injectable for tests; nil uses os/exec directly.
	Runner func(ctx context.Context, name string, args ...string) error
}

// LocalClipSubmitter implements FinalJobSubmitter for clip-only runs.
type LocalClipSubmitter struct {
	ffmpeg   string
	tempRoot string
	run      func(ctx context.Context, name string, args ...string) error
}

func NewLocalClipSubmitter(cfg LocalClipFinalizerConfig) *LocalClipSubmitter {
	ffmpeg := strings.TrimSpace(cfg.FFmpegPath)
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	run := cfg.Runner
	if run == nil {
		run = func(ctx context.Context, name string, args ...string) error {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdout = io.Discard
			cmd.Stderr = io.Discard
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
			}
			return nil
		}
	}
	return &LocalClipSubmitter{ffmpeg: ffmpeg, tempRoot: strings.TrimSpace(cfg.TempRoot), run: run}
}

func buildRenderIndex(renders []contract.LocalizedRenderResult) (byExact map[string]contract.LocalizedRenderResult, byClip map[string]contract.LocalizedRenderResult) {
	byExact = make(map[string]contract.LocalizedRenderResult, len(renders))
	byClip = make(map[string]contract.LocalizedRenderResult, len(renders))
	for _, r := range renders {
		if !strings.EqualFold(strings.TrimSpace(r.Status), "RENDERED") || strings.TrimSpace(r.LocalPath) == "" {
			continue
		}
		clip := strings.TrimSpace(r.ClipID)
		if clip == "" {
			continue
		}
		key := fmt.Sprintf("%s|%d", clip, r.SourceInUS)
		if _, ok := byExact[key]; !ok {
			byExact[key] = r
		}
		if prev, ok := byClip[clip]; !ok || r.DurationUS > prev.DurationUS {
			byClip[clip] = r
		}
	}
	return byExact, byClip
}

func lookupRender(byExact, byClip map[string]contract.LocalizedRenderResult, clipID string, sourceInUS int64) (contract.LocalizedRenderResult, bool) {
	if r, ok := byExact[fmt.Sprintf("%s|%d", clipID, sourceInUS)]; ok {
		return r, true
	}
	if r, ok := byClip[clipID]; ok && sourceInUS >= 0 && (r.DurationUS == 0 || sourceInUS <= r.DurationUS) {
		return r, true
	}
	return contract.LocalizedRenderResult{}, false
}

// CanAssemble reports whether this result is a pure clip-only plan the local
// assembler can join without losing overlays or skipping narration visuals:
// certified renders exist for EVERY video segment on the canonical timeline,
// and no overlay composition is pending.
func (s *LocalClipSubmitter) CanAssemble(result *contract.GenerateResult) bool {
	if s == nil || result == nil {
		return false
	}
	if result.CanonicalTimeline == nil || result.FinalAudio == nil {
		return false
	}
	if strings.TrimSpace(result.FinalAudio.Path) == "" {
		return false
	}
	if result.OverlayPlan != nil && len(result.OverlayPlan.Items) > 0 {
		return false
	}
	if len(result.CanonicalTimeline.Segments) == 0 {
		return false
	}
	byExact, byClip := buildRenderIndex(result.LocalizedRenders)
	if len(byClip) == 0 {
		return false
	}
	for _, segment := range result.CanonicalTimeline.Segments {
		videos := segment.EffectiveVideoSegments()
		if len(videos) == 0 {
			return false
		}
		for _, v := range videos {
			clipID := strings.TrimSpace(v.AssetID)
			if clipID == "" {
				return false
			}
			inUS := v.SourceInUS
			if v.Freeze {
				inUS = 0
			}
			r, ok := lookupRender(byExact, byClip, clipID, inUS)
			if !ok || strings.TrimSpace(r.LocalPath) == "" {
				return false
			}
		}
	}
	return true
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

// AssembleClipPlan maps the canonical timeline's EffectiveVideoSegments onto
// the certified localized renders in exact timeline order. Any segment without
// a visual or any placement without a rendered artifact is a hard error:
// shipping a shorter video while reporting success is forbidden.
func AssembleClipPlan(result *contract.GenerateResult) ([]LocalClipPlacement, error) {
	if result == nil || result.CanonicalTimeline == nil {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline is missing")
	}
	byExact, byClip := buildRenderIndex(result.LocalizedRenders)
	var placements []LocalClipPlacement
	var totalUS int64
	for _, segment := range result.CanonicalTimeline.Segments {
		videos := segment.EffectiveVideoSegments()
		if len(videos) == 0 {
			return nil, fmt.Errorf("local clip finalizer: segment %q has no visual video segments", segment.ID)
		}
		for _, v := range videos {
			clipID := strings.TrimSpace(v.AssetID)
			if clipID == "" {
				return nil, fmt.Errorf("local clip finalizer: segment %q has a video segment with empty asset_id", segment.ID)
			}
			lookupIn := v.SourceInUS
			if v.Freeze {
				lookupIn = 0
			}
			render, ok := lookupRender(byExact, byClip, clipID, lookupIn)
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
			if duration <= 0 {
				return nil, fmt.Errorf("local clip finalizer: clip %q has no duration on the timeline", clipID)
			}
			offset := segment.TimelineStartUS + v.TimelineOffsetUS
			placements = append(placements, LocalClipPlacement{
				SceneID:  segment.ID,
				ClipID:   clipID,
				SourceIn: v.SourceInUS,
				OffsetUS: offset,
				Duration: duration,
				Freeze:   v.Freeze,
				Render:   render,
			})
			totalUS += duration
		}
	}
	if len(placements) == 0 {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline has no clip placements")
	}
	sort.SliceStable(placements, func(i, j int) bool {
		return placements[i].OffsetUS < placements[j].OffsetUS
	})
	if result.FinalAudio != nil && result.FinalAudio.DurationUS > 0 && totalUS < result.FinalAudio.DurationUS-5_000_000 {
		return nil, fmt.Errorf("local clip finalizer: video coverage %d us is shorter than final audio %d us", totalUS, result.FinalAudio.DurationUS)
	}
	return placements, nil
}

// SubmitFinalJob assembles the clip-only MP4 locally and returns a receipt with
// the same fields the Master receipts carry, so persistence, Drive publication
// and the delivery manifest stay unchanged.
func (s *LocalClipSubmitter) SubmitFinalJob(ctx context.Context, runID string, _ contract.GenerateRequest, result *contract.GenerateResult) (contract.RemoteFinalJobResult, error) {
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
	placements, err := AssembleClipPlan(result)
	if err != nil {
		return contract.RemoteFinalJobResult{}, err
	}
	joinDir := filepath.Join(s.tempRoot, "pipelinegen-local-final", runID)
	if err := os.MkdirAll(joinDir, 0o755); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: mkdir %s: %w", joinDir, err)
	}
	needsReencode := false
	var concat strings.Builder
	for i, p := range placements {
		segPath := p.Render.LocalPath
		srcIn := p.SourceIn - p.Render.SourceInUS
		if srcIn < 0 {
			srcIn = 0
		}
		durDelta := p.Render.DurationUS - p.Duration
		if p.Freeze || srcIn > 250_000 || durDelta > 250_000 || (p.Render.DurationUS > 0 && p.Duration > p.Render.DurationUS+250_000) {
			needsReencode = true
			trimmed := filepath.Join(joinDir, fmt.Sprintf("seg_%04d.mp4", i))
			var args []string
			if p.Freeze {
				args = []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-sseof", "-0.1", "-i", p.Render.LocalPath,
					"-frames:v", "1", "-vf", "tpad=stop_mode=clone:stop_duration=" + fmt.Sprintf("%.6f", float64(p.Duration)/1_000_000),
					"-an", "-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-cq", "21", "-b:v", "0",
					"-pix_fmt", "yuv420p", "-r", "24", "-video_track_timescale", "90000", trimmed,
				}
			} else {
				args = []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-ss", fmt.Sprintf("%.6f", float64(srcIn)/1_000_000),
					"-i", p.Render.LocalPath,
					"-t", fmt.Sprintf("%.6f", float64(p.Duration)/1_000_000),
					"-an", "-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-cq", "21", "-b:v", "0",
					"-pix_fmt", "yuv420p", "-r", "24", "-video_track_timescale", "90000", trimmed,
				}
			}
			if err := s.run(ctx, s.ffmpeg, args...); err != nil {
				return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: trim segment %d (%s): %w", i, p.ClipID, err)
			}
			segPath = trimmed
		}
		fmt.Fprintf(&concat, "file '%s'\n", strings.ReplaceAll(segPath, "'", "'\\''"))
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
			"-c:v", "h264_nvenc", "-preset", "p4", "-rc", "vbr", "-cq", "21", "-b:v", "0",
			"-pix_fmt", "yuv420p", "-r", "24", "-c:a", "copy",
			"-movflags", "+faststart",
			"-shortest", outputPath,
		}
	} else {
		args = []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-f", "concat", "-safe", "0", "-i", concatPath,
			"-i", result.FinalAudio.Path,
			"-map", "0:v:0", "-map", "1:a:0",
			"-c:v", "copy", "-c:a", "copy",
			"-movflags", "+faststart",
			"-shortest", outputPath,
		}
	}
	if err := s.run(ctx, s.ffmpeg, args...); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: ffmpeg concat/mux: %w", err)
	}
	info, err := os.Stat(outputPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: output missing or empty at %s", outputPath)
	}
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

func fileSHA256Hex(path string) (string, error) {
	sum, _, err := digest.SHA256File(path)
	return sum, err
}
