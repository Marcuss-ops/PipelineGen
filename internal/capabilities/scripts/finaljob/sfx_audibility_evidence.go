package finaljob

// sfx_audibility_evidence.go measures the delivered, decoded final audio at
// each cut with a requested SFX. It complements the compiled-plan receipt:
// an event can be present in the plan and still be inaudible in the master
// because of a muted bus or an over-aggressive limiter (CF-05/CF-07).

import (
	"context"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediaprobe "github.com/Marcuss-ops/PipelineGen/internal/platform/media/probe"
)

// AudioRMSProbe returns the RMS level in dBFS of one decoded audio window.
type AudioRMSProbe func(ctx context.Context, path string, startUS, durationUS int64) (float64, error)

// FFmpegAudioRMSProbe decodes a window with ffmpeg/astats. It reads no project
// state and is deterministic for the same file and interval.
func FFmpegAudioRMSProbe(ctx context.Context, path string, startUS, durationUS int64) (float64, error) {
	return mediaprobe.AudioRMS(ctx, path, startUS, durationUS)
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
	// Every certification starts clean: derived audibility counters must not
	// carry over from a previous run on the same receipt (RJ-10).
	receipt.SFXAudibleVerified = 0
	receipt.SFXVerified = 0
	for i := range receipt.Cuts {
		cut := &receipt.Cuts[i]
		cut.SFXAudible = false
		cut.SFXWindowRMSDB = 0
		cut.SFXBaselineRMSDB = 0
		cut.SFXBaselineStartUS = 0
		cut.SFXBaselineEndUS = 0
		cut.SFXRMSDeltaDB = 0
		cut.SFXBaselineCompared = false
		if cut.SFXState == contract.ClipEffectVerified {
			cut.SFXState = contract.ClipEffectRendered
		}
		if strings.Contains(cut.Reason, "decoded final audio does not show") {
			cut.Reason = ""
		}
	}
	path := strings.TrimSpace(result.FinalAudio.Path)
	if path == "" {
		return nil
	}
	if probe == nil {
		probe = FFmpegAudioRMSProbe
	}
	if ctx == nil {
		ctx = context.TODO()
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
		// absolute floor only instead of inventing a baseline. Near the head,
		// clamp the baseline window to the samples that exist instead of asking
		// the decoder for a negative start.
		cut.SFXAudible = inside > -55
		left := cut.SFXAtUS - 150_000
		if left < 0 {
			left = 0
		}
		right := left + 100_000
		if right > cut.SFXAtUS {
			right = cut.SFXAtUS
		}
		if right > left {
			baseline, err := probe(ctx, path, left, right-left)
			if err != nil {
				return fmt.Errorf("clip-effects audio evidence: baseline for cut %s: %w", cut.SceneID, err)
			}
			cut.SFXBaselineRMSDB = baseline
			cut.SFXBaselineStartUS = left
			cut.SFXBaselineEndUS = right
			cut.SFXRMSDeltaDB = inside - baseline
			cut.SFXBaselineCompared = true
			cut.SFXAudible = inside > -55 && inside >= baseline+2
		}
		if cut.SFXAudible {
			receipt.SFXAudibleVerified++
			receipt.SFXVerified = receipt.SFXAudibleVerified
			cut.SFXState = contract.ClipEffectVerified
		} else {
			cut.Reason = "decoded final audio does not show the requested SFX above the pre-cut bed"
		}
	}
	if receipt.SFXAudibleVerified < receipt.SFXRequested {
		var details []string
		for i := range receipt.Cuts {
			cut := &receipt.Cuts[i]
			if cut.SFXState == contract.ClipEffectVerified {
				continue
			}
			details = append(details, fmt.Sprintf("scene=%s at=%dms dur=%dms sfx=%.1fdB baseline=%.1fdB",
				cut.SceneID, cut.SFXAtUS/1000, cut.SFXDurationUS/1000,
				cut.SFXWindowRMSDB, cut.SFXBaselineRMSDB))
		}
		return fmt.Errorf("clip-effects audio evidence: %d of %d requested SFX cuts are inaudible in the decoded master: %s",
			receipt.SFXRequested-receipt.SFXAudibleVerified, receipt.SFXRequested, strings.Join(details, "; "))
	}
	return nil
}
