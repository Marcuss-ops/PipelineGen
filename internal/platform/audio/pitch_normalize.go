package audioasset

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/audiopitch"
)

const italianGiuseppeTargetF0Hz = 163.0

// normalizeNarratorPitch keeps separately synthesized Italian Giuseppe
// chunks on one measured median F0 while retaining each chunk's local
// intonation. Other voices and natural-pitch requests pass through unchanged.
// The synthesized bytes are normalized before hashing and publication, so the
// voiceover fingerprint's pitch-normalization contract names the delivered
// artifact rather than only the provider request.
//
// The ffmpeg execution itself lives in the canonical media capability
// (internal/platform/media/audiopitch); this package only decides WHEN a
// chunk needs correction and by which ratio (percheck_duration_probe_ssot).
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

	tempPath := filepath.Join(filepath.Dir(result.LocalPath), ".pitch-normalized-"+filepath.Base(result.LocalPath)+".mp3")
	defer func() { _ = os.Remove(tempPath) }()
	if err := audiopitch.NormalizePitch(ctx, result.LocalPath, tempPath, ratio); err != nil {
		return err
	}
	if info, statErr := os.Stat(tempPath); statErr != nil || info.Size() == 0 {
		if statErr != nil {
			return fmt.Errorf("normalized audio output: %w", statErr)
		}
		return fmt.Errorf("normalized audio output is empty")
	}
	originalPath := result.LocalPath
	stablePath := strings.TrimSuffix(tempPath, ".mp3") + "-final.mp3"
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
	samples, err := audiopitch.DecodeMono16k(ctx, path)
	if err != nil {
		return 0, err
	}
	return audiopitch.MedianF0(samples), nil
}
