// Package audiopitch owns the ffmpeg pitch-normalization execution used for
// synthesized narrator audio. It lives under internal/platform/media so raw
// media-binary execution stays inside the canonical media capability
// (percheck_duration_probe_ssot); callers supply paths and the measured
// ratio, never a filter string or a binary invocation of their own.
package audiopitch

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"sort"
	"strings"

	mediabudget "github.com/Marcuss-ops/PipelineGen/internal/platform/media"
)

// acquireSlot joins the process-wide media admission budget (PA §2). Pitch
// and decode are ffmpeg processes like any encoder and must share the cap.
func acquireSlot(ctx context.Context) (func(), error) {
	if mediabudget.EncodingMode() == "legacy" {
		return func() {}, nil
	}
	release, err := mediabudget.Shared().Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("audio pitch: media budget: %w", err)
	}
	return release, nil
}

// NormalizePitch rewrites inputPath to outputPath with the rubberband pitch
// filter at the given ratio (tempo preserved), encoded as MP3.
func NormalizePitch(ctx context.Context, inputPath, outputPath string, ratio float64) error {
	release, err := acquireSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	filter := "rubberband=pitch=" + formatRatio(ratio) + ":tempo=1.0"
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", inputPath,
		"-map", "0:a:0", "-vn", "-af", filter, "-c:a", "libmp3lame", "-q:a", "2", outputPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg %s: %w: %s", filter, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func formatRatio(ratio float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.8f", ratio), "0"), ".")
}

// DecodeMono16k decodes an audio file to mono 16 kHz s16le PCM samples.
func DecodeMono16k(ctx context.Context, path string) ([]float64, error) {
	release, err := acquireSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-i", path,
		"-map", "0:a:0", "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "-acodec", "pcm_s16le", "pipe:1")
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("decode audio: %w", err)
	}
	if len(raw) < 2*640 {
		return nil, fmt.Errorf("decoded audio is too short")
	}
	samples := make([]float64, len(raw)/2)
	for i := range samples {
		samples[i] = float64(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768
	}
	return samples, nil
}

// MedianF0 measures the median fundamental frequency of mono 16 kHz samples
// by normalized autocorrelation over 40 ms frames. It returns 0 when no
// voiced frame passes the energy/correlation gates.
func MedianF0(samples []float64) float64 {
	values := make([]float64, 0, len(samples)/160)
	const (
		frameSize = 640 // 40 ms at 16 kHz
		hopSize   = 160 // 10 ms
		minLag    = 44  // ~364 Hz
		maxLag    = 213 // ~75 Hz
		sampleHz  = 16000
	)
	for start := 0; start+frameSize <= len(samples); start += hopSize {
		frame := samples[start : start+frameSize]
		var power float64
		for _, sample := range frame {
			power += sample * sample
		}
		if math.Sqrt(power/float64(frameSize)) < 0.012 {
			continue
		}
		bestLag, bestCorrelation := 0, 0.0
		for lag := minLag; lag <= maxLag; lag++ {
			correlation := normalizedAutocorrelation(frame, lag)
			if correlation > bestCorrelation {
				bestCorrelation, bestLag = correlation, lag
			}
		}
		if bestLag == 0 || bestCorrelation < 0.35 {
			continue
		}
		// Parabolic interpolation avoids quantizing F0 to a whole-sample lag.
		refinedLag := float64(bestLag)
		if bestLag > minLag && bestLag < maxLag {
			before := normalizedAutocorrelation(frame, bestLag-1)
			center := normalizedAutocorrelation(frame, bestLag)
			after := normalizedAutocorrelation(frame, bestLag+1)
			denominator := before - 2*center + after
			if math.Abs(denominator) > 1e-9 {
				refinedLag += 0.5 * (before - after) / denominator
			}
		}
		if refinedLag > 0 {
			values = append(values, sampleHz/refinedLag)
		}
	}
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle-1] + values[middle]) / 2
}

func normalizedAutocorrelation(frame []float64, lag int) float64 {
	const frameSize = 640
	var cross, left, right float64
	for i := 0; i < frameSize-lag; i++ {
		window := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(frameSize-1))
		a := frame[i] * window
		b := frame[i+lag] * window
		cross += a * b
		left += a * a
		right += b * b
	}
	denominator := math.Sqrt(left * right)
	if denominator <= 0 {
		return 0
	}
	return cross / denominator
}
