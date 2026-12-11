package texttracks

// subtitle_identity.go — the ONE identity of a compiled ASS artifact.
//
// Four cache layers live around subtitles (the durable artifact registry, the
// in-process LRU, the run's subtitles.ass and subtitle-cache/<key>.ass). They
// used to derive their keys independently, so the registry fast path could
// serve an ASS whose cues had been corrected upstream. Every layer now derives
// its key from ComputeSubtitleArtifactIdentity, and the registry row can only
// be reused when its CuesHash matches the cues being compiled.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ASSCompilerVersion is part of the artifact identity: a compiler change that
// can alter the bytes must invalidate every cache layer, including the durable
// registry, without a migration.
const ASSCompilerVersion = "ass-compiler-v2"

// maxASSArtifactBytes bounds the single-read helper. An ASS document is a few
// kilobytes; a larger file is not an artifact this compiler produced.
const maxASSArtifactBytes = 16 << 20

// SubtitleCanvas is the ASS PlayResX/PlayResY pair. It changes wrapping and
// positioning, so it belongs in the artifact key.
type SubtitleCanvas struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// DefaultSubtitleCanvas is the canvas used when the caller does not declare
// one. It matches the historical 1920×1080 ASS header.
func DefaultSubtitleCanvas() SubtitleCanvas {
	return SubtitleCanvas{Width: 1920, Height: 1080}
}

// SubtitleArtifactIdentity is the complete cache identity of one ASS document.
// CuesHash is stored on the durable row; ArtifactKey is the key of the RAM LRU
// and of the on-disk subtitle cache.
type SubtitleArtifactIdentity struct {
	Language        string                  `json:"language"`
	StyleID         string                  `json:"style_id"`
	StyleDigest     string                  `json:"style_digest,omitempty"`
	Preset          scriptpkg.ASSFontPreset `json:"preset"`
	Canvas          SubtitleCanvas          `json:"canvas"`
	CompilerVersion string                  `json:"compiler_version"`
	WrapChars       int                     `json:"wrap_chars"`
	CuesHash        string                  `json:"cues_hash"`
	ArtifactKey     string                  `json:"artifact_key"`
}

// ComputeSubtitleArtifactIdentity is the single owner of the normalized cue
// digest and of the cache key. Cues must already be normalized by the caller:
// the compiler and the materializer own different cue timelines (clip window
// vs full track), and hashing the same normalized input is what lets them
// agree when — and only when — they describe the same bytes.
//
// The CuesHash framing is json.Marshal of the canonical cue structs, which is
// the framing the durable materializer has always written: existing rows stay
// comparable instead of all missing once.
func ComputeSubtitleArtifactIdentity(
	language string,
	styleID string,
	cues []detail.TimedCue,
	canvas SubtitleCanvas,
	style *scriptpkg.VideoVisualStyleSpec,
) SubtitleArtifactIdentity {
	if canvas.Width <= 0 || canvas.Height <= 0 {
		canvas = DefaultSubtitleCanvas()
	}
	language = strings.ToLower(strings.TrimSpace(language))
	styleID = strings.TrimSpace(styleID)

	cuesJSON, err := json.Marshal(cues)
	if err != nil {
		// detail.TimedCue is a flat struct of primitives; marshal cannot fail.
		cuesJSON = []byte("[]")
	}
	identity := SubtitleArtifactIdentity{
		Language:        language,
		StyleID:         styleID,
		Preset:          scriptpkg.ASSFontPresetFor(styleID),
		Canvas:          canvas,
		CompilerVersion: ASSCompilerVersion,
		WrapChars:       assWrapChars,
		CuesHash:        digest.SHA256Bytes(cuesJSON),
	}
	if style != nil {
		if raw, marshalErr := json.Marshal(style); marshalErr == nil {
			identity.StyleDigest = digest.SHA256Bytes(raw)
		} else {
			identity.StyleDigest = "invalid"
		}
	}
	keyJSON, err := json.Marshal(identity)
	if err != nil {
		// Identity fields are primitives and strings; marshal cannot fail.
		keyJSON = []byte(fmt.Sprintf("%s|%s|%s", identity.Language, identity.StyleID, identity.CuesHash))
	}
	identity.ArtifactKey = digest.SHA256Bytes(keyJSON)
	return identity
}

// ReadValidateAndHashASS reads the file ONCE, validates the same bytes and
// computes the SHA-256 of the same bytes. It removes the double disk read and
// the TOCTOU window between ValidateASSFile and digest.SHA256File.
func ReadValidateAndHashASS(path string, clipDurationMS int64) ([]byte, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%s: not a regular file", path)
	}
	if info.Size() > maxASSArtifactBytes {
		return nil, "", fmt.Errorf("%s: ASS artifact is %d bytes, above the %d-byte limit", path, info.Size(), maxASSArtifactBytes)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	if err := ValidateASSContent(content, clipDurationMS); err != nil {
		return nil, "", fmt.Errorf("%s: %w", path, err)
	}
	return content, digest.SHA256Bytes(content), nil
}
