package usecase

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	textutil "github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

// ── Helpers for ProcessYouTubeSegmentUseCase ─────────────────────────
//
// Extracted from process_segment.go per AGENTS.md Pattern 5
// (PR-SEGMENT-SPLIT, July 2026).
//
// Phase 2 honor (PR-SPLIT-PROCESS-SEGMENT, July 2026): `fail` and
// `failInvalidTimestamp` now take `*out` (pointer receiver) and return
// the typed `*ExtractionError` directly. The pre-split signature was
// `(out, typed) (out, err)` (value-snapshot) which was awkward for the
// step-method pattern in files step1..step10 that all mutate `&out`
// passed by the orchestrator at process_segment.go::Execute. The
// pointer-receiver form is byte-equivalent behaviorally: the SAME
// fields are set on `out` (Item.Status="failed" + Item.Error + Error)
// — the caller just propagates the typed error directly instead of
// unpacking a 2-tuple. Unexported helpers, no external API change
// (godlike/07 minimum-blast-radius holds).
//
// Sept 2026: the typed verdict is ALSO projected onto the serialized item
// (Item.FailureCode + Item.Retryable) so the job-side classifier can read
// it instead of re-deriving it from Error text. See dto.ExtractItem.
func (u *ProcessYouTubeSegmentUseCase) fail(out *youtubetypes.ProcessSegmentResult, typed *ExtractionError) *ExtractionError {
	out.Item.Status = "failed"
	if typed != nil {
		out.Item.Error = typed.Error()
		out.Item.FailureCode = string(typed.Code)
		retryable := typed.IsRetryable()
		out.Item.Retryable = &retryable
		out.Error = typed
	}
	return typed
}

func (u *ProcessYouTubeSegmentUseCase) failInvalidTimestamp(out *youtubetypes.ProcessSegmentResult, which string, err error) *ExtractionError {
	typed := NewExtractionError(
		FailureCodeInvalidTimestamp,
		false,
		fmt.Sprintf("invalid %s timestamp: %v", which, err),
		err,
	)
	return u.fail(out, typed)
}

// buildClipAsset constructs the canonical youtubetypes.ClipAsset
// from the use case's per-segment state.
//
// godlike/06 SSOT (one canonical owner per fact): buildClipAsset lives
// ONLY in process_segment_helpers.go. Step 9 (process_segment_step6to9.go)
// calls it; no other caller may re-derive the canonical shape.
func buildClipAsset(
	clipID string,
	cmd youtubetypes.ProcessSegmentCommand,
	out youtubetypes.ProcessSegmentResult,
	fileHash string,
	policyVersion string,
	sourceLanguages ...string,
) youtubetypes.ClipAsset {
	sourceLanguage := ""
	if len(sourceLanguages) > 0 {
		sourceLanguage = sourceLanguages[0]
	}
	md := youtubetypes.CanonicalClipMetadata{
		SourceURL:        cmd.VideoURL,
		TranscriptPath:   "",
		NormalizedGroup:  deriveNormalizedGroup(cmd),
		SourceProvider:   "youtube",
		VideoID:          cmd.VideoID,
		ClipStartSec:     out.Item.StartSeconds,
		ClipEndSec:       out.Item.EndSeconds,
		ClipDurationSec:  out.Item.Duration,
		PolicyVersion:    policyVersion,
		DrivePath:        out.Item.DriveLink,
		ContentHash:      fileHash,
		CopyrightReceipt: out.CopyrightReceipt,
		Language:         sourceLanguage,
		OriginalLanguage: sourceLanguage,
	}
	md.Summary = cmd.Segment.Summary
	md.Category = cmd.Segment.Category
	md.SourceTitle = cmd.Segment.SourceTitle
	md.SourceChannel = cmd.Segment.SourceChannel
	md.Topics = cmd.Segment.Topics
	md.Speakers = cmd.Segment.Speakers
	md.MentionedPeople = cmd.Segment.MentionedPeople
	// Description + Tags are request-provided metadata: thread them into
	// the canonical metadata bag so the indexer's SemanticDocument
	// composition (description field) and the pgvector payload tags key
	// include them (the payload `texts[].description` would otherwise be
	// persisted only as an asset_text_tracks row and never reach the
	// embedding text).
	md.Description = segmentDescription(cmd.Segment.Texts)
	// Preserve the caller-supplied tags verbatim (media_assets.tags stores
	// the JSON array as provided; tags_norm is derived at write time).
	md.Tags = append([]string(nil), cmd.Segment.Tags...)
	// Title: use the segment name if present, otherwise derive from Summary.
	if cmd.Segment.Name != "" {
		md.Title = cmd.Segment.Name
	} else if cmd.Segment.SourceTitle != "" {
		md.Title = cmd.Segment.SourceTitle
	} else if cmd.Segment.Summary != "" {
		md.Title = cmd.Segment.Summary
	}
	return youtubetypes.ClipAsset{
		ID:            clipID,
		VideoID:       cmd.VideoID,
		LocalPath:     out.Item.LocalPath,
		ContentSHA256: fileHash,
		SearchText:    composeYouTubeClipSearchText(md, cmd.Segment.Hook),
		PolicyVersion: policyVersion,
		Drive: youtubetypes.ClipAssetDrive{
			FolderID:       cmd.DriveFolderID,
			ParentFolderID: cmd.ParentDriveFolderID,
			FolderPath:     cmd.DriveFolderPath,
			FileID:         out.Item.DriveFileID,
			WebViewLink:    out.Item.DriveLink,
			// godlike/06: the measured artifact size travels with the Drive
			// identity it belongs to. Step 5 stat'ed the file that Step 8
			// uploaded, so this is a measured fact, not a guess.
			SizeBytes: out.Item.SizeBytes,
		},
		Coordinates: youtubetypes.ClipAssetCoordinates{
			StartSec: out.Item.StartSeconds,
			EndSec:   out.Item.EndSeconds,
			Duration: out.Item.Duration,
		},
		Metadata: md,
		Texts:    cmd.Segment.Texts,
	}
}

