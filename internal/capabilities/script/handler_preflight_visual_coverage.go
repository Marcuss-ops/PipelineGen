package script

// handler_preflight_visual_coverage.go owns the deterministic preflight check
// that compares a narrated segment's minimum TTS duration with the certified
// duration of the fixed clips bound to it (postmortem ticket 04). A 1,810-word
// epilogue bound to one 62 s clip used to pass preflight and fail after 50/51
// remote renders with source_out_ms=724000 past a 62 s source.

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	// A conservative ceiling: real Italian TTS runs around 150 wpm, so at
	// 180 wpm even fast narration cannot fit a shorter visual window.
	minVisualCoverageWordsPerMinute = 180
	// Long segments do not fit one clip unless a stock binding or more clips
	// cover the narration.
	sceneVisualCoverageCode = "SCENE_TTS_EXCEEDS_VISUAL_SOURCE"
	// The runtime (validateNarrationVisualCoverage) checks the ONE primary
	// visual clip of a narrated scene against the measured TTS. Preflight used
	// to sum every bound clip, so a final_job payload whose primary clip was
	// shorter than its narration passed and failed only at GENERATING_VOICEOVERS.
	primaryClipCoverageCode = "PRIMARY_CLIP_TTS_EXCEEDS_SOURCE"
	// visualCoverageToleranceMS mirrors the runtime single-frame tolerance.
	visualCoverageToleranceMS = int64(42)
)

// collectSceneVisualCoverage rejects a payload whose narration cannot fit the
// fixed clips bound to the segment. Catalog durations come from report.Assets,
// the same verdict the asset gate publishes. Stock-bound segments are exempt:
// the stock expansion supplies the visual for the whole TTS duration.
func collectSceneVisualCoverage(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || len(report.Assets) == 0 {
		return
	}
	durations := make(map[string]int64, len(report.Assets))
	for _, check := range report.Assets {
		if check.DurationMS > 0 {
			durations[strings.TrimSpace(check.ClipID)] = check.DurationMS
		}
	}
	if len(durations) == 0 {
		return
	}
	stockCovered := stockCoveredSegments(env)
	for index := range env.Items {
		item := &env.Items[index]
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		for _, segment := range item.ScriptParams.Segments {
			if segment.NoVoiceover || len(segment.ClipIDs) == 0 {
				continue
			}
			segmentID := strings.TrimSpace(segment.ID)
			if segment.StockFolderID != "" || segment.StockFolderLink != "" {
				continue
			}
			if _, covered := stockCovered[stockCoverageKey(item.ID, segmentID)]; covered {
				continue
			}
			words := segmentNarrationWords(segment, item.ScriptParams.SourceTextVerbatim)
			if words <= 0 {
				continue
			}
			availableMS, complete := segmentVisualDurationMS(segment, durations)
			if !complete || availableMS <= 0 {
				continue
			}
			minMS := (int64(words)*60_000 + minVisualCoverageWordsPerMinute - 1) / minVisualCoverageWordsPerMinute
			if minMS <= availableMS {
				continue
			}
			estimateSec := (minMS + 999) / 1000
			availableSec := (availableMS + 999) / 1000
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: %s: segment %q estimates ~%ds of narration (%d words at %d wpm) but bound clip(s) %q last only %ds; bind a certified stock_pool/stock_binding, add more clips, or split the segment",
				label, sceneVisualCoverageCode, segmentID, estimateSec, words,
				minVisualCoverageWordsPerMinute, strings.Join(segment.ClipIDs, ", "), availableSec))
		}
		// A final job binds ONE primary visual clip to each narrated scene
		// (the first post-segment clip when declared, otherwise the segment's
		// first clip). Mirror the runtime guard so the mismatch fails here.
		if !env.FinalJob {
			continue
		}
		for _, segment := range item.ScriptParams.Segments {
			if segment.NoVoiceover {
				continue
			}
			segmentID := strings.TrimSpace(segment.ID)
			if segment.StockFolderID != "" || segment.StockFolderLink != "" {
				continue
			}
			if _, covered := stockCovered[stockCoverageKey(item.ID, segmentID)]; covered {
				continue
			}
			words := segmentNarrationWords(segment, item.ScriptParams.SourceTextVerbatim)
			if words <= 0 {
				continue
			}
			clipID, windowMS, ok := primaryVisualClipWindow(item, segment, durations)
			if !ok || windowMS <= 0 {
				continue
			}
			minMS := (int64(words)*60_000 + minVisualCoverageWordsPerMinute - 1) / minVisualCoverageWordsPerMinute
			if minMS <= windowMS+visualCoverageToleranceMS {
				// A feasible lower bound is not a measured fit. Surface the ordinary
				// speech budget without rejecting text that a faster voice can fit.
				estimate := int64(words) * 60_000 / scriptpkg.DefaultSpeechWordsPerMinute
				if estimate >= windowMS {
					report.Warnings = append(report.Warnings, fmt.Sprintf("%s: TTS_WINDOW_AT_RISK: segment %q clip %q has %dms available, estimate %dms at %d wpm. Verify measured narration or bind a longer source.", label, segmentID, clipID, windowMS, estimate, scriptpkg.DefaultSpeechWordsPerMinute))
				}
				continue
			}
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: %s: segment %q estimates ~%ds of narration (%d words at %d wpm) but its primary clip %q covers only %ds; bind a longer first clip or split the scene",
				label, primaryClipCoverageCode, segmentID, (minMS+999)/1000, words,
				minVisualCoverageWordsPerMinute, clipID, (windowMS+999)/1000))
		}
	}
}

