// Package texttracks — backfill_acquire.go (LEAF):
//
// Acquisition+save leaf for the backfill pipeline. Wraps the
// AcquireService (priorities 2-5: local VTT/SRT → YouTube subs
// → Whisper) with a "save-on-success" rule that writes the
// acquired text as a READY source track via repo.UpsertBatch.
//
// godlike/06 SSOT: this file is the SOLE canonical owner of the
// "fill the source-language gap" decision. Pure leaf helpers
// (extractLocalPath, extractVideoID, acquiredFromLabel,
// providerFromSourceType) live here because they're the
// metadata+canonical-mapping companions of the acquisition
// flow. ProcessAsset and Run delegate to these helpers
// instead of re-implementing them.
//
// Cross-file callers (same package):
//   - backfill_go       : declares BackfillService struct +
//     BackfillAssetResult that the
//     tryAcquire results flow into.
//   - backfill_process.go : invokes tryAcquire on the
//     ErrNoSourceTrack branch (when the
//     source is missing AND the acquirer
//     is wired); consumes acquiredFromLabel
//     to populate the AcquiredFrom field.
package texttracks

import (
	"context"
	"fmt"
	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"math"
	"net/url"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// minAcquiredSourceConfidence is the floor below which a detected language
// must not be persisted as the clip's original transcript. Short dialect
// clips are regularly misdetected as es/hr/bn with confidence 0.19–0.59;
// saving those rows creates a poisoned source that forces a wrong-language
// translation later. The caller asked for a specific source language, so a
// low-confidence mismatch is a refusal, not a new "original".
const minAcquiredSourceConfidence = 0.65

// tryAcquire is the Fase 5 helper: runs the AcquireService chain
// (priorities 2-5) and saves the result as a READY source track.
// Returns (result, nil) on success; (nil, err) when acquisition
// fails.
//
// godlike/06 SSOT: the per-clip acquisition decision is owned
// by the BackfillService. The AcquireService is a
// "find-or-fail" primitive; the BackfillService is the
// "save-on-success" wrapper.
func (s *BackfillService) tryAcquire(
	ctx context.Context,
	assetItem *asset.Asset,
	opts BackfillOptions,
) (*AcquireResult, error) {
	var acqResult *AcquireResult
	var err error
	// A metadata summary is an honest source only for the summary kind. It
	// keeps an asset searchable when the binary source is unavailable without
	// mislabelling descriptive text as a transcript.
	if opts.TextKind == detail.TextTrackSummary && assetItem.ClipSummary() != "" {
		acqResult = &AcquireResult{
			AssetID:      assetItem.ID,
			PlainText:    assetItem.ClipSummary(),
			LanguageCode: opts.SourceLanguage,
			SourceType:   detail.TextSourceProvided,
			Priority:     0,
		}
	} else {
		localPath := extractLocalPath(assetItem)
		videoID := extractVideoID(assetItem)
		if localPath == "" && videoID == "" {
			return nil, fmt.Errorf("backfill: cannot acquire — no local_path or video_id on asset %s", assetItem.ID)
		}
		// The clip's window WITHIN THE SOURCE VIDEO. Priority 3+4 (YouTube
		// subtitles) reads the FULL video's VTT, so without this window it
		// attached WHOLE-VIDEO cues to a 30s clip: the artifact validation
		// then rejected them (last cue end ≫ clip duration) or the render
		// trimmed every cue away — the "clip has no correct subs" symptom.
		// Priorities 2/2.5/5 read the CLIP file itself and need no window.
		startSec, endSec := clipSourceWindow(assetItem)
		acqResult, err = s.acquirer.Acquire(ctx, AcquireCommand{
			AssetID:     assetItem.ID,
			VideoID:     videoID,
			LocalPath:   localPath,
			DriveFileID: extractDriveFileID(assetItem),
			Language:    opts.SourceLanguage,
			StartSec:    startSec,
			EndSec:      endSec,
		})
		if err != nil {
			return nil, err
		}
	}
	if acqResult != nil {
		detected := strings.TrimSpace(acqResult.LanguageCode)
		requested := strings.TrimSpace(opts.SourceLanguage)
		if detected != "" && requested != "" && !strings.EqualFold(detected, requested) &&
			(acqResult.Confidence == nil || *acqResult.Confidence < minAcquiredSourceConfidence) {
			confidence := 0.0
			if acqResult.Confidence != nil {
				confidence = *acqResult.Confidence
			}
			return nil, fmt.Errorf("backfill: acquisition detected %q (confidence %.2f) while requested source is %q; refusing to persist a misdetected source track", detected, confidence, requested)
		}
	}
	// Save the acquired text as a READY source track. Uses
	// the canonical text-hash factory + source-version
	// computation. The track is upserted on
	// UNIQUE(asset_id, language_code, text_kind) so the
	// operation is idempotent.
	lang := acqResult.LanguageCode
	if lang == "" {
		lang = opts.SourceLanguage
	}
	hash := detail.TextHash(acqResult.PlainText, lang, opts.TextKind)
	srcType := acqResult.SourceType
	// Convert the priority-2 "local_file" sentinel to the
	// canonical detail.TextSourceProvided (local files are
	// treated as user-provided provenance).
	if srcType == "local_file" {
		srcType = detail.TextSourceProvided
	}
	provider := providerFromSourceType(acqResult.SourceType)
	// READY means the track is usable as a subtitle source. A transcript
	// without timed cues is not: it passes this save, then every subtitle
	// preflight rejects the clip and the operator has to re-transcribe. Record
	// the gap as FAILED instead of a false READY row (ticket 06, 2026-12-13:
	// five READY tracks with zero cues on every rvXDnJoCgn4 clip).
	status := detail.TextTrackReady
	noTimedCues := opts.TextKind == detail.TextTrackTranscript && len(acqResult.Cues) == 0
	if noTimedCues {
		status = detail.TextTrackFailed
	}
	track := detail.TextTrack{
		AssetID:            assetItem.ID,
		LanguageCode:       lang,
		TextKind:           opts.TextKind,
		TextContent:        acqResult.PlainText,
		SourceType:         srcType,
		SourceLanguageCode: lang,
		IsOriginal:         true,
		Provider:           provider,
		TextHash:           hash,
		SourceVersion:      detail.SourceVersion(hash, lang, lang, provider, "", "", ""),
		Confidence:         acqResult.Confidence,
		Status:             status,
	}
	if err := s.repo.UpsertBatch(ctx, []detail.TextTrack{track}); err != nil {
		return acqResult, fmt.Errorf("backfill: save acquired source track: %w", err)
	}
	if noTimedCues {
		s.log.Warn("backfill: acquired transcript has no timed cues; saving it FAILED, not READY",
			zap.String("asset_id", assetItem.ID),
			zap.String("language", lang),
			zap.String("source_type", string(acqResult.SourceType)),
			zap.String("reason", "SOURCE_SUBTITLES_NO_CUES"),
			zap.Int("text_chars", len(acqResult.PlainText)))
	}
	if len(acqResult.Cues) > 0 && s.cues != nil {
		if err := s.cues.ReplaceTranscriptCues(ctx, assetItem.ID, map[string][]detail.TimedCue{lang: acqResult.Cues}); err != nil {
			return acqResult, fmt.Errorf("backfill: save acquired cues: %w", err)
		}
	}
	s.log.Info("backfill: acquired source track and cues saved",
		zap.String("asset_id", assetItem.ID),
		zap.String("language", lang),
		zap.String("source_type", string(acqResult.SourceType)),
		zap.Int("priority", acqResult.Priority),
		zap.Int("cues_count", len(acqResult.Cues)))
	return acqResult, nil
}

func extractDriveFileID(a *asset.Asset) string {
	if a == nil {
		return ""
	}
	return a.DriveFileID()
}

// clipSourceWindow returns the clip's [start, end] window WITHIN THE
// SOURCE VIDEO (seconds) — the window priorities 3+4 (YouTube
// subtitles) must slice the source VTT to.
//
// Sources, in priority order:
//  1. the canonical metadata accessors (start_sec written by the
//     extraction commit) + the asset Duration (the clip's own length);
//  2. the deterministic asset id `yt_<videoID>_<start>_<end>_<policy>`
//     (detail.YouTubeClipAssetID) parsed from the RIGHT so a video id
//     containing '_' cannot shift the fields.
//
// Returns (0, 0) when the window is unknown: that is the legacy
// whole-video contract, never a degenerate start==end window (the VTT
// window filter would drop every cue and silently destroy a perfectly
// good subtitle source).
//
// godlike/06 SSOT: this is the ONLY place the backfill derives the
// source-video window; AcquireCommand.StartSec/EndSec are otherwise
// left at their zero value by every caller that reads the clip file
// itself (priorities 2/2.5/5 need no window).
func clipSourceWindow(a *asset.Asset) (int, int) {
	if a == nil {
		return 0, 0
	}
	start := int(math.Round(a.StartSec()))
	if start < 0 {
		start = 0
	}
	end := 0
	if durSec := int(math.Round(a.Duration.Seconds())); durSec > 0 {
		end = start + durSec
	}
	if end <= start {
		if idStart, idEnd := parseYouTubeClipWindow(a.ID); idEnd > idStart && (start == 0 || idStart == start) {
			return idStart, idEnd
		}
		return 0, 0
	}
	return start, end
}

// parseYouTubeClipWindow splits the canonical YouTube clip id
// `yt_<videoID>_<startSec>_<endSec>_<policy>` from the RIGHT (the
// policy and the two timestamps are underscore-free by construction),
// so a video id containing '_' stays intact. Returns (0, 0) for any
// id that does not match the format.
func parseYouTubeClipWindow(id string) (int, int) {
	if !strings.HasPrefix(id, "yt_") {
		return 0, 0
	}
	parts := strings.Split(id, "_")
	if len(parts) < 4 {
		return 0, 0
	}
	// Parsed from the RIGHT: parts[len-1] = policy version,
	// parts[len-2] = endSec, parts[len-3] = startSec; everything before
	// those three belongs to the video id (which may contain '_').
	start, errS := strconv.Atoi(parts[len(parts)-3])
	end, errE := strconv.Atoi(parts[len(parts)-2])
	if errS != nil || errE != nil || end <= start {
		return 0, 0
	}
	return start, end
}

// extractLocalPath reads the canonical local_path accessor from the
// asset. Falls back to Filename when no local path was persisted.
//
// godlike/06 SSOT: the metadata→local_path extraction lives
// ONLY here (youTube-pipeline metadata shape is owned
// canonically by this file). Other leaves MUST delegate.
func extractLocalPath(a *asset.Asset) string {
	if a == nil {
		return ""
	}
	if localPath := a.LocalPath(); localPath != "" {
		return localPath
	}
	return a.Filename
}

// extractVideoID reads the YouTube video ID through the canonical
// provenance accessors first. `source_id` / `video_id` remain legacy
// fallbacks for clips written before provenance-key convergence; URL
// parsing also retains the historical `url` alias for old rows.
//
// godlike/06 SSOT: the metadata→video_id extraction lives ONLY
// here. Inline lookups in other leaves would corrode the canon.
func extractVideoID(a *asset.Asset) string {
	if a == nil {
		return ""
	}
	if v := a.MetadataSourceVideoID(); v != "" {
		return v
	}
	if a.Metadata != nil {
		if v, ok := a.Metadata["source_id"].(string); ok && v != "" {
			return v
		}
		if v, ok := a.Metadata["video_id"].(string); ok && v != "" {
			return v
		}
		for _, raw := range []string{a.MetadataSourceURL(), a.YouTubeURL(), a.GetMetadataString("url")} {
			if id := youtubeVideoID(raw); id != "" {
				return id
			}
		}
	}
	if id := youtubeVideoID(a.SourceURL); id != "" {
		return id
	}
	// Fallback: strip the "yt_" prefix from the asset ID
	// (canonical clip ID format: yt_<videoID>_<start>_<end>_<policy>).
	if len(a.ID) > 3 && a.ID[:3] == "yt_" {
		// Find the second underscore.
		for i := 3; i < len(a.ID); i++ {
			if a.ID[i] == '_' {
				return a.ID[3:i]
			}
		}
	}
	return ""
}

func youtubeVideoID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if id := strings.TrimSpace(u.Query().Get("v")); id != "" {
		return id
	}
	path := strings.Trim(u.Path, "/")
	if strings.HasPrefix(path, "shorts/") {
		return strings.TrimPrefix(path, "shorts/")
	}
	if strings.HasPrefix(path, "embed/") {
		return strings.TrimPrefix(path, "embed/")
	}
	return ""
}

