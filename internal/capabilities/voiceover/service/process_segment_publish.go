// Package voiceover — Stage 3 publish extraction (PR-VO-USECASE-PROCESS-DRY
// decomposition, per YouTube DoD wave process_segment.go split precedent).
//
// publishStage owns the metadata-building + idempotency-key derivation +
// VoiceoverPublisher.Publish call. The orchestrator's Execute method
// delegates Stage 3 here and uses the returned publishStageResult to
// populate Stage 4's FinalizeCommand.
//
// godlike/06 SSOT: publishStageResult is the SINGLE canonical shape
// carrying Stage 3 output to Stage 4 input. Unexported (package-internal).
package voiceover

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
	"go.uber.org/zap"
)

// publishStageResult carries Stage 3 output to Stage 4 input.
type publishStageResult struct {
	MetaJSON []byte
	IdemKey  string
}

// publishStage executes Stage 3: metadata building + idempotency key
// derivation + VoiceoverPublisher.Publish (Drive upload).
//
// Returns publishStageResult carrying MetaJSON + IdemKey for Stage 4's
// FinalizeCommand. Metadata serialization failures are typed permanent
// errors and stop the pipeline before Drive publish; publisher failures
// retain their upload-stage classification.
func (u *ProcessSegmentUseCase) publishStage(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
	tts *TTSOutput,
	post *AudioPostOutput,
	log *zap.Logger,
) (*publishStageResult, error) {
	metaBuf, err := u.buildPublishMetadata(ctx, cmd, out)
	if err != nil {
		return nil, err
	}

	idemKey := u.voiceoverIdempotencyKey(cmd)

	// Delivery upload ONLY when a Publisher is wired. The video pipeline is
	// local-only (waste-cut 2026-10-24): per-scene audio + timing are
	// certified LOCAL artifacts (intermediates of the video composition),
	// never delivery products — so there is nothing to upload here.
	uploadPath := out.CleanedPath
	if uploadPath == "" {
		uploadPath = out.LocalPath
	}
	fileID, err := u.publishAudio(ctx, cmd, out, uploadPath, idemKey, log)
	if err != nil {
		return nil, err
	}

	// Timing bundle: publish timing.json + optional SRT/VTT projections
	// STRICTLY AFTER the audio upload. required failures fail the segment
	// with a typed PipelineError; best-effort failures degrade the timing
	// status while the audio stays completed; disabled preserves the
	// legacy behavior (no timing work at all).
	timingRes, err := u.publishTimingBundle(ctx, cmd, out, tts, post, uploadPath, log)
	if err != nil {
		return nil, err
	}
	out.Timing = timingRes
	injectTimingMetadata(metaBuf, timingRes)

	if fileID != "" {
		metaBuf["drive_file_id"] = fileID
		metaBuf["drive_link"] = out.DriveLink
	}

	metaJSON, err := marshalVoiceoverMetadata(metaBuf)
	if err != nil {
		return nil, err
	}

	return &publishStageResult{MetaJSON: metaJSON, IdemKey: idemKey}, nil
}

