package core

import (
	"context"
	"os"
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

func (c assemblyReadyClipCertifier) CertifyClip(ctx context.Context, clipPath string) (assemblyready.VideoFacts, error) {
	// The repair-in-place recipe is owned by assemblyready (CertifyClip), the
	// same primitive the YouTube extraction publish gate calls: one definition
	// of "probe, NormalizeVerified, prove" for every publisher.
	facts, _, err := assemblyready.CertifyClip(ctx, c.ffmpegPath, assemblyready.FFprobePath(c.ffmpegPath), clipPath)
	if err != nil {
		return assemblyready.VideoFacts{}, err
	}
	return facts, nil
}
