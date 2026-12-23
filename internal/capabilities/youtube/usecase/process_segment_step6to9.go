// Package usecase — process_segment_step6to9.go: canonical owner of
// Steps 6-9 (transcript acquisition + Drive upload + canonical
// localized-clip atomic super-tx).
//
// godlike/06 SSOT (one canonical owner per fact):
//   - Step 6 transcript acquisition lives ONLY in
//     u.media.TextTrackResolver.AcquireSegmentText. NO handler may
//     re-implement priority 3-5 inline (PR-PY-CLIPS-CORRETTE-TRADOTTE
//     Fase 1.a, July 2026).
//   - Step 7 Whisper fallback lives ONLY inside AcquireSegmentText
//     (priority 5). This step does NOT call TranscribeAudio
//     directly — the central resolver owns that decision.
//   - Step 8 Drive upload lives ONLY in process_segment_step8_upload.go.
//   - Step 9 super-tx lives ONLY in process_segment_step9_text_tracks.go.
//
// GOP-06 (November 2026): this file is the orchestration only. The
// per-phase owners are process_segment_step6_text.go (acquisition + .txt
// sidecar), process_segment_step8_upload.go (concurrent Drive uploads) and
// process_segment_step9_text_tracks.go (metadata analysis + atomic commit).
// The invariants are unchanged: u.fail is called once on the caller
// goroutine after Wait, acquisition errors are non-fatal, sidecar write
// errors are fatal, and the commit is one atomic super-tx.
package usecase

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// step6to9_SubtitlesDriveWriter is the canonical owner of Steps 6-9.
//
// Mutates `out` on success: Item.DriveFileID + Item.DriveLink +
// out.DriveFileID + out.DriveLink (Step 8); IndexedRequestID
// (Step 9). On any typed-error path, `u.fail(...)` has already
// populated `out.Item.Status="failed"` + `out.Item.Error` +
// `out.Error`. The `processed_but_index_blocked` status path
// (BLOCKER #4 closure) mutates the status without returning an
// error (the clip + tracks + cues ARE safe; only the index event
// was suppressed).
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 2.b (July 2026): the legacy two-step
// pattern (Step 9 commits clip + outbox, Step 9.5 commits text tracks
// separately) is REPLACED by ONE atomic super-tx that writes media_assets +
// asset_text_tracks + asset_text_track_segments + outbox_events in the SAME
// PostgreSQL transaction.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 1.c (July 2026): the return signature
// surfaces the resolved ResolvedTextBundle to the orchestrator. Step 10's
// metadata enrichment consumes (transcript, languageCode, cues) from the
// bundle instead of re-invoking Whisper. The bundle can be nil when no track
// was acquired; Step 10's contract is fail-closed on nil bundle.
func (u *ProcessYouTubeSegmentUseCase) step6to9_SubtitlesDriveWriter(
	ctx context.Context,
	cmd youtubetypes.ProcessSegmentCommand,
	out *youtubetypes.ProcessSegmentResult,
	clipID string,
	startSec int,
	endSec int,
	localPath string,
	fileHash string,
	policyVer string,
) (*detail.ResolvedTextBundle, error) {
	return u.step6to9_SubtitlesDriveWriterWithFacts(ctx, cmd, out, clipID, startSec, endSec, localPath, fileHash, policyVer, assemblyready.VideoFacts{})
}

