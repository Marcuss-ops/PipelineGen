package finaljob

// sfx_audibility_evidence.go measures the delivered, decoded final audio at
// each cut with a requested SFX. It complements the compiled-plan receipt:
// an event can be present in the plan and still be inaudible in the master
// because of a muted bus or an over-aggressive limiter (CF-05/CF-07).

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// AudioRMSProbe returns the RMS level in dBFS of one decoded audio window.
type AudioRMSProbe func(ctx context.Context, path string, startUS, durationUS int64) (float64, error)

// FFmpegAudioRMSProbe decodes a window with ffmpeg/astats. It reads no project
// state and is deterministic for the same file and interval.
func FFmpegAudioRMSProbe(ctx context.Context, path string, startUS, durationUS int64) (float64, error) {
	if strings.TrimSpace(path) == "" || durationUS <= 0 || startUS < 0 {
		return 0, fmt.Errorf("audio RMS probe: invalid window [%dus,%dus]", startUS, startUS+durationUS)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return 0, fmt.Errorf("audio RMS probe: ffmpeg is unavailable: %w", err)
	}
	args := []string{
		"-v", "info", "-nostats",
		"-ss", fmt.Sprintf("%.6f", float64(startUS)/1_000_000),
		"-t", fmt.Sprintf("%.6f", float64(durationUS)/1_000_000),
		"-i", path, "-vn", "-af", "astats=metadata=0:reset=0", "-f", "null", "-",
	}
	out, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("audio RMS probe: ffmpeg failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	const marker = "RMS level dB:"
	for _, line := range strings.Split(string(out), "\n") {
		if idx := strings.Index(line, marker); idx >= 0 {
			value := strings.TrimSpace(strings.TrimPrefix(line[idx+len(marker):], "|"))
			value = strings.TrimSpace(strings.Split(value, "|")[0])
			db, err := strconv.ParseFloat(value, 64)
			if err == nil {
				return db, nil
			}
		}
	}
	return 0, fmt.Errorf("audio RMS probe: astats reported no RMS level")
}

// CertifyClipEffectsAudio fills decoded-audio evidence on the receipt. Without
// a final audio path it stays a plan-only certificate (shadow mode). A probe
// that cannot decode the master is a delivery error when SFX were requested.
func CertifyClipEffectsAudio(ctx context.Context, result *contract.GenerateResult, probe AudioRMSProbe) error {
	if result == nil || result.ClipEffectsReceipt == nil || result.FinalAudio == nil {
		return nil
	}
	receipt := result.ClipEffectsReceipt
	if receipt.SFXRequested == 0 {
		return nil
	}
	path := strings.TrimSpace(result.FinalAudio.Path)
	if path == "" {
		return nil
	}
	if probe == nil {
		probe = FFmpegAudioRMSProbe
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for i := range receipt.Cuts {
		cut := &receipt.Cuts[i]
		if cut.SFXState != contract.ClipEffectRendered || cut.SFXAtUS < 0 || cut.SFXDurationUS <= 0 {
			continue
		}
		window := min(cut.SFXDurationUS, 200_000)
		inside, err := probe(ctx, path, cut.SFXAtUS, window)
		if err != nil {
			return fmt.Errorf("clip-effects audio evidence: cut %s: %w", cut.SceneID, err)
		}
		cut.SFXWindowRMSDB = inside
		cut.SFXBaselineRMSDB = inside
		// The first cut has no pre-cut bed: prove audibility against the
		// absolute floor only instead of inventing a baseline.
		cut.SFXAudible = inside > -55
		if cut.SFXAtUS > 0 {
			baselineStart := cut.SFXAtUS - 150_000
			baseline, err := probe(ctx, path, baselineStart, 100_000)
			if err != nil {
				return fmt.Errorf("clip-effects audio evidence: baseline for cut %s: %w", cut.SceneID, err)
			}
			cut.SFXBaselineRMSDB = baseline
			cut.SFXAudible = inside > -55 && inside >= baseline+2
		}
		if cut.SFXAudible {
			receipt.SFXAudibleVerified++
			cut.SFXState = contract.ClipEffectVerified
		} else {
			cut.Reason = "decoded final audio does not show the requested SFX above the pre-cut bed"
		}
	}
	if receipt.SFXAudibleVerified < receipt.SFXRequested {
		return fmt.Errorf("clip-effects audio evidence: %d of %d requested SFX cuts are inaudible in the decoded master", receipt.SFXRequested-receipt.SFXAudibleVerified, receipt.SFXRequested)
	}
	return nil
}
