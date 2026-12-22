package finalization

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/checksum"
)

// Typed delivery failures replace Python `assert`, which disappears under
// `python -O` (VS-22).
var (
	ErrAssetSHAMismatch       = errors.New("ASSET_SHA_MISMATCH")
	ErrAudioSilenceExceeded   = errors.New("AUDIO_SILENCE_EXCEEDED")
	ErrAVDurationDelta        = errors.New("AV_DURATION_DELTA_EXCEEDED")
	ErrFinalVideoHashMismatch = errors.New("FINAL_VIDEO_HASH_MISMATCH")
	ErrAssetIndexAmbiguous    = errors.New("ASSET_INDEX_AMBIGUOUS")
)

// Hashes holds the result of ONE streaming pass over a file.
type Hashes struct {
	SHA256 string
	MD5    string
	Bytes  int64
}

// HashOnce reads r exactly once and computes SHA256 (identity) and MD5
// (compatibility) together. Callers must not re-read the file for a second
// digest: every other stage consumes this result.
func HashOnce(r io.Reader) (Hashes, error) {
	sha, md := digest.NewSHA256(), checksum.NewLegacyMD5()
	writers := io.MultiWriter(sha, md)
	n, err := io.Copy(writers, r)
	if err != nil {
		return Hashes{}, err
	}
	return Hashes{SHA256: hex.EncodeToString(sha.Sum(nil)), MD5: hex.EncodeToString(md.Sum(nil)), Bytes: n}, nil
}

// VerifyBytes is the common gate for a fetched asset and for the assembled
// MP4. It returns a typed error instead of panicking.
func VerifyBytes(got Hashes, wantSHA string, wantSize int64) error {
	if wantSHA != "" && got.SHA256 != wantSHA {
		return fmt.Errorf("%w: got %s want %s", ErrAssetSHAMismatch, got.SHA256, wantSHA)
	}
	if wantSize > 0 && got.Bytes != wantSize {
		return fmt.Errorf("%w: got %d bytes want %d", ErrAssetSHAMismatch, got.Bytes, wantSize)
	}
	return nil
}

// AudioQualityGates are the acceptance thresholds already measured in the
// delivered videos (delta 0..0.67 ms, silence 0 s). They are applied, not just
// logged.
type AudioQualityGates struct {
	MaxDeltaMS    float64
	MaxSilenceSec float64
}

func (g AudioQualityGates) Validate(deltaMS, silenceSec float64) error {
	if deltaMS > g.MaxDeltaMS {
		return fmt.Errorf("%w: %.2fms > %.2fms", ErrAVDurationDelta, deltaMS, g.MaxDeltaMS)
	}
	if silenceSec > g.MaxSilenceSec {
		return fmt.Errorf("%w: %.2fs > %.2fs", ErrAudioSilenceExceeded, silenceSec, g.MaxSilenceSec)
	}
	return nil
}