// measureAssemblyFacts reads the bitstream facts of the clip that was just cut
// and uploaded, in the assemblyready.Metadata() alphabet.
//
// Why at commit time: a clip row used to declare codec/geometry/cadence but
// nothing about the decoder configuration, so the stock preflight could only
// discover an anamorphic or open-GOP artifact after a production had already
// spent voice, overlays and a render on it
// (docs/tickets/produzioni-20261206/20-libreria-stock-non-assembly-ready.md).
// The facts are measured, never assumed: a non-canonical result is STILL
// written, because "known and not assembly-ready" is exactly the answer the
// preflight needs in order to refuse the file by name.
//
// A failed probe returns nil and the clip commits anyway: the bytes are already
// on disk and on Drive, and a row with no video_probe is UNKNOWN to the
// consumer — a different, honest answer from "verified canonical".
func (u *ProcessYouTubeSegmentUseCase) measureAssemblyFacts(ctx context.Context, clipID, localPath string) map[string]string {
	return u.measureAssemblyFactsWithFacts(ctx, clipID, localPath, assemblyready.VideoFacts{})
}

// measureAssemblyFactsWithFacts carries the TP-15 handoff: facts already
// measured by certifyCanonicalPublish are serialized as-is (no second
// -count_frames decode of the same bytes). Only a zero facts value (probe mode
// without toolchain, direct callers) falls back to measuring.
func (u *ProcessYouTubeSegmentUseCase) measureAssemblyFactsWithFacts(ctx context.Context, clipID, localPath string, measured assemblyready.VideoFacts) map[string]string {
	if measured.Codec != "" || measured.FrameCount > 0 {
		if problems := measured.Deficiencies(); len(problems) > 0 {
			u.core.Log.Warn("youtube clip is not assembly-ready",
				zap.String("clip_id", clipID), zap.Strings("deficiencies", problems))
		}
		return measured.Metadata()
	}
	facts, err := assemblyready.ProbeVideo(ctx, assemblyready.FFprobePath(u.media.FFmpegPath), localPath)
	if err != nil {
		u.core.Log.Warn("youtube clip: assembly-ready probe failed; the row declares no video facts",
			zap.String("clip_id", clipID), zap.String("path", localPath), zap.Error(err))
		return nil
	}
	if problems := facts.Deficiencies(); len(problems) > 0 {
		u.core.Log.Warn("youtube clip is not assembly-ready",
			zap.String("clip_id", clipID), zap.Strings("deficiencies", problems))
	}
	return facts.Metadata()
}

// segmentDescription returns the caller-supplied clip description from the
// payload `texts` list: the original-language track's Description wins,
// otherwise the first non-empty Description (language order preserved).
// Empty when the caller supplied no description.
func segmentDescription(texts []youtubetypes.LocalizedClipText) string {
	if len(texts) == 0 {
		return ""
	}
	var first string
	for _, t := range texts {
		d := strings.TrimSpace(t.Description)
		if d == "" {
			continue
		}
		if first == "" {
			first = d
		}
		if t.IsOriginal {
			return d
		}
	}
	return first
}

// deriveNormalizedGroup returns the caller-supplied Group or an empty string.
//
// Prior to PR-YT-PATH-FALLBACK (July 2026), this function returned "general"
// as a hard-coded fallback. That shadowed the delivery layer's YouTubeClipPath
// fallback chain (Group → Category → "youtube_uncategorized") because the
// publisher always received req.Group="general" and never reached the
// "youtube_uncategorized" technical fallback.
//
// Returning "" delegates the fallback decision to the canonical SOLE owner
// (delivery.YouTubeClipPath) per godlike/06 SSOT one-canonical-owner-per-fact.
func deriveNormalizedGroup(cmd youtubetypes.ProcessSegmentCommand) string {
	if cmd.Destination != nil && strings.TrimSpace(cmd.Destination.Group) != "" {
		return strings.TrimSpace(cmd.Destination.Group)
	}
	return ""
}

