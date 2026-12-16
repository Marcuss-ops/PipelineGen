package voiceover

import (
	"context"
	"encoding/json"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"go.uber.org/zap"
)

// buildCachedResult constructs a VoiceoverItemResult from a cache hit
// without running TTS, audio post-processing, Drive upload, or DB
// finalize. The result carries the cached DriveFileID, DriveLink,
// DownloadLink, LocalPath, DurationMs, and Voice from the DB row.
//
// When the metadata column carries timing links, a VoiceoverTimingResult
// is reconstructed so downstream consumers (script binding, docs render)
// receive the same shape as a cold-run result. Timing-bearing cache hits carry
// a separately downloaded and validated SpeechTimingArtifact.
func buildCachedResult(cmd *ProcessSegmentCommand, hit *VoiceoverCacheHit, timingPolicy audio.TimingRequest, log *zap.Logger) *VoiceoverItemResult {
	out := &VoiceoverItemResult{
		Language:      cmd.Language,
		Voice:         hit.Voice,
		Filename:      hit.Filename,
		ID:            hit.ID,
		Status:        StatusCompleted,
		CacheHit:      true,
		DriveFileID:   hit.DriveFileID,
		DriveLink:     hit.DriveLink,
		DownloadLink:  hit.DownloadLink,
		LocalPath:     hit.LocalPath,
		CleanedPath:   hit.CleanedPath,
		DurationMs:    hit.DurationMs,
		ContentSHA256: hit.ContentSHA256,
	}

	// Reconstruct the timing result from persisted metadata when timing was
	// requested, and attach the validated word-level artifact hydrated by the
	// cache adapter.
	if timingPolicy.Mode != audio.TimingDisabled && len(hit.MetaJSON) > 0 {
		var meta map[string]any
		if err := json.Unmarshal(hit.MetaJSON, &meta); err == nil {
			jsonLink, _ := meta["timing_json_link"].(string)
			jsonPath, _ := meta["timing_json_path"].(string)
			if jsonLink != "" || jsonPath != "" {
				timingRes := &VoiceoverTimingResult{Status: TimingStatusCompleted}
				timingRes.Artifact = hit.Artifact
				timingRes.JSONLink = jsonLink
				timingRes.JSONPath = jsonPath
				if srtLink, _ := meta["timing_srt_link"].(string); srtLink != "" {
					timingRes.SRTLink = srtLink
				}
				if srtPath, _ := meta["timing_srt_path"].(string); srtPath != "" {
					timingRes.SRTPath = srtPath
				}
				if vttLink, _ := meta["timing_vtt_link"].(string); vttLink != "" {
					timingRes.VTTLink = vttLink
				}
				if vttPath, _ := meta["timing_vtt_path"].(string); vttPath != "" {
					timingRes.VTTPath = vttPath
				}
				if boundaryMode, _ := meta["timing_boundary_mode"].(string); boundaryMode != "" {
					timingRes.BoundaryMode = boundaryMode
				}
				if wordCount, ok := meta["timing_word_count"].(float64); ok {
					timingRes.WordCount = int(wordCount)
				}
				if durationUS, ok := meta["timing_duration_us"].(float64); ok {
					timingRes.DurationUS = int64(durationUS)
				}
				if audioSHA, _ := meta["audio_sha256"].(string); audioSHA != "" {
					timingRes.AudioSHA256 = audioSHA
				}
				out.Timing = timingRes
			}
		}
	}

	setFinalStageProgress(out, string(cmd.Language), cmd.JobID)

	log.Info("voiceover cache HIT result built",
		zap.String("id", out.ID),
		zap.String("drive_file_id", out.DriveFileID),
		zap.String("language", string(cmd.Language)),
		zap.Int64("duration_ms", out.DurationMs))

	return out
}

// shouldPublishAsync reports whether Stage 3 + Stage 4 can run in the
// background. A timing request keeps the boundary synchronous because the
// script runner consumes the canonical artifact immediately;
// a local-only run has no upload to overlap. enqueueOrphanCleanup is
// defined in process_segment_orphan.go.
func shouldPublishAsync(pool AsyncPublishPool, publisher VoiceoverPublisher, policy audio.TimingRequest) bool {
	return pool != nil && publisher != nil && policy.Mode == audio.TimingDisabled
}

// startAsyncPublish marks the partial result, captures value copies and
// submits the publish+finalize worker. The caller returns immediately so
// the TTS slot is freed.
func (u *ProcessSegmentUseCase) startAsyncPublish(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
	ttsOut TTSOutput,
	post *AudioPostOutput,
	log *zap.Logger,
) {
	out.Status = StatusGenerated
	setFinalStageProgress(out, string(cmd.Language), cmd.JobID)
	observability.VoiceoverJobsTotal.WithLabelValues("generated").Inc()

	// Capture by-value copies so the returned partial result and the
	// background goroutine never share mutable state.
	capturedCmd := *cmd
	capturedOut := *out
	capturedTTS := ttsOut
	var capturedPost *AudioPostOutput
	if post != nil {
		cp := *post
		capturedPost = &cp
	}

	log.Info("voiceover: async publish submitted — TTS slot freed",
		zap.String("scene_id", cmd.ID),
		zap.String("language", string(cmd.Language)),
		zap.Int64("duration_ms", out.DurationMs))

	u.deps.Cache.AsyncPublish.Submit(ctx, func() {
		u.runAsyncPublish(ctx, &capturedCmd, &capturedOut, &capturedTTS, capturedPost, log)
	})
}

