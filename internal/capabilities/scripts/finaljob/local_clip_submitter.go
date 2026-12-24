package finaljob

// LocalClipSubmitter is the official local final assembler for clip-only runs
// (ST-02 / VS-17). It builds the final MP4 from the certified localized renders
// in canonical timeline order and muxes the certified final audio with a
// stream copy, then returns the same durable receipt shape as the remote Master.
// It never reads logs, never scans temporary directories and never re-encodes:
// the plan comes from result.CanonicalTimeline and the bytes from
// result.LocalizedRenders.
//
// It is selected by finalization.mode=local|auto (default remote). A run with
// overlays or no certified renders is refused (auto falls back to the Master).

import (
	"context"
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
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

// CanAssemble reports whether this result is a pure clip-only plan the local
// assembler can join without losing overlays: certified renders exist, the
// canonical timeline exists and no overlay composition is pending.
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
	// Every timeline segment must carry a clip visual; a pure narration/stock
	// segment (no ClipAssetID) would be skipped by AssembleClipPlan and then
	// truncated/desynced by ffmpeg -shortest.
	if len(result.CanonicalTimeline.Segments) == 0 {
		return false
	}
	for _, segment := range result.CanonicalTimeline.Segments {
		hasClip := false
		for _, intent := range segment.EffectiveAudioIntents() {
			if strings.TrimSpace(intent.ClipAssetID) != "" {
				hasClip = true
				break
			}
		}
		if !hasClip {
			return false
		}
	}
	for _, r := range result.LocalizedRenders {
		if strings.EqualFold(strings.TrimSpace(r.Status), "RENDERED") && strings.TrimSpace(r.LocalPath) != "" {
			return true
		}
	}
	return false
}

// LocalClipPlacement is one certified localized render on the final timeline.
type LocalClipPlacement struct {
	SceneID  string
	ClipID   string
	SourceIn int64
	OffsetUS int64
	Duration int64
	Render   contract.LocalizedRenderResult
}

// AssembleClipPlan maps the canonical timeline's clip intents onto the
// certified localized renders in timeline order. Any placement without a
// matching rendered artifact is a hard error: shipping a shorter video while
// reporting success is the silent gap this assembler must not create.
func AssembleClipPlan(result *contract.GenerateResult) ([]LocalClipPlacement, error) {
	if result == nil || result.CanonicalTimeline == nil {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline is missing")
	}
	type renderKey struct {
		clip string
		in   int64
	}
	renders := make(map[renderKey]contract.LocalizedRenderResult, len(result.LocalizedRenders))
	for _, r := range result.LocalizedRenders {
		if !strings.EqualFold(strings.TrimSpace(r.Status), "RENDERED") {
			continue
		}
		key := renderKey{clip: strings.TrimSpace(r.ClipID), in: r.SourceInUS}
		if _, exists := renders[key]; !exists {
			renders[key] = r
		}
	}
	var placements []LocalClipPlacement
	// Every timeline intent becomes a placement, even when two segments reuse
	// the same clip and source_in: dropping the repeat shortened the joined
	// video, and ffmpeg's -shortest then cut the narration at that point
	// (ep01: 38 of 49 placements -> 17:31 instead of 24:29).
	for _, segment := range result.CanonicalTimeline.Segments {
		for _, intent := range segment.EffectiveAudioIntents() {
			clipID := strings.TrimSpace(intent.ClipAssetID)
			if clipID == "" {
				continue
			}
			key := renderKey{clip: clipID, in: intent.SourceInUS}
			render, ok := renders[key]
			if !ok {
				return nil, fmt.Errorf("local clip finalizer: no certified render for clip %q source_in=%d (scene %s)", clipID, intent.SourceInUS, segment.ID)
			}
			if _, err := os.Stat(render.LocalPath); err != nil {
				return nil, fmt.Errorf("local clip finalizer: certified render %q missing on disk at %s: %w", clipID, render.LocalPath, err)
			}
			duration := intent.TimelineDurationUS
			if duration <= 0 {
				duration = render.DurationUS
			}
			if duration <= 0 {
				duration = intent.SourceDurationUS
			}
			if duration <= 0 {
				return nil, fmt.Errorf("local clip finalizer: clip %q has no duration on the timeline", clipID)
			}
			placements = append(placements, LocalClipPlacement{
				SceneID:  segment.ID,
				ClipID:   clipID,
				SourceIn: intent.SourceInUS,
				OffsetUS: intent.TimelineOffsetUS,
				Duration: duration,
				Render:   render,
			})
		}
	}
	if len(placements) == 0 {
		return nil, fmt.Errorf("local clip finalizer: canonical timeline has no clip placements")
	}
	sort.SliceStable(placements, func(i, j int) bool {
		return placements[i].OffsetUS < placements[j].OffsetUS
	})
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
	concatPath := filepath.Join(joinDir, "concat.txt")
	var concat strings.Builder
	for _, p := range placements {
		fmt.Fprintf(&concat, "file '%s'\nduration %.6f\n", strings.ReplaceAll(p.Render.LocalPath, "'", "'\\''"), float64(p.Duration)/1_000_000)
	}
	if err := os.WriteFile(concatPath, []byte(concat.String()), 0o644); err != nil {
		return contract.RemoteFinalJobResult{}, fmt.Errorf("local clip finalizer: write concat list: %w", err)
	}
	outputPath := filepath.Join(joinDir, "final_video.mp4")
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "concat", "-safe", "0", "-i", concatPath,
		"-i", result.FinalAudio.Path,
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "copy", "-c:a", "copy",
		"-movflags", "+faststart",
		"-shortest", outputPath,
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
