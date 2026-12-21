package script

import (
	"fmt"
	"strings"

	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type epilogueLanguageCoverage struct {
	ItemID             string `json:"item_id"`
	SceneID            string `json:"scene_id"`
	Language           string `json:"language"`
	RequiredDurationMS int64  `json:"required_duration_ms"`
	DeclaredSourceMS   int64  `json:"declared_source_ms"`
	MissingDurationMS  int64  `json:"missing_duration_ms,omitempty"`
	Status             string `json:"status"`
	Dependency         string `json:"dependency,omitempty"`
}

// collectEpilogueLanguageCoverage explains the exact visual route available
// for every requested epilogue language. A localized video does not need to
// exist before TTS when the source and renderer can produce it; that work is
// reported as pending with its dependency. A final job with no source, stock,
// or materialization route is rejected before generation starts.
func collectEpilogueLanguageCoverage(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	durations := make(map[string]int64, len(report.Assets))
	for _, asset := range report.Assets {
		if asset.DurationMS > 0 {
			durations[strings.TrimSpace(asset.ClipID)] = asset.DurationMS
		}
	}
	for itemIndex := range env.Items {
		item := &env.Items[itemIndex]
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			itemID = fmt.Sprintf("items[%d]", itemIndex)
		}
		languages := effectiveItemLanguages(item)
		if len(languages) == 0 {
			languages = []string{"und"}
		}
		for _, segment := range item.ScriptParams.Segments {
			if !payloadcheck.IsEpilogueSegment(segment) {
				continue
			}
			requiredMS := segment.DurationMS
			if requiredMS < scriptaudio.EditorialMinEpilogueUS/1000 && item.ScriptParams.MinDurationMS >= payloadcheck.LongformMinDurationMS {
				requiredMS = scriptaudio.EditorialMinEpilogueUS / 1000
			}
			var declaredMS int64
			for _, clipID := range segment.ClipIDs {
				declaredMS += durations[strings.TrimSpace(clipID)]
			}
			var matchingPostClips []string
			var postCandidates []string
			for _, post := range item.MediaPlan.PostSegments {
				if strings.TrimSpace(post.SegmentID) != strings.TrimSpace(segment.ID) {
					continue
				}
				for _, clip := range post.Clips {
					id := strings.TrimSpace(clip.AssetID)
					if id == "" {
						continue
					}
					matchingPostClips = append(matchingPostClips, id)
					if duration := durations[id]; duration > 0 {
						declaredMS += duration
					}
				}
				postCandidates = append(postCandidates, post.CandidateAssetIDs...)
			}
			stockRoute := false
			for _, binding := range item.Output.StockBindings {
				if strings.TrimSpace(binding.SegmentID) == strings.TrimSpace(segment.ID) || strings.TrimSpace(binding.SceneID) == strings.TrimSpace(segment.ID) {
					stockRoute = true
					break
				}
			}
			// The episode's general source pool is not an epilogue visual route.
			// Only assets explicitly bound to this segment can satisfy its coverage.
			sourceRoute := len(segment.ClipIDs) > 0 || len(matchingPostClips) > 0
			for _, language := range languages {
				entry := epilogueLanguageCoverage{ItemID: itemID, SceneID: strings.TrimSpace(segment.ID), Language: language,
					RequiredDurationMS: requiredMS, DeclaredSourceMS: declaredMS}
				switch {
				case stockRoute:
					entry.Status = "stock_pending"
					entry.Dependency = "stock folder must resolve to certified, eligible media in the stock preflight"
				case declaredMS >= requiredMS && declaredMS > 0:
					entry.Status = "localization_pending"
					entry.Dependency = "render and certify this source window for the requested language before FINALIZE"
				case len(postCandidates) > 0:
					entry.Status = "materialization_pending"
					entry.Dependency = "resolve and certify a candidate for the requested language before FINALIZE"
				case sourceRoute:
					entry.Status = "coverage_short"
					entry.MissingDurationMS = requiredMS - declaredMS
					entry.Dependency = "bound source duration is shorter than the required epilogue visual window"
					if env.FinalJob {
						report.Errors = append(report.Errors, fmt.Sprintf("%s: EPILOGUE_VISUAL_COVERAGE_SHORT scene=%q language=%s required_ms=%d available_ms=%d missing_ms=%d", itemID, segment.ID, language, requiredMS, declaredMS, entry.MissingDurationMS))
					}
				case env.FinalJob:
					entry.Status = "unavailable"
					entry.MissingDurationMS = requiredMS
					entry.Dependency = "add a certified localized clip, an authorized stock source, or a materializable candidate"
					report.Errors = append(report.Errors, fmt.Sprintf("%s: EPILOGUE_VISUAL_UNAVAILABLE scene=%q language=%s required_ms=%d; %s", itemID, segment.ID, language, requiredMS, entry.Dependency))
				default:
					entry.Status = "deferred"
					entry.Dependency = "compiled visual timeline is checked after text and audio certification"
				}
				report.EpilogueCoverage = append(report.EpilogueCoverage, entry)
			}
		}
	}
}
