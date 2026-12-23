package assemblyready

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// probeTimeout bounds one ffprobe call. A stuck network mount must fail the
// audit instead of hanging the indexer.
const probeTimeout = 2 * time.Minute

// ffprobeStream is the subset of `ffprobe -show_streams` this package reads.
//
// The VUI facts are read because the SPS/VUI carries the pixel aspect ratio and
// the colour tags as well as the profile: two streams can agree on codec,
// geometry and cadence and still describe different pixels. The decoder
// configuration hash covers them for the canonical lane, but the gate must be
// able to NAME an anamorphic or mistagged source instead of reporting an
// opaque "extradata mismatch", and the negotiated non-canonical lane has no
// canonical hash to compare at all.
type ffprobeStream struct {
	CodecName         string `json:"codec_name"`
	Duration          string `json:"duration"`
	NBFrames          string `json:"nb_frames"`
	NBReadFrames      string `json:"nb_read_frames"`
	Profile           string `json:"profile"`
	Level             int    `json:"level"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	PixFmt            string `json:"pix_fmt"`
	HasBFrames        int    `json:"has_b_frames"`
	RFrameRate        string `json:"r_frame_rate"`
	AvgFrameRate      string `json:"avg_frame_rate"`
	ExtradataHash     string `json:"extradata_hash"`
	SampleAspectRatio string `json:"sample_aspect_ratio"`
	TimeBase          string `json:"time_base"`
	ColorRange        string `json:"color_range"`
	ColorSpace        string `json:"color_space"`
	ColorTransfer     string `json:"color_transfer"`
	ColorPrimaries    string `json:"color_primaries"`
	FieldOrder        string `json:"field_order"`
}

// ffprobePacket is the packet-level view used for the GOP audit. Packet flags
// are cheap to read (no decode) and are the same evidence the remote certifier
// uses for packet-copy windows.
type ffprobePacket struct {
	Flags   string `json:"flags"`
	PTSTime string `json:"pts_time"`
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
//
// Since TP-15 the measurement is served through the SHA-256 certificate cache
// (in-process L1 + optional persistent L2) and every real execution runs under
// the global ffprobe semaphore. Same bytes + same toolchain + same policy yield
// the same VideoFacts, so retries, waves and sibling callers reuse one decode.
func ProbeVideo(ctx context.Context, ffprobePath, path string) (VideoFacts, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return VideoFacts{}, fmt.Errorf("probe video: empty path")
	}
	if strings.TrimSpace(ffprobePath) == "" {
		ffprobePath = FFprobePath("")
	}
	return probeVideoCached(ctx, ffprobePath, path, "")
}

// runFFprobe is the raw uncached ffprobe invocation. Callers own the timeout
// and the concurrency slot.
func runFFprobe(ctx context.Context, ffprobePath, path string) (VideoFacts, error) {
	args := []string{
		"-v", "error",
		"-select_streams", "v:0",
		"-count_frames",
		"-show_streams",
		"-show_entries", "stream=codec_name,duration,nb_frames,nb_read_frames,profile,level,width,height,pix_fmt,has_b_frames,r_frame_rate,avg_frame_rate,extradata_hash,sample_aspect_ratio,time_base,color_range,color_space,color_transfer,color_primaries,field_order:packet=flags,pts_time",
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
		Packets []ffprobePacket `json:"packets"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return VideoFacts{}, fmt.Errorf("probe video %s: decode ffprobe response: %w", filepath.Base(path), err)
	}
	if len(report.Streams) == 0 {
		return VideoFacts{}, fmt.Errorf("probe video %s: no video stream", filepath.Base(path))
	}
	stream := report.Streams[0]
	frameCount := measuredFrameCount(stream.NBReadFrames, stream.NBFrames)
	fpsNum, fpsDen := parseFrameRate(stream.AvgFrameRate)
	if fpsNum <= 0 || fpsDen <= 0 {
		fpsNum, fpsDen = parseFrameRate(stream.RFrameRate)
	}
	sarNum, sarDen := parseSampleAspectRatio(stream.SampleAspectRatio)
	timeBaseNum, timeBaseDen := parseFrameRate(stream.TimeBase)
	facts := VideoFacts{
		StreamDuration:  measuredVideoStreamDuration(stream.Duration, strconv.FormatInt(frameCount, 10), fpsNum, fpsDen),
		FrameCount:      frameCount,
		Codec:           strings.ToLower(strings.TrimSpace(stream.CodecName)),
		Profile:         strings.ToLower(strings.TrimSpace(stream.Profile)),
		Level:           stream.Level,
		HasBFrames:      stream.HasBFrames,
		Width:           stream.Width,
		Height:          stream.Height,
		PixelFormat:     strings.ToLower(strings.TrimSpace(stream.PixFmt)),
		FPSNum:          fpsNum,
		FPSDen:          fpsDen,
		SARNum:          sarNum,
		SARDen:          sarDen,
		TimeBaseNum:     timeBaseNum,
		TimeBaseDen:     timeBaseDen,
		ColorRange:      strings.ToLower(strings.TrimSpace(stream.ColorRange)),
		ColorSpace:      strings.ToLower(strings.TrimSpace(stream.ColorSpace)),
		ColorTransfer:   strings.ToLower(strings.TrimSpace(stream.ColorTransfer)),
		ColorPrimaries:  strings.ToLower(strings.TrimSpace(stream.ColorPrimaries)),
		FieldOrder:      strings.ToLower(strings.TrimSpace(stream.FieldOrder)),
		ExtradataSHA256: strings.ToLower(strings.TrimPrefix(strings.TrimSpace(stream.ExtradataHash), "SHA256:")),
	}
	facts.GOPFrames, facts.GOPAligned = gopCadence(report.Packets)
	facts.FirstFrameKeyframe = len(report.Packets) > 0 && packetIsKeyframe(report.Packets[0].Flags)
	facts.ClosedGOP = facts.GOPAligned && facts.FirstFrameKeyframe && facts.HasBFrames == 0
	if len(report.Packets) > 0 {
		if firstPTS, ok := parseFiniteFloat(report.Packets[0].PTSTime); ok {
			facts.FirstPacketPTSTime = firstPTS
			facts.FirstPacketPTSKnown = true
		}
	}
	return facts, nil
}