// step6to9_SubtitlesDriveWriterWithFacts is the TP-15 path: the certification
// facts measured by certifyCanonicalPublish are handed to Step 9 so the clip is
// never decoded a second time. A zero facts value falls back to measuring.
func (u *ProcessYouTubeSegmentUseCase) step6to9_SubtitlesDriveWriterWithFacts(
	ctx context.Context,
	cmd youtubetypes.ProcessSegmentCommand,
	out *youtubetypes.ProcessSegmentResult,
	clipID string,
	startSec int,
	endSec int,
	localPath string,
	fileHash string,
	policyVer string,
	certifyFacts assemblyready.VideoFacts,
) (*detail.ResolvedTextBundle, error) {
	// txtPath is the canonical transcript file path referenced by a
	// CROSS-PACKAGE consumer — clipindexer.lookupTranscriptPath reads
	// `local_path -> TrimSuffix(Ext) + ".txt"`. Keeping the .txt
	// side-channel alive until clipindexer migrates to a typed port
	// (godlike/06 forward-pointer: PR-CLIPINDEXER-TRANSCRIPT-TYPED-PORT).
	txtPath := sidecarPath(localPath)

	visualOnly := u.isVisualOnlyClip(cmd)
	var bundle *detail.ResolvedTextBundle
	if visualOnly {
		// A silent visual placement has no audio and no transcript consumer.
		// Skipping the chain avoids a Whisper run (and the synchronous Ollama
		// analysis below) whose output nothing downstream can use.
		u.core.Log.Debug("visual-only clip: skipping transcript acquisition",
			zap.String("clip_id", clipID))
	} else {
		var err error
		bundle, err = u.acquireSegmentText(ctx, cmd, clipID, startSec, endSec, localPath, txtPath)
		if err != nil {
			return nil, u.transcriptSidecarFailure(out, txtPath, err)
		}
	}

	// A configured subtitle root is an explicit persistence contract.
	if bundle != nil && !bundle.IsEmpty() && cmd.SubtitleFolderID != "" && u.media.DriveFolderMgr == nil {
		return nil, u.subtitleDestinationMissing(out)
	}

	// Step 8 — subtitle sidecar + video delivered to Drive.
	//
	// Sync mode (default): the uploads happen here, before the commit, and a
	// Drive failure fails the segment with a typed retryable error.
	// Deferred mode: no Drive call happens on this path at all. The intent is
	// serialized now (bytes verified) and committed with the clip, so the
	// extraction job never pays the create+upload+verify round-trips.
	var driveDeliveryJSON string
	if u.deferDriveDeliveryEnabled() {
		intent, intentErr := u.buildClipDriveDeliveryIntent(ctx, cmd, out, bundle, txtPath, localPath, fileHash, clipID)
		if intentErr != nil {
			return nil, u.fail(out, NewExtractionError(
				FailureCodeDriveUploadFailed, false,
				fmt.Sprintf("deferred drive delivery intent: %v", intentErr), intentErr))
		}
		driveDeliveryJSON = intent
		if driveDeliveryJSON != "" {
			out.Item.DeliveryStatus = youtubetypes.DeliveryStatusPending
		}
	} else {
		subtitleUploadErr, videoUploadRes, videoUploadErr := u.uploadSegmentArtifacts(ctx, cmd, out, bundle, txtPath, localPath)
		if subtitleUploadErr != nil {
			return nil, u.uploadFailure(out, "upload subtitle sidecar", true, subtitleUploadErr)
		}
		if videoUploadErr != nil {
			return nil, u.videoUploadFailure(out, clipID, bundle, videoUploadErr)
		}
		u.applyVideoUploadResult(out, videoUploadRes)
	}

	// Step 9 — metadata analysis + localized atomic super-tx.
	sourceLanguage := ""
	if bundle != nil {
		sourceLanguage = bundle.LanguageCode
	}
	clipAsset := buildClipAsset(clipID, cmd, *out, fileHash, policyVer, sourceLanguage)
	// The row declares what the committed bytes ARE: the bitstream facts are
	// measured here, on the artifact that was just cut and uploaded, and land
	// in metadata_json in the SAME commit. A consumer then reads them instead
	// of re-probing the file (or discovering the defect after a production
	// spent voice, overlays and a render on it).
	clipAsset.VideoFacts = u.measureAssemblyFactsWithFacts(ctx, clipID, localPath, certifyFacts)
	clipAsset, metadataEnrichmentJSON, prepErr := u.prepareCommitMetadata(ctx, clipAsset, cmd, clipID, startSec, endSec, bundle)
	if prepErr != nil {
		return nil, u.fail(out, prepErr)
	}

	eventID, trackCount, handled, commitErr := u.commitLocalizedClip(ctx, cmd, out, clipID, clipAsset, bundle, metadataEnrichmentJSON, driveDeliveryJSON)
	if commitErr != nil {
		return nil, u.fail(out, commitErr)
	}
	if handled {
		return bundle, nil
	}

	u.finalizeLocalizedClip(ctx, cmd, out, bundle, clipID, eventID, trackCount, visualOnly)
	return bundle, nil
}
