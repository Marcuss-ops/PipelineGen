package finaljob

// clip_fx_visual_evidence.go measures the delivered frames around each cut
// with a requested light leak. The compiled-plan receipt proves selection;
// this probe proves that the decoded MP4 actually changed at the cut (CF-07).

import (
	"context"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediaprobe "github.com/Marcuss-ops/PipelineGen/internal/platform/media/probe"
)

// FrameLumaProbe returns average luma (YAVG) for the decoded frames in a
// window. More than one frame is expected; the caller averages them.
type FrameLumaProbe func(ctx context.Context, path string, startUS, durationUS int64) ([]float64, error)

// FFmpegFrameLumaProbe decodes a window with ffmpeg/signalstats. Metadata print
// is emitted at info level, hence -v info rather than -v error.
func FFmpegFrameLumaProbe(ctx context.Context, path string, startUS, durationUS int64) ([]float64, error) {
	return mediaprobe.FrameLuma(ctx, path, startUS, durationUS)
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var total float64
	for _, v := range values {
		total += v
	}
	return total / float64(len(values))
}

// CertifyClipEffectsVisual attaches frame-level evidence for every cut with a
// requested transition. A cut whose luma does not differ from the preceding
// frames by at least 2 YUV units is reported as invisible and fails delivery.
func CertifyClipEffectsVisual(ctx context.Context, result *contract.GenerateResult, probe FrameLumaProbe) error {
	if result == nil || result.ClipEffectsReceipt == nil || result.ClipEffectsReceipt.TransitionsRequested == 0 {
		return nil
	}
	path := ""
	if result.LocalFinalVideo != nil {
		path = strings.TrimSpace(result.LocalFinalVideo.Path)
	}
	if path == "" {
		return nil // no local MP4: plan-only certificate, shadow mode
	}
	if probe == nil {
		probe = FFmpegFrameLumaProbe
	}
	if ctx == nil {
		ctx = context.Background()
	}
	receipt := result.ClipEffectsReceipt
	for i := range receipt.Cuts {
		cut := &receipt.Cuts[i]
		if cut.TransitionState != contract.ClipEffectRendered || cut.StartUS < 0 {
			continue
		}
		window := cut.TransitionDurationUS
		if window <= 0 {
			window = transitionDurationUSFromCut(cut)
		}
		if window <= 0 {
			window = 200_000
		}
		cutStart := cut.StartUS - window/2
		if cutStart < 0 {
			cutStart = 0
		}
		atFrames, err := probe(ctx, path, cutStart, window)
		if err != nil {
			return fmt.Errorf("clip-effects visual evidence: cut %s: %w", cut.SceneID, err)
		}
		beforeStart := cut.StartUS - window - 50_000
		if cut.StartUS == 0 {
			// The first cut has no preceding frames: compare against the
			// settled frame just after the leak instead.
			beforeStart = cut.StartUS + window
		} else if beforeStart < 0 {
			beforeStart = 0
		}
		beforeFrames, err := probe(ctx, path, beforeStart, min(window, 100_000))
		if err != nil {
			return fmt.Errorf("clip-effects visual evidence: baseline for cut %s: %w", cut.SceneID, err)
		}
		delta := mean(atFrames) - mean(beforeFrames)
		if delta < 0 {
			delta = -delta
		}
		cut.TransitionLumaDelta = delta
		cut.TransitionVisible = delta >= 2
		if cut.TransitionVisible {
			receipt.TransitionsVisualVerified++
			cut.TransitionState = contract.ClipEffectVerified
		} else {
			cut.Reason = "decoded frames do not show a light leak at the cut"
		}
	}
	if receipt.TransitionsVisualVerified < receipt.TransitionsRequested {
		return fmt.Errorf("clip-effects visual evidence: %d of %d requested transitions are invisible in the decoded MP4", receipt.TransitionsRequested-receipt.TransitionsVisualVerified, receipt.TransitionsRequested)
	}
	return nil
}

func transitionDurationUSFromCut(cut *contract.ClipCutReceipt) int64 {
	return cut.EndUS - cut.StartUS
}