// primaryVisualClipWindow reproduces the runtime binding for a narrated scene:
// when the payload declares a post_segment for it, the first clip there is
// projected as the scene's primary visual (adapters.ProjectPostSegmentClipBindings);
// otherwise the segment's first clip_id becomes the primary visual.
func primaryVisualClipWindow(item *scriptpkg.GenerationItemV2, segment scriptpkg.ScriptSegment, durations map[string]int64) (string, int64, bool) {
	segmentID := strings.TrimSpace(segment.ID)
	for _, post := range item.MediaPlan.PostSegments {
		if strings.TrimSpace(post.SegmentID) != segmentID || len(post.Clips) == 0 {
			continue
		}
		clip := post.Clips[0]
		clipID := strings.TrimSpace(clip.AssetID)
		if clipID == "" {
			return "", 0, false
		}
		catalogMS, ok := durations[clipID]
		if !ok {
			return clipID, int64(clip.DurationMs), clip.DurationMs > 0
		}
		start := clip.StartMs
		if start < 0 {
			start = 0
		}
		window := int64(clip.DurationMs)
		if window <= 0 || window > catalogMS-start {
			window = catalogMS - start
		}
		return clipID, window, window > 0
	}
	if len(segment.ClipIDs) == 0 {
		return "", 0, false
	}
	clipID := strings.TrimSpace(segment.ClipIDs[0])
	window, ok := durations[clipID]
	return clipID, window, ok
}

func segmentNarrationWords(segment scriptpkg.ScriptSegment, verbatim bool) int {
	if verbatim && strings.TrimSpace(segment.SourceText) != "" {
		return len(strings.Fields(segment.SourceText))
	}
	if segment.TargetWords > 0 {
		return segment.TargetWords
	}
	return len(strings.Fields(segment.SourceText))
}

func segmentVisualDurationMS(segment scriptpkg.ScriptSegment, durations map[string]int64) (int64, bool) {
	var total int64
	for _, rawID := range segment.ClipIDs {
		id := strings.TrimSpace(rawID)
		durationMS, ok := durations[id]
		if !ok || durationMS <= 0 {
			// The asset gate already reports an unknown clip; do not derive a
			// second verdict from a duration this route does not have.
			return 0, false
		}
		total += durationMS
	}
	return total, true
}

func stockCoverageKey(itemID, segmentOrSceneID string) string {
	return strings.TrimSpace(itemID) + "\x00" + strings.TrimSpace(segmentOrSceneID)
}

func stockCoveredSegments(env *scriptpkg.GenerationEnvelopeV2) map[string]struct{} {
	covered := make(map[string]struct{})
	for _, ref := range scriptpkg.CollectStockReferences(env) {
		if strings.TrimSpace(ref.ID) == "" {
			continue
		}
		switch ref.Kind {
		case scriptpkg.StockReferenceKindAsset, scriptpkg.StockReferenceKindDriveFile, scriptpkg.StockReferenceKindFolder:
		default:
			continue
		}
		if segmentID := strings.TrimSpace(ref.SegmentID); segmentID != "" {
			covered[stockCoverageKey(ref.ItemID, segmentID)] = struct{}{}
		}
		if sceneID := strings.TrimSpace(ref.SceneID); sceneID != "" {
			covered[stockCoverageKey(ref.ItemID, sceneID)] = struct{}{}
		}
	}
	return covered
}