// acquiredFromLabel maps the source_type to a human-readable
// label for the per-clip report.
//
// godlike/06 SSOT: the source_type→wire-label mapping is owned
// ONLY here (it's a pure mapping, not a decision). Tests can
// pin the labels via backfill_acquire_test.go if it ever
// materialises.
func acquiredFromLabel(st detail.TextTrackSource) string {
	switch st {
	case detail.TextSourceProvided:
		return "local_file"
	case detail.TextSourceYouTubeSubtitle:
		return "youtube_subtitle"
	case detail.TextSourceYouTubeAutoCaption:
		return "auto_caption"
	case detail.TextSourceWhisper:
		return "whisper"
	default:
		return string(st)
	}
}

// providerFromSourceType returns a canonical Provider string
// for the acquired text-track's source_type. The Materializer
// uses Provider as part of the MaterializationKey.
//
// godlike/06 SSOT: the source_type→provider canonicalisation
// lives ONLY here. Both tryAcquire (twice: once for Provider,
// once for SourceVersion) AND the canonical MaterializationKey
// builder in materializer.go DELIVER the same string for the
// same source_type — no drift.
func providerFromSourceType(st detail.TextTrackSource) string {
	switch st {
	case detail.TextSourceYouTubeSubtitle, detail.TextSourceYouTubeAutoCaption:
		return "youtube"
	case detail.TextSourceWhisper:
		return "whisper"
	default:
		return ""
	}
}