// composeYouTubeClipSearchText builds the canonical search_text for a
// YouTube clip from the metadata available at Step 9 write time. The
// order of fields mirrors the DoD 10 priority:
//
//	title → summary → hook → topics → source_url → speakers → mentioned_people
//
// Fields with empty/zero values are silently skipped (godlike/07
// minimum-blast-radius: no dangling " ," or "Tags: " fragments).
//
// Transcript and channel are intentionally deferred to the
// youtube.rebuild_search_text job (Step 10 / post-enrichment) — they
// are NOT available at Step 9 write time.
//
// godlike/06 SSOT: this function is the SOLE canonical owner of
// the YouTube-clip search_text format at Step 9; other callers
// MUST NOT re-derive the same composition.
func composeYouTubeClipSearchText(md youtubetypes.CanonicalClipMetadata, hook string) string {
	parts := make([]string, 0, 8)

	// Title
	if v := strings.TrimSpace(md.Title); v != "" {
		parts = append(parts, v)
	}
	// Summary
	if v := strings.TrimSpace(md.Summary); v != "" {
		parts = append(parts, v)
	}
	// Hook
	if v := strings.TrimSpace(hook); v != "" {
		parts = append(parts, v)
	}
	// Topics (space-joined, each trimmed)
	if len(md.Topics) > 0 {
		kept := make([]string, 0, len(md.Topics))
		for _, t := range md.Topics {
			if t = strings.TrimSpace(t); t != "" {
				kept = append(kept, t)
			}
		}
		if len(kept) > 0 {
			parts = append(parts, strings.Join(kept, " "))
		}
	}
	// Source URL
	if v := strings.TrimSpace(md.SourceURL); v != "" {
		parts = append(parts, v)
	}
	// Speakers
	if len(md.Speakers) > 0 {
		kept := make([]string, 0, len(md.Speakers))
		for _, s := range md.Speakers {
			if s = strings.TrimSpace(s); s != "" {
				kept = append(kept, s)
			}
		}
		if len(kept) > 0 {
			parts = append(parts, strings.Join(kept, " "))
		}
	}
	// Mentioned people
	if len(md.MentionedPeople) > 0 {
		kept := make([]string, 0, len(md.MentionedPeople))
		for _, p := range md.MentionedPeople {
			if p = strings.TrimSpace(p); p != "" {
				kept = append(kept, p)
			}
		}
		if len(kept) > 0 {
			parts = append(parts, strings.Join(kept, " "))
		}
	}

	return strings.Join(parts, " ")
}

func cleanSegmentName(name string, idx int) string {
	name = strings.TrimSpace(name)
	name = textutil.SafeName(name)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("segment_%03d", idx+1)
	}
	return name
}

func validateFFProbeReport(
	report *youtubeports.FFProbeReport,
	localPath string,
	expectedDurationSec int,
	keepAudio bool,
) *ExtractionError {
	if report == nil {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: nil report for %q", localPath), nil)
	}
	if !report.ContainerReadable {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: container not readable for %q (likely truncated or .part file)", localPath), nil)
	}
	if !report.VideoStreamPresent {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: no video stream in %q", localPath), nil)
	}
	expected := float64(expectedDurationSec)
	diff := report.DurationSeconds - expected
	if diff < 0 {
		diff = -diff
	}
	// Frame-derived tolerance: the container duration after a stream-copy cut
	// can differ from the requested window by at most a couple of frames. The
	// old flat 1.0s slack accepted a visibly short clip; the frame bound still
	// absorbs boundary rounding (12s vs 11.7s is fine) while refusing the 2.4s
	// EOF shortfall of ticket JOBWASTE-11.
	tolerance := expected * 0.05
	if report.FPS > 0 {
		frameTolerance := 3 / report.FPS
		if frameTolerance < 0.35 {
			frameTolerance = 0.35
		}
		if frameTolerance < tolerance {
			tolerance = frameTolerance
		}
	}
	if tolerance < 0.25 {
		tolerance = 0.25
	}
	if diff > tolerance {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: duration mismatch for %q: expected %.1fs, got %.1fs (diff=%.1fs > tolerance=%.1fs)",
				localPath, expected, report.DurationSeconds, diff, tolerance), nil)
	}
	if report.Width <= 0 || report.Height <= 0 {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: invalid dimensions %dx%d for %q", report.Width, report.Height, localPath), nil)
	}
	if report.FPS <= 0 {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: invalid FPS %.1f for %q", report.FPS, localPath), nil)
	}
	if keepAudio && !report.AudioPresent {
		return NewExtractionError(FailureCodeFFProbeValidationFailed, false,
			fmt.Sprintf("ffprobe: audio stream missing in %q but KeepAudio=true", localPath), nil)
	}
	return nil
}
