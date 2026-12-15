package audioasset

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const italianGiuseppeTargetF0Hz = 163.0

// normalizeNarratorPitch keeps separately synthesized Italian Giuseppe
// chunks on one measured median F0 while retaining each chunk's local
// intonation. Other voices and natural-pitch requests pass through unchanged.
// The synthesized bytes are normalized before hashing and publication, so the
// voiceover fingerprint's pitch-normalization contract names the delivered
// artifact rather than only the provider request.
func normalizeNarratorPitch(ctx context.Context, input *AudioInput, result *AudioResult) error {
	if input == nil || result == nil || strings.TrimSpace(input.Pitch) == "" || result.LocalPath == "" {
		return nil
	}
	voice := strings.ToLower(strings.TrimSpace(result.Voice))
	if voice == "" {
		voice = strings.ToLower(strings.TrimSpace(input.Voice))
	}
	language := strings.ToLower(strings.TrimSpace(input.Language))
	if !strings.HasPrefix(language, "it") || !strings.Contains(voice, "giuseppe") {
		return nil
	}

	medianF0, err := measureMedianF0(ctx, result.LocalPath)
	if err != nil {
		return fmt.Errorf("measure source F0: %w", err)
	}
	if medianF0 <= 0 || math.IsNaN(medianF0) || math.IsInf(medianF0, 0) {
		return fmt.Errorf("measure source F0: no voiced frames found")
	}
	ratio := italianGiuseppeTargetF0Hz / medianF0
	if math.Abs(ratio-1) < 0.003 {
		return nil
	}

	filter := "rubberband=pitch=" + strconv.FormatFloat(ratio, 'f', 8, 64) + ":tempo=1.0"
	tempPath := filepath.Join(filepath.Dir(result.LocalPath), ".pitch-normalized-"+filepath.Base(result.LocalPath)+".m4a")
	defer os.Remove(tempPath)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", result.LocalPath,
		"-map", "0:a:0", "-vn", "-af", filter, "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", tempPath)
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		return fmt.Errorf("ffmpeg %s: %w: %s", filter, runErr, strings.TrimSpace(string(output)))
	}
	if info, statErr := os.Stat(tempPath); statErr != nil || info.Size() == 0 {
		if statErr != nil {
			return fmt.Errorf("normalized audio output: %w", statErr)
		}
		return fmt.Errorf("normalized audio output is empty")
	}
	originalPath := result.LocalPath
	stablePath := strings.TrimSuffix(tempPath, ".m4a") + "-final.m4a"
	if err := os.Rename(tempPath, stablePath); err != nil {
		return fmt.Errorf("finalize normalized audio: %w", err)
	}
	result.LocalPath = stablePath
	result.CleanedPath = stablePath
	if originalPath != stablePath {
		_ = os.Remove(originalPath)
	}
	return nil
}

func measureMedianF0(ctx context.Context, path string) (float64, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-i", path,
		"-map", "0:a:0", "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "-acodec", "pcm_s16le", "pipe:1")
	raw, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("decode audio: %w", err)
	}
	if len(raw) < 2*640 {
		return 0, fmt.Errorf("decoded audio is too short")
	}
	samples := make([]float64, len(raw)/2)
	for i := range samples {
		samples[i] = float64(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768
	}
	values := make([]float64, 0, len(samples)/160)
	const (
		frameSize = 640 // 40 ms at 16 kHz
		hopSize   = 160 // 10 ms
		minLag    = 44  // ~364 Hz
		maxLag    = 213 // ~75 Hz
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
				continue
			}
			correlation := cross / denominator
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
			values = append(values, 16000/refinedLag)
		}
	}
	if len(values) == 0 {
		return 0, nil
	}
	sort.Float64s(values)
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle], nil
	}
	return (values[middle-1] + values[middle]) / 2, nil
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