// buildPublishMetadata builds the metadata envelope for the voiceover row,
// merges the caller's metadata overlay, validates serializability BEFORE any
// external side effect, and applies best-effort semantic enrichment.
func (u *ProcessSegmentUseCase) buildPublishMetadata(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
) (map[string]any, error) {
	metaBuf := map[string]any{
		"text_hash":    cmd.TextHash,
		"text_preview": textutil.Truncate(cmd.Text, 100),
		"language":     cmd.Language,
		"voice":        out.Voice,
		"strategy":     cmd.Strategy,
		"cleaned_path": out.CleanedPath,
	}
	if cmd.Dest != nil && !cmd.Dest.StyleGroup.IsEmpty() {
		metaBuf["style_group"] = cmd.Dest.StyleGroup
	}
	// Persist the silence-cleanup summary alongside the voiceover row so
	// the cleaned-duration proof survives beyond the in-memory result.
	if out.SilenceCleanup != nil {
		metaBuf["silence_cleanup"] = out.SilenceCleanup
	}
	mergeUserMetadata(metaBuf, cmd.Dest, cmd.Metadata, u.deps.Logger)
	// Validate caller metadata before any external side effect. The final
	// envelope is marshalled again after publish-time fields are added,
	// but unsupported values must fail at the metadata stage, before Drive.
	if _, err := marshalVoiceoverMetadata(metaBuf); err != nil {
		return nil, err
	}

	// Semantic enrichment belongs to the canonical pipeline, immediately
	// before publish, so both batch and per-item callers persist the same
	// metadata without maintaining a second tagging path. Tagging is
	// intentionally best-effort to preserve the legacy batch contract:
	// a tagger outage must not turn valid synthesized audio into a failed
	// voiceover, but it is always visible in the structured logs.
	if u.deps.Enrichment.SemanticTagger != nil {
		semantic, err := u.deps.Enrichment.SemanticTagger(ctx, cmd.Text, "", "voiceover", "voiceover")
		if err != nil {
			u.deps.Logger.Warn("voiceover: semantic tagger failed; continuing without semantic enrichment", zap.Error(err))
		} else if semantic != nil {
			metaBuf["search_text"] = semantic.SearchText
			metaBuf["semantic_tags"] = semantic.Tags
			metaBuf["semantic_subjects"] = semantic.Subjects
			metaBuf["semantic_mood"] = semantic.Mood
			out.SearchText = semantic.SearchText
		}
	}
	return metaBuf, nil
}

// voiceoverIdempotencyKey derives the deterministic audio idempotency key.
// Empty JobID preserves the legacy "no key" behavior (the gate is skipped).
func (u *ProcessSegmentUseCase) voiceoverIdempotencyKey(cmd *ProcessSegmentCommand) string {
	if cmd.JobID == "" {
		return ""
	}
	return BuildVoiceoverIdempotencyKey(
		cmd.JobID,
		cmd.Language,
		cmd.TextHash,
		idempotencyPolicyFingerprint(u.deps.TTSProvider, cmd.Language, cmd.Timing, cmd.RemoveSilence, voiceoverPostPolicy(cmd.Voice, cmd.TTSRate, cmd.TTSPitch, cmd.SilencePolicy)),
	)
}

// publishAudio uploads the final audio when a Publisher is wired and stamps
// the verified file ID + canonical links on the result. Local-only
// compositions skip the upload and return an empty file ID.
func (u *ProcessSegmentUseCase) publishAudio(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
	uploadPath, idemKey string,
	log *zap.Logger,
) (string, error) {
	emitPublish := stageLog(log, cmd.RequestID, cmd.ID, cmd.Project, "publish", string(cmd.Language))
	if u.deps.Publisher == nil {
		emitPublish("skipped_local_only")
		return "", nil
	}
	fileID, err := u.deps.Publisher.Publish(ctx, VoiceoverPublishCommand{
		ID:             cmd.ID,
		LocalPath:      uploadPath,
		Filename:       cmd.Filename,
		FolderID:       cmd.Dest.FolderID,
		Project:        cmd.Project,
		Language:       string(cmd.Language),
		IdempotencyKey: idemKey,
	})
	if err != nil {
		emitPublish("failed")
		return "", err
	}
	emitPublish("completed")
	out.DriveFileID = fileID
	out.DriveLink = CanonicalDriveWebURL(fileID)
	out.DownloadLink = CanonicalDriveDownloadURL(fileID)
	return fileID, nil
}

