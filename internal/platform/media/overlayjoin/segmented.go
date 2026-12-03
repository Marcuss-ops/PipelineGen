package overlayjoin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// segmentedInputThreshold is the number of simultaneous overlay inputs above
// which the join stops building one graph with every clip. ffmpeg opens all
// inputs at graph configuration time and an overlay whose secondary input has
// its PTS shifted into the future queues that input's frames until the main
// timeline reaches the window. With 74 certified clips that queue is what took
// ffmpeg to 15.6 GiB in production (11.7 GiB on the 74-input reproduction) and
// got the assembly killed by the kernel.
//
// It is a variable so the frame-identity test can force the segmented path on a
// small fixture.
var segmentedInputThreshold = 16

// segmentDuration is the timeline length of one compressed intermediate. It
// is a whole number of frames at integer frame rates, keeping segment
// boundaries on the frame grid.
var segmentDuration = 15 * time.Second

// Segmented joins keep intermediates in the delivery codec. The background is
// normalized once across the complete timeline, so each segment reads the
// correct continuous frame instead of restarting a short loop at its boundary.
func runSegmented(ctx context.Context, spec Spec, ffmpeg string) (Result, error) {
	workRoot := strings.TrimSpace(spec.TempRoot)
	if override := strings.TrimSpace(os.Getenv("OVERLAYJOIN_TEMP_DIR")); override != "" {
		workRoot = override
	}
	if workRoot == "" {
		workRoot = filepath.Dir(spec.OutputPath)
	}
	if err := os.MkdirAll(workRoot, 0o700); err != nil {
		return Result{}, fmt.Errorf("overlayjoin: create temp root %s: %w", workRoot, err)
	}
	if os.Getenv("OVERLAYJOIN_KEEP_PARTS") == "" {
		if err := cleanupStaleParts(workRoot, 24*time.Hour); err != nil {
			return Result{}, fmt.Errorf("overlayjoin: clean stale temp directories in %s: %w", workRoot, err)
		}
	}
	required, err := estimateIntermediateBytes(spec)
	if err != nil {
		return Result{}, fmt.Errorf("overlayjoin: estimate intermediate space: %w", err)
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(workRoot, &fs); err != nil {
		return Result{}, fmt.Errorf("overlayjoin: inspect temp filesystem %s: %w", workRoot, err)
	}
	available := uint64(fs.Bavail) * uint64(fs.Bsize)
	if required > 0 && uint64(required) > available {
		return Result{}, fmt.Errorf("overlayjoin: insufficient temp space at %s: estimated intermediate requirement %d bytes, available %d bytes; set OVERLAYJOIN_TEMP_DIR to a filesystem with sufficient space", workRoot, required, available)
	}
	workDir, err := os.MkdirTemp(workRoot, ".overlayjoin-parts-")
	if err != nil {
		return Result{}, fmt.Errorf("overlayjoin: create parts dir: %w", err)
	}
	if os.Getenv("OVERLAYJOIN_KEEP_PARTS") == "" {
		defer func() { _ = os.RemoveAll(workDir) }()
	} else {
		fmt.Fprintf(os.Stderr, "overlayjoin: parts kept in %s\n", workDir)
	}

	fps := spec.fps()
	segmentUS := int64(segmentDuration / time.Microsecond)

	backgroundPath := ""
	if spec.BackgroundPath != "" {
		backgroundPath = filepath.Join(workDir, "background-loop.mp4")
		if err := runFFmpeg(ctx, ffmpeg, 30*time.Minute, backgroundArgs(spec, backgroundPath, time.Duration(spec.DurationUS)*time.Microsecond)); err != nil {
			return Result{}, fmt.Errorf("overlayjoin: normalized background: %w", err)
		}
	}

	type part struct {
		path  string
		durUS int64
	}
	parts := make([]part, 0, spec.DurationUS/segmentUS+1)
	for start := int64(0); start < spec.DurationUS; {
		// Split only where the active clip set changes. Sparse active windows
		// and blank gaps each become one process, regardless of duration. Keep
		// the 15-second cap only when a segment would open more inputs than the
		// single-graph memory threshold.
		end := spec.DurationUS
		for _, clip := range spec.Clips {
			for _, boundary := range []int64{clip.StartUS, clip.StartUS + clip.DurationUS} {
				if boundary > start && boundary < end {
					end = boundary
				}
			}
		}
		active := activeClipIndices(spec.Clips, start, end)
		if len(active) >= segmentedInputThreshold && end-start > segmentUS {
			end = start + segmentUS
		}
		path := filepath.Join(workDir, fmt.Sprintf("part-%03d.mp4", len(parts)))
		if err := runFFmpeg(ctx, ffmpeg, 20*time.Minute,
			segmentArgs(spec, backgroundPath, start, end, path)); err != nil {
			return Result{}, fmt.Errorf("overlayjoin: segment %d: %w", len(parts), err)
		}
		parts = append(parts, part{path: path, durUS: end - start})
		start = end
	}

	// The concat demuxer offsets the next file by the previous file's duration.
	// Pin each segment's explicit duration so frame-aligned H.264 packet concat
	// preserves the timeline span at every boundary.
	listPath := filepath.Join(workDir, "parts.txt")
	var list strings.Builder
	for _, p := range parts {
		fmt.Fprintf(&list, "file '%s'\nduration %s\n", strings.ReplaceAll(p.path, "'", "'\\''"), seconds(p.durUS))
	}
	if err := os.WriteFile(listPath, []byte(list.String()), 0o600); err != nil {
		return Result{}, fmt.Errorf("overlayjoin: write parts list: %w", err)
	}
	if err := runFFmpeg(ctx, ffmpeg, 30*time.Minute, concatArgs(spec, listPath, fps)); err != nil {
		return Result{}, fmt.Errorf("overlayjoin: final encode: %w", err)
	}
	info, err := os.Stat(spec.OutputPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return Result{}, fmt.Errorf("overlayjoin: ffmpeg produced no output at %s", spec.OutputPath)
	}
	return Result{Path: spec.OutputPath, SizeBytes: info.Size(), DurationUS: spec.DurationUS}, nil
}

// cleanupStaleParts removes only abandoned work directories owned by this
// renderer. Active renders are far shorter than the retention age, and every
// invocation uses a unique directory, so concurrent jobs are left untouched.
func cleanupStaleParts(root string, maxAge time.Duration) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".overlayjoin-parts-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// estimateIntermediateBytes budgets the compressed segment set and final
// output at 6 Mbit/s, plus a continuous background at 2 Mbit/s when present,
// 20% headroom, and 64 MiB for audio, container overhead and manifests. No
// longform timeline is expanded to raw YUV or FFV1.
func estimateIntermediateBytes(spec Spec) (int64, error) {
	if spec.DurationUS <= 0 || spec.Width <= 0 || spec.Height <= 0 || spec.fps() <= 0 {
		return 0, fmt.Errorf("duration, dimensions, and frame rate must be positive")
	}
	const (
		maxInt64        = int64(^uint64(0) >> 1)
		videoBitrateBPS = int64(6_000_000)
		copies          = int64(2)
		backgroundBPS   = int64(2_000_000)
		fixedBytes      = int64(64 * 1024 * 1024)
	)
	durationSeconds := spec.DurationUS / 1_000_000
	bytesPerSecond := videoBitrateBPS * copies / 8
	if spec.BackgroundPath != "" {
		bytesPerSecond += backgroundBPS / 8
	}
	bytesPerSecondWithHeadroom := bytesPerSecond * 6 / 5
	if durationSeconds > (maxInt64-fixedBytes)/bytesPerSecondWithHeadroom {
		return 0, fmt.Errorf("compressed intermediate estimate overflows for duration_us=%d", spec.DurationUS)
	}
	compressed := durationSeconds * bytesPerSecond
	return compressed + compressed/5 + fixedBytes, nil
}

// backgroundArgs renders a continuous H.264 background for the requested
// timeline duration. This preserves the source's natural cycle and lets each
// segment seek to its timeline offset without restarting the loop.
func backgroundArgs(spec Spec, out string, loop time.Duration) []string {
	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-filter_complex_threads", "1", "-threads", "1"}
	if spec.BackgroundPath != "" {
		args = append(args, "-stream_loop", "-1", "-i", spec.BackgroundPath)
	} else {
		args = append(args, "-f", "lavfi", "-i",
			fmt.Sprintf("color=c=black:s=%dx%d:r=%d", spec.Width, spec.Height, spec.fps()))
	}
	graph := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=%d,setpts=PTS-STARTPTS[v]",
		spec.Width, spec.Height, spec.Width, spec.Height, spec.fps())
	args = append(args, "-filter_complex", graph, "-map", "[v]", "-an")
	args = append(args, "-t", seconds(loop.Microseconds()))
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args, "-b:v", "2000k")
	return append(args, "-r", fmt.Sprint(spec.fps()), "-an", "-movflags", "+faststart", out)
}

