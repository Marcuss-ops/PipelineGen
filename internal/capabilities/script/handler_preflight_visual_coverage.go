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
	}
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