// injectTimingMetadata copies the timing summary into the voiceover metadata
// envelope. Links are recorded only when the projection was delivered; local
// paths ALWAYS record where the certified SSOT lives so the cross-run cache
// can rehydrate word timing without any network.
func injectTimingMetadata(metaBuf map[string]any, res *VoiceoverTimingResult) {
	if res == nil {
		return
	}
	if res.JSONLink != "" {
		metaBuf["timing_json_link"] = res.JSONLink
	}
	if res.SRTLink != "" {
		metaBuf["timing_srt_link"] = res.SRTLink
	}
	if res.VTTLink != "" {
		metaBuf["timing_vtt_link"] = res.VTTLink
	}
	if res.JSONPath != "" {
		metaBuf["timing_json_path"] = res.JSONPath
	}
	if res.SRTPath != "" {
		metaBuf["timing_srt_path"] = res.SRTPath
	}
	if res.VTTPath != "" {
		metaBuf["timing_vtt_path"] = res.VTTPath
	}
	if res.AudioSHA256 != "" {
		metaBuf["audio_sha256"] = res.AudioSHA256
	}
	metaBuf["timing_boundary_mode"] = res.BoundaryMode
	metaBuf["timing_word_count"] = res.WordCount
	metaBuf["timing_duration_us"] = res.DurationUS
	metaBuf["timing_status"] = res.Status
}

// marshalVoiceoverMetadata serializes the envelope and maps any failure to
// the typed permanent metadata error, so both the pre-publish validation and
// the final serialization keep identical failure semantics.
func marshalVoiceoverMetadata(metaBuf map[string]any) ([]byte, error) {
	metaJSON, err := json.Marshal(metaBuf)
	if err != nil {
		return nil, newPipelineErrorCode(
			StageMetadata,
			false,
			FailureMetadataSerialization,
			fmt.Errorf("voiceover metadata serialization: %w", err),
		)
	}
	return metaJSON, nil
}