// segmentArgs renders [start,end) with only the clips that intersect it. A clip
// crossing the boundary is trimmed to the part inside the segment on the frame
// grid, which is what `overlay` shows for that part of the window anyway.
func segmentArgs(spec Spec, background string, start, end int64, out string) []string {
	active := activeClipIndices(spec.Clips, start, end)

	args := []string{"-y", "-hide_banner", "-loglevel", "error",
		"-filter_complex_threads", strconv.Itoa(filterThreads(len(active)))}
	if background != "" {
		args = append(args, "-ss", seconds(start), "-threads", "1", "-i", background)
	} else {
		// A color background is cheap to synthesize per segment. Writing a
		// full-duration all-intra FFV1 black movie first only wastes tmpfs and
		// is unnecessary because the segment graph already owns its time window.
		args = append(args, "-f", "lavfi", "-i",
			fmt.Sprintf("color=c=black:s=%dx%d:r=%d", spec.Width, spec.Height, spec.fps()))
	}
	for _, i := range active {
		args = append(args, "-threads", "1", "-i", spec.Clips[i].Path)
	}

	filters := []string{"[0:v]setpts=PTS-STARTPTS[base]"}
	video := "[base]"
	for j, i := range active {
		clip := spec.Clips[i]
		clipEnd := clip.StartUS + clip.DurationUS
		from := clip.StartUS
		if start > from {
			from = start
		}
		to := clipEnd
		if end < to {
			to = end
		}
		// trim is a hard frame gate: start it on the frame boundary at or below
		// the window offset, so the first frame is the one overlay's floor-based
		// sync shows in the continuous graph.
		trimStart := float64(from-clip.StartUS) / 1e6
		trimStart = floorFrame(trimStart, spec.fps())
		duration := float64(to-from) / 1e6
		shift := float64(from-start) / 1e6
		filters = append(filters, fmt.Sprintf(
			"[%d:v]trim=start=%.6f:duration=%.6f,setpts=PTS-STARTPTS+%.6f/TB[ov%d]",
			j+1, trimStart, duration, shift, j))
		next := fmt.Sprintf("[s%d]", j)
		filters = append(filters, fmt.Sprintf(
			"%s[ov%d]overlay=0:0:format=auto:eof_action=pass:shortest=0:enable='between(t,%.6f,%.6f)'%s",
			video, j, shift, shift+duration, next))
		video = next
	}

	args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", video, "-an", "-t", seconds(end-start))
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	return append(args, "-r", fmt.Sprint(spec.fps()), "-an", "-movflags", "+faststart", out)
}

