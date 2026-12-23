package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// certifyCanonicalPublish is the extraction endpoint's publication gate: the
// bytes Step 8 uploads and Step 9 commits must satisfy the canonical
// VELOX_ASSEMBLY_READY_V1 profile.
//
// CutModeCopy can legitimately preserve a certified source stream, but only a
// probe of the PRODUCED artifact proves it opens on the canonical keyframe/GOP
// grid with a zero PTS origin. Anything else is repaired in place with
// NormalizeVerified before the upload, and the size/hash are measured again so
// the row and the deferred delivery intent describe the bytes that are
// actually published.
//
// When the toolchain is not configured (empty FFmpegPath: fixtures and unit
// compositions) the gate is skipped, matching the pre-existing
// measureAssemblyFacts contract. Production always sets FFmpegPath, which
// defaults to "ffmpeg".
func (u *ProcessYouTubeSegmentUseCase) certifyCanonicalPublish(
	ctx context.Context,
	out *youtubetypes.ProcessSegmentResult,
	clipID, localPath, fileHash string,
) (string, string, error) {
	path, hash, _, err := u.certifyCanonicalPublishWithFacts(ctx, out, clipID, localPath, fileHash)
	return path, hash, err
}

// certifyCanonicalPublishWithFacts is the TP-15 variant that also returns the
// measured VideoFacts of the certified bytes. Callers thread them into Step 9
// so the clip is not decoded a second time by measureAssemblyFacts.
func (u *ProcessYouTubeSegmentUseCase) certifyCanonicalPublishWithFacts(
	ctx context.Context,
	out *youtubetypes.ProcessSegmentResult,
	clipID, localPath, fileHash string,
) (string, string, assemblyready.VideoFacts, error) {
	if u == nil || strings.TrimSpace(u.media.FFmpegPath) == "" {
		return localPath, fileHash, assemblyready.VideoFacts{}, nil
	}

	ffprobePath := assemblyready.FFprobePath(u.media.FFmpegPath)
	facts, repaired, err := assemblyready.CertifyClip(ctx, u.media.FFmpegPath, ffprobePath, localPath)
	if err != nil {
		typed := NewExtractionError(FailureCodeInvalidLocalArtifact, false,
			fmt.Sprintf("canonical publish gate for %s: %v", clipID, err), err)
		return "", "", assemblyready.VideoFacts{}, u.fail(out, typed)
	}
	if !repaired {
		return localPath, fileHash, facts, nil
	}

	info, statErr := os.Stat(localPath)
	if statErr != nil || info.Size() == 0 {
		typed := NewExtractionError(FailureCodeInvalidLocalArtifact, false,
			fmt.Sprintf("canonical publish gate: certified clip %q missing or zero-size (stat_err=%v)", localPath, statErr),
			statErr)
		return "", "", assemblyready.VideoFacts{}, u.fail(out, typed)
	}
	hash, hashErr := u.core.Hash.SHA256File(localPath)
	if hashErr != nil || hash == "" {
		typed := NewExtractionError(FailureCodeHashFailed, false,
			fmt.Sprintf("canonical publish gate: hash.SHA256File failed for %q (err=%v)", localPath, hashErr),
			hashErr)
		return "", "", assemblyready.VideoFacts{}, u.fail(out, typed)
	}

	out.Item.LocalPath = localPath
	out.Item.Filename = filepath.Base(localPath)
	out.Item.SizeBytes = info.Size()
	out.Item.ContentSHA256 = hash
	out.ContentSHA256 = hash
	u.core.Log.Info("youtube clip normalized to the canonical profile before publication",
		zap.String("clip_id", clipID),
		zap.String("local_path", localPath),
		zap.Int64("size_bytes", info.Size()))
	return localPath, hash, facts, nil
}
