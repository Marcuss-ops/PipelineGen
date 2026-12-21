// Package usecase — process_segment_step8_upload.go (GOP-06, November 2026).
//
// Step 8 owner: the concurrent subtitle-sidecar + video Drive uploads.
//
// The two uploads have NO data dependency, so they run concurrently under
// errgroup. Drive uploads stay bounded by the fan-out concurrency (one slot
// per segment). This helper NEVER mutates `out` and NEVER calls u.fail: it
// returns the two results, and the caller invokes u.fail exactly once on the
// caller goroutine after Wait.
package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
)

// uploadSegmentArtifacts uploads the subtitle sidecar (when a bundle and a
// destination exist) and the video concurrently. The subtitle destination is
// already the final upload target: the extraction orchestrator resolved the
// per-video subfolder once before fan-out, so no per-segment GetOrCreateFolder
// happens here.
func (u *ProcessYouTubeSegmentUseCase) uploadSegmentArtifacts(
	ctx context.Context,
	cmd youtubetypes.ProcessSegmentCommand,
	out *youtubetypes.ProcessSegmentResult,
	bundle *detail.ResolvedTextBundle,
	txtPath, localPath string,
) (subtitleUploadErr error, videoUploadRes *youtubeports.UploadResultDTO, videoUploadErr error) {
	uploadStarted := time.Now()
	uploadGroup, uploadCtx := errgroup.WithContext(ctx)

	if bundle != nil && !bundle.IsEmpty() && cmd.SubtitleFolderID != "" {
		subtitleFolderID := cmd.SubtitleFolderID
		subtitleName := filepath.Base(txtPath)
		uploadGroup.Go(func() error {
			_, _, err := u.media.DriveFolderMgr.UploadFileIfChanged(
				uploadCtx, txtPath, subtitleFolderID, subtitleName,
				deriveNormalizedGroup(cmd), cmd.VideoID,
			)
			subtitleUploadErr = err
			return nil
		})
	}

	if u.media.DriveFolderMgr != nil && cmd.DriveFolderID != "" && localPath != "" {
		uploadGroup.Go(func() error {
			res, _, err := u.media.DriveFolderMgr.UploadFileIfChanged(
				uploadCtx, localPath, cmd.DriveFolderID, out.Item.Filename,
				deriveNormalizedGroup(cmd), cmd.VideoID,
			)
			videoUploadRes, videoUploadErr = res, err
			return nil
		})
	}
	_ = uploadGroup.Wait()

	uploadStageErr := subtitleUploadErr
	if uploadStageErr == nil {
		uploadStageErr = videoUploadErr
	}
	kernobs.RecordStage(ctx, kernobs.StageInfo{
		Stage:          kernobs.StageYouTubeUpload,
		ItemsInput:     1,
		ItemsCompleted: completedCount(uploadStageErr == nil),
	}, uploadStarted, time.Now(), uploadStageErr)

	return subtitleUploadErr, videoUploadRes, videoUploadErr
}

// deferDriveDeliveryEnabled reports whether this use case commits a durable
// delivery intent instead of uploading before the commit.
func (u *ProcessYouTubeSegmentUseCase) deferDriveDeliveryEnabled() bool {
	return u != nil && u.media.DeferDriveDelivery
}

