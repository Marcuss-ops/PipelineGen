package rustexec

// Post-cut certification of stock clips (ticket belen-stefano-postmortem/01).
//
// cut_batch returns a SHA and the avcC identity, but it does not prove where
// the first packet's PTS starts. Clips that started at +0.021 s entered the
// pool, passed preflight, and were refused by the Master only after the whole
// render (SOURCE_CERTIFICATION_INCOMPATIBLE). The bytes are already encoded,
// so the cheapest correct repair is a probe; only a non-zero/unknown origin
// pays a canonical re-encode, and the clip is never published when the repair
// cannot prove the contract.

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// stockClipCertifier is the seam between the Rust cut and the canonical
// bitstream probe. It is an interface so a unit test can certify a fixture
// without ffmpeg and so a construction path that has no tool paths (tests)
// simply leaves it nil.
type stockClipCertifier interface {
	Certify(ctx context.Context, path string) (assemblyready.VideoFacts, error)
}

// stdioStockClipCertifier runs the real ffprobe/ffmpeg pair.
type stdioStockClipCertifier struct {
	ffmpegPath string
}

func (c stdioStockClipCertifier) Certify(ctx context.Context, path string) (assemblyready.VideoFacts, error) {
	ffprobePath := assemblyready.FFprobePath(c.ffmpegPath)
	facts, err := assemblyready.ProbeVideo(ctx, ffprobePath, path)
	if err != nil {
		return assemblyready.VideoFacts{}, fmt.Errorf("probe stock clip %s: %w", path, err)
	}
	if facts.FirstPacketPTSKnown && facts.FirstPacketPTSTime == 0 {
		return facts, nil
	}
	// The origin is not zero (or was never measured): re-encode through the ONE
	// canonical repair path. NormalizeVerified re-probes and deletes its output
	// if the bytes still violate the assembly contract.
	repaired := path + ".normalize.mp4"
	verified, err := assemblyready.NormalizeVerified(ctx, c.ffmpegPath, ffprobePath, path, repaired)
	if err != nil {
		return facts, fmt.Errorf("repair stock clip %s: %w", path, err)
	}
	if err := os.Rename(repaired, path); err != nil {
		_ = os.Remove(repaired)
		return facts, fmt.Errorf("install repaired stock clip %s: %w", path, err)
	}
	return verified, nil
}

// certifyStockCutItem proves the produced clip is packet-copy compatible and
// returns the identity of the bytes now on disk. A repair changes the bytes,
// so the Rust-reported SHA is no longer authoritative.
func certifyStockCutItem(ctx context.Context, certifier stockClipCertifier, path string) (int64, string, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".mp4") {
		return 0, "", fmt.Errorf("stock cut output %q is not an mp4", path)
	}
	if _, err := certifier.Certify(ctx, path); err != nil {
		return 0, "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, "", fmt.Errorf("re-read certified stock clip %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	sha, err := digest.SHA256Reader(file)
	if err != nil {
		return 0, "", fmt.Errorf("hash certified stock clip %s: %w", path, err)
	}
	info, err := file.Stat()
	if err != nil {
		return 0, "", fmt.Errorf("stat certified stock clip %s: %w", path, err)
	}
	return info.Size(), sha, nil
}