// measuredFrameCount prefers nb_read_frames, which is counted by ffprobe over
// the selected video stream. nb_frames is a valid fallback when the demuxer
// declares an exact count. A duration-derived estimate is never a certificate.
func measuredFrameCount(rawRead, rawDeclared string) int64 {
	for _, raw := range []string{rawRead, rawDeclared} {
		frames, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err == nil && frames > 0 {
			return frames
		}
	}
	return 0
}

// measuredVideoStreamDuration takes the most conservative positive duration
// supported by ffprobe's v:0 stream facts. Container duration is not queried:
// an AAC tail must not widen a video source window past its final frame.
func measuredVideoStreamDuration(rawDuration, rawFrames string, fpsNum, fpsDen int) time.Duration {
	var duration time.Duration
	if seconds, err := strconv.ParseFloat(strings.TrimSpace(rawDuration), 64); err == nil && seconds > 0 {
		duration = time.Duration(seconds * float64(time.Second))
	}
	frames, frameErr := strconv.ParseInt(strings.TrimSpace(rawFrames), 10, 64)
	if frameErr == nil && frames > 0 && fpsNum > 0 && fpsDen > 0 {
		fromFrames := time.Duration(float64(frames) * float64(fpsDen) / float64(fpsNum) * float64(time.Second))
		if fromFrames > 0 && (duration <= 0 || fromFrames < duration) {
			duration = fromFrames
		}
	}
	return duration
}

// gopCadence derives the observed keyframe spacing and whether the stream
// follows the canonical 48-frame keyframe grid. The grid check mirrors the
// remote fragment certifier: every boundary 0, 48, 96, … is a keyframe and no
// packet off the grid is one. A file shorter than one GOP only has boundary 0,
// so it is aligned when frame 0 is a keyframe.
func gopCadence(packets []ffprobePacket) (int, bool) {
	if len(packets) == 0 {
		return 0, false
	}
	keyframes := make([]int, 0, len(packets)/kernelmedia.CanonicalVideoGOP+1)
	for index, packet := range packets {
		if packetIsKeyframe(packet.Flags) {
			keyframes = append(keyframes, index)
		}
	}
	interval := 0
	if len(keyframes) > 1 {
		interval = keyframes[1] - keyframes[0]
	}
	for index := range packets {
		shouldKey := index == 0 || index%kernelmedia.CanonicalVideoGOP == 0
		if packetIsKeyframe(packets[index].Flags) != shouldKey {
			return interval, false
		}
	}
	return interval, true
}

func packetIsKeyframe(flags string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(flags)), "K")
}

// parseSampleAspectRatio turns ffprobe's "num:den" spelling into integers. The
// probe reports "N/A" for a stream that declares none, which is unmeasured (0/0),
// never square by accident.
func parseSampleAspectRatio(raw string) (int, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return 0, 0
	}
	return atoiOrZero(parts[0]), atoiOrZero(parts[1])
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