// buildClipDriveDeliveryIntent assembles the durable deferred delivery intent
// for one segment (the deferred counterpart of uploadSegmentArtifacts).
//
// It verifies the exact bytes it hands over and serializes them for the
// outbox; it NEVER performs a Drive call. A file that vanished or changed
// between the Step 5 stat and this point is a terminal error, because the
// intent declares the SHA-256 and size the committed row carries — publishing
// different bytes hours later under that identity is the defect this guard
// exists to prevent.
//
// Returns "" when the segment has no Drive destination (no folder manager or
// no resolved folder): the historical path also skipped the upload then, and
// the clip commits with no Drive identity.
func (u *ProcessYouTubeSegmentUseCase) buildClipDriveDeliveryIntent(
	ctx context.Context,
	cmd youtubetypes.ProcessSegmentCommand,
	out *youtubetypes.ProcessSegmentResult,
	bundle *detail.ResolvedTextBundle,
	txtPath, localPath, fileHash, clipID string,
) (string, error) {
	if u.media.DriveFolderMgr == nil || cmd.DriveFolderID == "" || localPath == "" {
		return "", nil
	}
	info, statErr := os.Stat(localPath)
	if statErr != nil {
		return "", fmt.Errorf("clip bytes unavailable: %w", statErr)
	}
	if out.Item.SizeBytes > 0 && info.Size() != out.Item.SizeBytes {
		return "", fmt.Errorf("clip size changed before commit: on disk %d, measured %d", info.Size(), out.Item.SizeBytes)
	}

	req := youtubetypes.ClipDriveDeliveryRequest{
		SchemaVersion: youtubetypes.ClipDriveDeliverySchemaV1,
		ClipID:        clipID,
		Bytes: youtubetypes.ClipDriveDeliveryBytes{
			SHA256:    fileHash,
			SizeBytes: info.Size(),
		},
		Source:   youtubetypes.ClipDriveDeliverySource{LocalPath: localPath},
		Filename: out.Item.Filename,
		FolderID: cmd.DriveFolderID,
		Group:    deriveNormalizedGroup(cmd),
		Subject:  cmd.VideoID,
	}
	// RJ-02: a forced replace must overwrite the PREVIOUS Drive object, not
	// create a second one under the new topic slug. This is an identity read
	// ONLY — step2's cache bypass still guarantees a full re-cut. A cache
	// failure cannot block the commit: the worst case is the legacy behaviour
	// (new Drive file), never a failed segment.
	if u.core.Cache != nil && cmd.Strategy == youtubetypes.StrategyReplace {
		existing, exists, cacheErr := u.core.Cache.GetExisting(ctx, clipID)
		switch {
		case cacheErr != nil:
			if u.core.Log != nil {
				u.core.Log.Warn("replace: previous Drive identity lookup failed; delivery will create a new file",
					zap.String("clip_id", clipID), zap.Error(cacheErr))
			}
		case exists && existing != nil:
			req.PreviousDriveFileID = existing.DriveFileID
		}
	}
	// The sidecar is the .txt transcript the commit also references. It is
	// optional exactly like in the synchronous path: no bundle or no subtitle
	// destination means there is nothing to publish.
	if bundle != nil && !bundle.IsEmpty() && cmd.SubtitleFolderID != "" {
		if _, sidecarErr := os.Stat(txtPath); sidecarErr != nil {
			return "", fmt.Errorf("transcript sidecar unavailable: %w", sidecarErr)
		}
		req.Subtitle = &youtubetypes.ClipDriveDeliverySidecar{
			LocalPath: txtPath,
			Filename:  filepath.Base(txtPath),
			FolderID:  cmd.SubtitleFolderID,
			Group:     deriveNormalizedGroup(cmd),
			Subject:   cmd.VideoID,
		}
	}
	if err := req.Validate(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("encode delivery intent: %w", err)
	}
	u.core.Log.Info("clip Drive delivery deferred to outbox (upload off the critical path)",
		zap.String("clip_id", clipID),
		zap.String("folder_id", cmd.DriveFolderID),
		zap.Int64("size_bytes", req.Bytes.SizeBytes),
		zap.Bool("has_sidecar", req.Subtitle != nil))
	return string(payload), nil
}

// logDroppedBundle surfaces that an acquired transcript was discarded
// because the upstream Drive upload failed (it will be re-acquired on retry).
func (u *ProcessYouTubeSegmentUseCase) logDroppedBundle(clipID string, bundle *detail.ResolvedTextBundle, err error) {
	if bundle == nil || bundle.IsEmpty() {
		return
	}
	u.core.Log.Warn("text bundle dropped due to upstream Drive upload failure; transcript will be re-acquired on the next retry — no atomic super-tx executed",
		zap.String("clip_id", clipID),
		zap.String("bundle_language", bundle.LanguageCode),
		zap.Int("bundle_cues", len(bundle.Cues)),
		zap.Error(err))
}

// logVideoUploadFailure classifies the video upload error for operators.
func (u *ProcessYouTubeSegmentUseCase) logVideoUploadFailure(clipID string, err error) {
	if IsTransientExtractionError(err) {
		u.core.Log.Warn("drive upload transient failure (will be classified retryable by parent)",
			zap.String("clip_id", clipID), zap.Error(err))
		return
	}
	u.core.Log.Error("drive upload terminal failure (will be classified terminal by parent)",
		zap.String("clip_id", clipID), zap.Error(err))
}
