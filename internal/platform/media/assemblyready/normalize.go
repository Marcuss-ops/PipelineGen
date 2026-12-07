package assemblyready

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// encodeTimeout bounds one canonical re-encode. A 5 s stock clip encodes in
// seconds; the ceiling exists so a wedged ffmpeg fails the command instead of
// blocking the whole folder.
const encodeTimeout = 30 * time.Minute

// NormalizeFilter is the geometry half of the canonical stock recipe: cover
// 1920x1080 without letterboxing, force CFR 24, square pixels, yuv420p.
//
// It mirrors internal/platform/downloader/mirror_sections.go, which produces
// the same lane for downloaded sections. The encoder block itself is NOT
// duplicated here: CanonicalVideoEncoderArgs() is the single owner.
const NormalizeFilter = "scale=1920:1080:force_original_aspect_ratio=increase,crop=1920:1080,setsar=1,fps=24,format=yuv420p"

// Normalize re-encodes input to the canonical lane at output. Audio is copied
// untouched: the remote worker packet-copies only the video stream.
func Normalize(ctx context.Context, ffmpegPath, input, output string) error {
	input = strings.TrimSpace(input)
	output = strings.TrimSpace(output)
	if input == "" || output == "" {
		return fmt.Errorf("normalize: input and output are required")
	}
	if strings.TrimSpace(ffmpegPath) == "" {
		ffmpegPath = "ffmpeg"
	}
	ctx, cancel := context.WithTimeout(ctx, encodeTimeout)
	defer cancel()

	args := []string{
		"-nostdin", "-y", "-hide_banner", "-loglevel", "error",
		"-i", input,
		"-map", "0:v:0", "-map", "0:a?",
		"-vf", NormalizeFilter,
	}
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args,
		// -vsync cfr is the cross-version spelling of -fps_mode cfr: the
		// pinned deployment ffmpeg (4.4.2) does not know -fps_mode.
		"-vsync", "cfr",
		"-c:a", "copy",
		output,
	)
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fmt.Errorf("normalize: create output directory: %w", err)
	}
	if err := exec.CommandContext(ctx, ffmpegPath, args...).Run(); err != nil {
		_ = os.Remove(output)
		return fmt.Errorf("normalize %s: %w", filepath.Base(input), err)
	}
	return nil
}

// NormalizeVerified encodes input to output and proves the result with a fresh
// probe. A file that still is not assembly-ready is deleted and reported: the
// caller must never upload a "normalized" file that the worker would refuse.
func NormalizeVerified(ctx context.Context, ffmpegPath, ffprobePath, input, output string) (VideoFacts, error) {
	if err := Normalize(ctx, ffmpegPath, input, output); err != nil {
		return VideoFacts{}, err
	}
	facts, err := ProbeVideo(ctx, ffprobePath, output)
	if err != nil {
		_ = os.Remove(output)
		return VideoFacts{}, err
	}
	if problems := facts.Deficiencies(); len(problems) > 0 {
		_ = os.Remove(output)
		return facts, fmt.Errorf("normalize %s: output still not assembly-ready: %s",
			filepath.Base(input), strings.Join(problems, "; "))
	}
	return facts, nil
}
