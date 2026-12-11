package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// ClipCertifier proves that one produced stock clip is packet-copy compatible
// (video stream present, first video packet at PTS 0) BEFORE the bytes are
// hashed, uploaded and committed.
//
// Ticket belen-stefano-postmortem/01: the metadata layer learned to distinguish
// "PTS unknown" from "PTS zero", but stock.extract_clips still published the
// cutter's bytes without probing them. A clip whose first packet starts at a
// non-zero origin is rejected by the remote assembler, so the certification (and
// the canonical re-encode) has to run where the bytes are produced.
//
// A nil certifier is the supported "not wired" value: fixtures and callers that
// never assemble the clips keep their historical behavior.
type ClipCertifier interface {
	// CertifyClip measures clipPath and returns the facts it certified. When
	// the first packet origin is unknown or non-zero it repairs the file with
	// the canonical re-encode and re-probes it. A non-nil error means the clip
	// MUST NOT be published.
	CertifyClip(ctx context.Context, clipPath string) (assemblyready.VideoFacts, error)
}

// NewAssemblyReadyClipCertifier builds the production certifier. FFMPEG_PATH is
// the same knob the rest of the pipeline reads; ffprobe is derived from it so
// the audit runs with the deployed toolchain.
func NewAssemblyReadyClipCertifier() ClipCertifier {
	ffmpegPath := strings.TrimSpace(os.Getenv("FFMPEG_PATH"))
	if ffmpegPath == "" {
		ffmpegPath = "ffmpeg"
	}
	return assemblyReadyClipCertifier{ffmpegPath: ffmpegPath}
}

type assemblyReadyClipCertifier struct {
	ffmpegPath string
}

// certifiedSuffix is the repair target. It lives next to the produced clip so
// the atomic rename stays on the same filesystem.
const certifiedSuffix = ".certified.mp4"

func (c assemblyReadyClipCertifier) CertifyClip(ctx context.Context, clipPath string) (assemblyready.VideoFacts, error) {
	ffprobePath := assemblyready.FFprobePath(c.ffmpegPath)
	facts, err := assemblyready.ProbeVideo(ctx, ffprobePath, clipPath)
	if err != nil {
		return assemblyready.VideoFacts{}, fmt.Errorf("certify stock clip %s: %w", filepath.Base(clipPath), err)
	}
	if facts.AssemblyReady() {
		return facts, nil
	}

	// The clip cannot be packet-copied by the remote assembler. NormalizeVerified
	// is the ONLY repair path (no ad-hoc -ss/-itsoffset): it proves the output
	// with a fresh probe before the caller may publish it.
	repairedPath := clipPath + certifiedSuffix
	normalized, err := assemblyready.NormalizeVerified(ctx, c.ffmpegPath, ffprobePath, clipPath, repairedPath)
	if err != nil {
		return facts, fmt.Errorf("normalize stock clip %s (initial deficiencies: %s): %w", filepath.Base(clipPath), strings.Join(facts.Deficiencies(), "; "), err)
	}
	if deficiencies := normalized.Deficiencies(); len(deficiencies) != 0 {
		_ = os.Remove(repairedPath)
		return facts, fmt.Errorf("normalized stock clip %s is still not assembly-ready: %s", filepath.Base(clipPath), strings.Join(deficiencies, "; "))
	}
	if err := os.Rename(repairedPath, clipPath); err != nil {
		_ = os.Remove(repairedPath)
		return facts, fmt.Errorf("replace stock clip %s after normalize: %w", filepath.Base(clipPath), err)
	}
	return normalized, nil
}