func activeClipIndices(clips []Clip, start, end int64) []int {
	active := make([]int, 0, len(clips))
	for i, clip := range clips {
		clipEnd := clip.StartUS + clip.DurationUS
		if clip.StartUS < end && clipEnd > start {
			active = append(active, i)
		}
	}
	return active
}

// concatArgs joins the frame-aligned H.264 segments and muxes the master audio,
// matching the single-graph invocation's audio contract.
func concatArgs(spec Spec, listPath string, fps int) []string {
	args := []string{"-y", "-hide_banner", "-loglevel", "error",
		"-f", "concat", "-safe", "0", "-i", listPath,
		"-i", spec.AudioPath,
		"-map", "0:v:0", "-map", "1:a:0", "-t", seconds(spec.DurationUS)}
	return append(args, "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", spec.OutputPath)
}

func runFFmpeg(ctx context.Context, ffmpeg string, timeout time.Duration, args []string) error {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, ffmpeg, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %w: %s", err, truncate(string(output), 800))
	}
	return nil
}

func seconds(us int64) string {
	return fmt.Sprintf("%.6f", float64(us)/1e6)
}

func floorFrame(seconds float64, fps int) float64 {
	if fps <= 0 || seconds <= 0 {
		return 0
	}
	frames := float64(int(seconds*float64(fps) + 1e-9))
	return frames / float64(fps)
}
