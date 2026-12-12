package assemblyready

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// certifySuffix is the repair target. It lives next to the clip so the atomic
// rename stays on the same filesystem.
const certifySuffix = ".certified.mp4"

// CertifyClip measures clipPath and, when the file is NOT assembly-ready,
// repairs it in place with the canonical re-encode before returning.
//
// This is the ONE "never publish a file the remote assembler would refuse"
// primitive: the stock library certifier and the YouTube extraction publish
// gate both call it. repaired reports whether the bytes on disk were replaced,
// so a caller that already hashed the file knows the digest is stale.
//
// Fail-closed: a probe error, a normalize error, or an output that the fresh
// probe still rejects returns an error and leaves no repaired temp behind. A
// caller MUST NOT upload or commit the clip in that case.
func CertifyClip(ctx context.Context, ffmpegPath, ffprobePath, clipPath string) (VideoFacts, bool, error) {
	clipPath = strings.TrimSpace(clipPath)
	if clipPath == "" {
		return VideoFacts{}, false, fmt.Errorf("certify clip: empty path")
	}
	if strings.TrimSpace(ffprobePath) == "" {
		ffprobePath = FFprobePath(ffmpegPath)
	}
	facts, err := ProbeVideo(ctx, ffprobePath, clipPath)
	if err != nil {
		return VideoFacts{}, false, fmt.Errorf("certify clip %s: %w", filepath.Base(clipPath), err)
	}
	if facts.AssemblyReady() {
		return facts, false, nil
	}

	// The clip cannot be packet-copied by the remote assembler. NormalizeVerified
	// is the ONLY repair path (no ad-hoc -ss/-itsoffset): it proves the output
	// with a fresh probe before the caller may publish it.
	repairedPath := clipPath + certifySuffix
	normalized, err := NormalizeVerified(ctx, ffmpegPath, ffprobePath, clipPath, repairedPath)
	if err != nil {
		return facts, false, fmt.Errorf("certify clip %s (initial deficiencies: %s): %w",
			filepath.Base(clipPath), strings.Join(facts.Deficiencies(), "; "), err)
	}
	if err := os.Rename(repairedPath, clipPath); err != nil {
		_ = os.Remove(repairedPath)
		return facts, false, fmt.Errorf("replace clip %s after normalize: %w", filepath.Base(clipPath), err)
	}
	return normalized, true, nil
}