// publishTimingBundle builds the canonical timing bundle (timing.json SSOT
// + optional SRT/VTT projections), ALWAYS persisting the certified local
// copy next to the audio, and publishing remote copies ONLY when a
// Publisher is wired (delivery surfaces). The video pipeline is local-only.
// It runs after the optional upload, applying the
// required/best-effort/disabled policy:
//
//	disabled    → no timing work; returns (nil, nil) — legacy behavior.
//	required    → ANY timing failure fails the segment with a typed
//	              PipelineError (never a fake success).
//	best_effort → timing failures degrade to TimingStatusUnavailable or
//	              TimingStatusFailed while the audio stays completed.
//
// The artifact binds to the FINAL audio (uploadPath — the exact bytes
// uploaded to Drive) via SHA-256 so downstream consumers can prove
// "this timing belongs to THIS mp3". All links come from the real
// Publisher file IDs — never hand-built.
func (u *ProcessSegmentUseCase) publishTimingBundle(
	ctx context.Context,
	cmd *ProcessSegmentCommand,
	out *VoiceoverItemResult,
	tts *TTSOutput,
	post *AudioPostOutput,
	uploadPath string,
	log *zap.Logger,
) (*VoiceoverTimingResult, error) {
	policy := timingPolicyFor(cmd)
	if err := policy.Validate(); err != nil {
		return nil, newPipelineErrorCode(StageTiming, false, FailureTimingBuild,
			fmt.Errorf("voiceover timing policy: %w", err))
	}
	if policy.Mode == audio.TimingDisabled {
		return nil, nil
	}

	emitTiming := stageLog(log, cmd.RequestID, cmd.ID, cmd.Project, "timing", string(cmd.Language))

	// Raw provider boundaries describe the PRE-clean timeline. With an edit
	// map + final duration from the post-processor the boundaries are remapped
	// onto the cleaned timeline; without them accurate timestamps are
	// impossible, so required fails closed and best-effort degrades explicitly
	// (never fabricate timestamps). An empty edit map is the identity
	// transform: the final duration alone still binds the artifact to the
	// post-processed audio.
	if blocked := timingInputBlocker(tts, post, cmd.RemoveSilence); blocked != nil {
		if policy.Mode == audio.TimingRequired {
			emitTiming("failed")
			timingEvent(log, "voiceover.timing.failed", cmd, tts.Provider, tts.BoundaryMode, len(tts.WordBoundaries), tts.Duration.Microseconds())
			return nil, newPipelineErrorCode(StageTiming, false, blocked.code, fmt.Errorf("%s", blocked.message))
		}
		emitTiming("unavailable")
		return &VoiceoverTimingResult{Status: TimingStatusUnavailable}, nil
	}

	// Build the canonical artifact bound to the FINAL audio bytes.
	timeline, err := buildTimingWordTimeline(tts, post, cmd.RemoveSilence)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, fmt.Errorf("remap speech timing after silence removal: %w", err))
	}
	if timeline.DroppedWords > 0 {
		log.Warn("dropping TTS timing words beyond encoded audio duration",
			zap.String("voiceover_id", cmd.ID),
			zap.Int("dropped_words", timeline.DroppedWords),
			zap.Int64("audio_duration_us", timeline.DurationUS),
		)
	}
	if timeline.ClampedOverrunUS > 0 {
		log.Warn("clamping small TTS final-word timing overrun to encoded audio duration",
			zap.String("voiceover_id", cmd.ID),
			zap.Int64("overrun_us", timeline.ClampedOverrunUS),
			zap.Int64("audio_duration_us", timeline.DurationUS),
		)
	}
	artifact, err := buildVoiceoverTimingArtifact(cmd, out, tts, uploadPath, timeline)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, err)
	}

	// Raw provider boundaries are now normalized into the canonical SSOT
	// artifact. Emit the summary event (never the per-word array).
	timingEvent(log, "voiceover.timing.normalized", cmd, artifact.Provider, artifact.BoundaryMode, len(artifact.Words), artifact.DurationUS)

	artifactJSON, err := json.Marshal(artifact)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, fmt.Errorf("marshal timing artifact: %w", err))
	}

	projections, err := renderTimingProjections(artifact, artifactJSON, policy)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, err)
	}

	base := timingBaseName(cmd.Filename)
	local, err := persistTimingProjections(cmd.Dest.FolderPath, base, artifactJSON, projections)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, err)
	}

	// ── Remote delivery ONLY when a Publisher is wired ────────────
	// The video pipeline wires no publisher: local artifacts are the
	// product and there is nothing to upload (waste-cut 2026-10-24).
	// Delivery surfaces publish the SAME local files just persisted —
	// one write per artifact, no staging copies.
	links, err := u.publishTimingProjections(ctx, cmd, base, local)
	if err != nil {
		return u.timingPublishFailure(cmd, log, policy, err)
	}

	res := &VoiceoverTimingResult{
		Status:   TimingStatusCompleted,
		JSONPath: local.JSONPath,
		SRTPath:  local.SRTPath,
		VTTPath:  local.VTTPath,
		JSONLink: links.JSON,
		SRTLink:  links.SRT,
		VTTLink:  links.VTT,
	}

	res.BoundaryMode = string(artifact.BoundaryMode)
	res.WordCount = len(artifact.Words)
	res.DurationUS = artifact.DurationUS
	res.TextSHA256 = artifact.TextSHA256
	res.AudioSHA256 = artifact.AudioSHA256
	// Carry the full canonical artifact in-memory (json:"-") so consumers
	// that need the word-level timing receive the SSOT verbatim. The wire
	// result keeps only the summary fields above.
	res.Artifact = artifact

	moments, err := u.projectTimingMoments(ctx, cmd, artifact)
	if err != nil {
		return u.timingBuildFailure(cmd, log, policy, err)
	}
	res.Moments = moments

	timingEvent(log, "voiceover.timing.published", cmd, artifact.Provider, artifact.BoundaryMode, res.WordCount, res.DurationUS)

	emitTiming("completed")
	return res, nil
}
