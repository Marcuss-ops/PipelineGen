// Package probe owns the ffmpeg/ffprobe process invocations used by
// evidence checks. Keeping them under internal/platform/media is the single
// allowed boundary for direct media-tool subprocesses.
package probe

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func FrameLuma(ctx context.Context, path string, startUS, durationUS int64) ([]float64, error) {
	if strings.TrimSpace(path) == "" || startUS < 0 || durationUS <= 0 {
		return nil, fmt.Errorf("frame luma probe: invalid window [%dus,%dus]", startUS, startUS+durationUS)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("frame luma probe: ffmpeg is unavailable: %w", err)
	}
	args := []string{
		"-v", "info", "-nostats",
		"-ss", fmt.Sprintf("%.6f", float64(startUS)/1_000_000),
		"-t", fmt.Sprintf("%.6f", float64(durationUS)/1_000_000),
		"-i", path, "-an",
		"-vf", "signalstats,metadata=print:key=lavfi.signalstats.YAVG",
		"-f", "null", "-",
	}
	out, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("frame luma probe: ffmpeg failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	const marker = "lavfi.signalstats.YAVG="
	var values []float64
	for _, line := range strings.Split(string(out), "\n") {
		if idx := strings.Index(line, marker); idx >= 0 {
			raw := strings.TrimSpace(line[idx+len(marker):])
			if v, err := strconv.ParseFloat(raw, 64); err == nil {
				values = append(values, v)
			}
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("frame luma probe: signalstats reported no frames")
	}
	return values, nil
}

func AudioRMS(ctx context.Context, path string, startUS, durationUS int64) (float64, error) {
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
			if db, err := strconv.ParseFloat(value, 64); err == nil {
				return db, nil
			}
		}
	}
	return 0, fmt.Errorf("audio RMS probe: astats reported no RMS level")
}

// MP4Durations returns the presented video and audio stream durations in
// microseconds from ffprobe. A missing stream reports -1.
func MP4Durations(ctx context.Context, path string) (videoUS, audioUS int64, err error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-show_entries", "stream=codec_type,duration", "-of", "default=nw=1", path)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("ffprobe %s: %w", path, err)
	}
	videoUS, audioUS = -1, -1
	current := ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "codec_type=video":
			current = "video"
		case line == "codec_type=audio":
			current = "audio"
		case strings.HasPrefix(line, "duration="):
			sec, convErr := strconv.ParseFloat(strings.TrimPrefix(line, "duration="), 64)
			if convErr != nil {
				continue
			}
			switch current {
			case "video":
				videoUS = int64(sec * 1_000_000)
			case "audio":
				audioUS = int64(sec * 1_000_000)
			}
		}
	}
	return videoUS, audioUS, nil
}
