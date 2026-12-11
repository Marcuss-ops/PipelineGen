package cliprender

// trim.go owns the source-window contract (ticket 04).
//
// A trim selects ONE window of the source and makes it the clip: the cut is
// applied during preparation, BEFORE the plan is sealed, so video, audio,
// burned subtitles, overlays, SFX and the light leak all describe the same
// shorter timeline. Without this, a caller had to pre-cut the file outside the
// pipeline and the declared trim could disagree with the delivered duration.
//
// Implementation note (honest limitation, documented in
// docs/tickets/cliprender-styles-20261211/05-trim-nativo-renderinggen.md):
// RenderingGen/Chronon already render a frame RANGE, but Chronon's native mux
// copies the whole source audio stream. A range-only render would therefore
// produce trimmed video with untrimmed audio. Until the audio window is
// supported end-to-end, the window is materialized as ONE certified
// intermediate (video+audio cut, encoded at high quality) and then rendered
// normally. That is one extra generation, never two, and it keeps the
// delivered duration exact. The content-addressed intermediate is uploaded to
// the artifact object store exactly like the SFX-mixed source.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

// trimWindowToleranceMS absorbs container rounding (an 8.041s asset reporting
// 8041ms but whose last packet ends 40ms later). A window that exceeds the
// source by more than this is rejected, never silently clamped.
const trimWindowToleranceMS int64 = 50

// applyTrim cuts the requested window into a derived source artifact, uploads
// the certified bytes, and returns the asset the plan must reference.
func (w *Worker) applyTrim(ctx context.Context, source *MaterializedAsset, trim *TrimSpec, runDir string) (*MaterializedAsset, error) {
	if source == nil || strings.TrimSpace(source.LocalPath) == "" {
		return nil, fmt.Errorf("clip.render: trim requires a materialized source")
	}
	if trim == nil {
		return source, nil
	}
	if trim.StartMS < 0 || trim.EndMS <= trim.StartMS {
		return nil, fmt.Errorf("%w: invalid trim window [%d,%d)", ErrInvalidRequest, trim.StartMS, trim.EndMS)
	}
	// A trim needs a measured source duration: without it the window cannot be
	// validated against the real bytes and ffmpeg could emit an empty cut.
	if source.DurationMS <= 0 {
		return nil, fmt.Errorf("%w: trim requires a known source duration (got %dms)", ErrInvalidRequest, source.DurationMS)
	}
	if trim.StartMS >= source.DurationMS {
		return nil, fmt.Errorf("%w: trim.start_ms %d is at or beyond the source duration %dms", ErrInvalidRequest, trim.StartMS, source.DurationMS)
	}
	endMS := trim.EndMS
	if source.DurationMS > 0 && endMS > source.DurationMS+trimWindowToleranceMS {
		return nil, fmt.Errorf("%w: trim.end_ms %d exceeds the source duration %dms", ErrInvalidRequest, endMS, source.DurationMS)
	}
	if source.DurationMS > 0 && endMS > source.DurationMS {
		endMS = source.DurationMS
	}
	durationMS := endMS - trim.StartMS
	if durationMS < MinTrimDurationMS {
		return nil, fmt.Errorf("%w: trim window is shorter than %dms", ErrInvalidRequest, MinTrimDurationMS)
	}

	out := filepath.Join(runDir, "source-trimmed.mp4")
	if err := cutSourceWindow(ctx, source.LocalPath, trim.StartMS, durationMS, out); err != nil {
		return nil, err
	}
	sha, size, err := digest.SHA256File(out)
	if err != nil {
		return nil, fmt.Errorf("clip.render: hash trimmed source: %w", err)
	}
	if err := uploadObject(ctx, sha, out, "video/mp4"); err != nil {
		return nil, err
	}
	derived := *source
	derived.LocalPath = out
	derived.SHA256 = sha
	derived.SizeBytes = size
	derived.DurationMS = durationMS
	derived.FromCache = false
	return &derived, nil
}

// cutSourceWindow runs the single pre-render cut. Video and audio are cut on
// the SAME window; the audio is normalized to the contract's 48kHz stereo in
// the same pass so a mono source does not need a second transcode later.
func cutSourceWindow(ctx context.Context, sourcePath string, startMS, durationMS int64, outPath string) error {
	if strings.TrimSpace(sourcePath) == "" || durationMS <= 0 {
		return fmt.Errorf("clip.render: trim requires a source path and a positive duration")
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", sourcePath,
		"-ss", formatSecondsMS(startMS),
		"-t", formatSecondsMS(durationMS),
		"-map", "0:v:0", "-map", "0:a:0?",
	}
	// Encoder selection goes through the canonical H.264 lane declaration, not
	// a call-site literal (percheck_video_encoder_policy). The cut is an
	// intermediate: the renderer decodes it, so CRF 23 is a delivery-quality
	// intermediate, not a second delivery encode.
	args = append(args, kernelmedia.CanonicalVideoEncoderArgs()...)
	args = append(args,
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart",
		outPath,
	)
	cmd := exec.CommandContext(ctx, ffmpegPath(), args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("clip.render: cut source window: %w: %s", err, strings.TrimSpace(string(output)))
	}
	info, statErr := os.Stat(outPath)
	if statErr != nil || info.Size() == 0 {
		return fmt.Errorf("clip.render: trimmed source missing at %s", outPath)
	}
	return nil
}

// rebaseCues intersects transcript cues with the trim window and shifts them
// to the new zero. A cue that starts before the window is clipped; a cue that
// ends after it is clipped; a cue entirely outside is dropped. The result is
// what the subtitle compiler sees, so burned captions and the ASS sidecar
// agree with the delivered duration.
func rebaseCues(cues []Cue, trim *TrimSpec) []Cue {
	if trim == nil {
		return cues
	}
	out := make([]Cue, 0, len(cues))
	for _, cue := range cues {
		start := cue.StartMs
		end := cue.EndMs
		if end <= trim.StartMS || start >= trim.EndMS {
			continue
		}
		if start < trim.StartMS {
			start = trim.StartMS
		}
		if end > trim.EndMS {
			end = trim.EndMS
		}
		if end <= start {
			continue
		}
		rebased := cue
		rebased.StartMs = start - trim.StartMS
		rebased.EndMs = end - trim.StartMS
		out = append(out, rebased)
	}
	return out
}

func formatSecondsMS(ms int64) string {
	return strconv.FormatFloat(float64(ms)/1000, 'f', 3, 64)
}