// runAsyncPublish executes Stage 3 (Drive upload + timing publish) and
// Stage 4 (SQLite finalize) in a background goroutine via the async
// publish pool. It is only called when AsyncPublish is wired.
//
// The method accepts by-pointer copies of the command, partial result,
// and TTS output — the originals are owned by the caller (which already
// returned the partial result to free the TTS slot). Errors are logged
// at Warn level; the caller cannot observe the outcome synchronously
// (by design — the TTS slot is freed before publish completes).
//
// godlike/07 honest-limitation: publish failures in the async path are
// NOT surfaced to the immediate caller. The DB row carries the failure
// in its status/error columns; the run result's per-scene Voiceover
// reference remains StatusGenerated with local paths. Downstream
// observability dashboards must read the DB to detect async failures.
func (u *ProcessSegmentUseCase) runAsyncPublish(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
	ttsOut *TTSOutput,
	post *AudioPostOutput,
	log *zap.Logger,
) {
	// Stage 3: publish (Drive upload + timing bundle).
	pub, pubErr := u.publishStage(ctx, cmd, out, ttsOut, post, log)
	if pubErr != nil {
		log.Warn("voiceover async publish failed",
			zap.String("scene_id", cmd.ID),
			zap.String("language", string(cmd.Language)),
			zap.Error(pubErr))
		observability.VoiceoverJobsTotal.WithLabelValues("failed").Inc()
		return
	}

	// Stage 4: BeginTx + Finalize + Commit.
	tx, txErr := u.deps.VoiceoverRepository.BeginTx(ctx)
	if txErr != nil {
		log.Warn("voiceover async finalize tx begin failed",
			zap.String("scene_id", cmd.ID),
			zap.String("language", string(cmd.Language)),
			zap.Error(txErr))
		observability.VoiceoverJobsTotal.WithLabelValues("failed").Inc()
		// FASE 4 orphan-cleanup: the Drive file was uploaded but
		// the DB tx couldn't start. Enqueue a cleanup event.
		if out.DriveFileID != "" && u.deps.TxOutboxEnqueuer != nil {
			u.enqueueOrphanCleanup(ctx, cmd.ID, out.DriveFileID, out.LocalPath, out.CleanedPath)
		}
		return
	}
	defer func() { _ = tx.Rollback() }()

	finalizeCmd := buildFinalizeCommand(
		cmd, out, pub,
		u.contentFingerprint(cmd.TextHash, cmd.Language, out.Voice, cmd.Dest.FolderID, cmd.Timing, cmd.RemoveSilence, voiceoverPostPolicy(out.Voice, cmd.TTSRate, cmd.TTSPitch, cmd.SilencePolicy)),
		finalDurationSeconds(*ttsOut, post),
	)

	finalizeRes, finalizeErr := u.deps.Finalizer.Finalize(ctx, tx, finalizeCmd)
	if finalizeErr != nil {
		log.Warn("voiceover async finalize failed",
			zap.String("scene_id", cmd.ID),
			zap.String("language", string(cmd.Language)),
			zap.Error(finalizeErr))
		observability.VoiceoverJobsTotal.WithLabelValues("failed").Inc()
		_ = tx.Rollback()
		if out.DriveFileID != "" && u.deps.TxOutboxEnqueuer != nil {
			u.enqueueOrphanCleanup(ctx, cmd.ID, out.DriveFileID, out.LocalPath, out.CleanedPath)
		}
		return
	}

	if finalizeRes != nil && finalizeRes.Reused {
		out.ID = finalizeRes.ID
	}

	if commitErr := tx.Commit(); commitErr != nil {
		log.Warn("voiceover async finalize commit failed",
			zap.String("scene_id", cmd.ID),
			zap.String("language", string(cmd.Language)),
			zap.Error(commitErr))
		observability.VoiceoverJobsTotal.WithLabelValues("failed").Inc()
		// FASE 4 (RA-06 §1.3): the upload already succeeded, so the failed
		// commit leaves a Drive file with no DB row. The tx-begin and
		// finalize branches both enqueue the orphan cleanup; the commit
		// branch must do the same instead of leaking the file.
		if out.DriveFileID != "" && u.deps.TxOutboxEnqueuer != nil {
			u.enqueueOrphanCleanup(ctx, cmd.ID, out.DriveFileID, out.LocalPath, out.CleanedPath)
		}
		return
	}

	log.Info("voiceover async publish+finalize completed",
		zap.String("scene_id", cmd.ID),
		zap.String("language", string(cmd.Language)),
		zap.String("drive_file_id", out.DriveFileID))
	observability.VoiceoverJobsTotal.WithLabelValues("completed").Inc()
}
