package assemblyready

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// probeTimeout bounds one ffprobe call. A stuck network mount must fail the
// audit instead of hanging the indexer.
const probeTimeout = 2 * time.Minute

// ffprobeStream is the subset of `ffprobe -show_streams` this package reads.
type ffprobeStream struct {
	CodecName     string `json:"codec_name"`
	Profile       string `json:"profile"`
	Level         int    `json:"level"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	PixFmt        string `json:"pix_fmt"`
	HasBFrames    int    `json:"has_b_frames"`
	RFrameRate    string `json:"r_frame_rate"`
	AvgFrameRate  string `json:"avg_frame_rate"`
	ExtradataHash string `json:"extradata_hash"`
}

// FFprobePath derives the probe binary from the configured ffmpeg path so the
// audit uses the same toolchain build the rest of the pipeline runs. An empty
// or bare ffmpeg name falls back to PATH resolution.
func FFprobePath(ffmpegPath string) string {
	ffmpegPath = strings.TrimSpace(ffmpegPath)
	if dir := filepath.Dir(ffmpegPath); dir != "" && dir != "." {
		return filepath.Join(dir, "ffprobe")
	}
	return "ffprobe"
}

// ProbeVideo measures the first video stream of path. It fails closed: an
// unreadable file, a missing stream or a malformed response is an error, never
// a zero-value VideoFacts that would read as "everything is wrong" or, worse,
// be skipped.
func ProbeVideo(ctx context.Context, ffprobePath, path string) (VideoFacts, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return VideoFacts{}, fmt.Errorf("probe video: empty path")
	}
	if strings.TrimSpace(ffprobePath) == "" {
		ffprobePath = FFprobePath("")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	args := []string{
		"-v", "error",
		"-select_streams", "v:0",
		"-show_streams",
		"-show_data_hash", "sha256",
		"-of", "json",
		path,
	}
	raw, err := exec.CommandContext(ctx, ffprobePath, args...).Output()
	if err != nil {
		return VideoFacts{}, fmt.Errorf("probe video %s: %w", filepath.Base(path), err)
	}
	var report struct {
		Streams []ffprobeStream `json:"streams"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return VideoFacts{}, fmt.Errorf("probe video %s: decode ffprobe response: %w", filepath.Base(path), err)
	}
	if len(report.Streams) == 0 {
		return VideoFacts{}, fmt.Errorf("probe video %s: no video stream", filepath.Base(path))
	}
	stream := report.Streams[0]
	fpsNum, fpsDen := parseFrameRate(stream.AvgFrameRate)
	if fpsNum <= 0 || fpsDen <= 0 {
		fpsNum, fpsDen = parseFrameRate(stream.RFrameRate)
	}
	return VideoFacts{
		Codec:           strings.ToLower(strings.TrimSpace(stream.CodecName)),
		Profile:         strings.ToLower(strings.TrimSpace(stream.Profile)),
		Level:           stream.Level,
		HasBFrames:      stream.HasBFrames,
		Width:           stream.Width,
		Height:          stream.Height,
		PixelFormat:     strings.ToLower(strings.TrimSpace(stream.PixFmt)),
		FPSNum:          fpsNum,
		FPSDen:          fpsDen,
		ExtradataSHA256: strings.ToLower(strings.TrimPrefix(strings.TrimSpace(stream.ExtradataHash), "SHA256:")),
	}, nil
}

// parseFrameRate turns ffprobe's "num/den" string into integers. "0/0" (which
// ffprobe reports for variable-rate streams) is returned as 0/0 so the caller
// can tell "unmeasured" from "measured at zero".
func parseFrameRate(raw string) (int, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0
	}
	parts := strings.Split(raw, "/")
	if len(parts) != 2 {
		return atoiOrZero(raw), 1
	}
	return atoiOrZero(parts[0]), atoiOrZero(parts[1])
}
