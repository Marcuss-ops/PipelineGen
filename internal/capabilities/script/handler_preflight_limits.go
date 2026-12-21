package script

import (
	"strconv"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type effectiveGeneratorLimits struct {
	RulesVersion                       string                        `json:"rules_version"`
	MaxSegmentsPerItem                 int                           `json:"max_segments_per_item"`
	SegmentCapDisabled                 bool                          `json:"segment_cap_disabled"`
	MaxSegmentRegenerationAttempts     int                           `json:"max_segment_regeneration_attempts"`
	MaxSegmentGenerationCalls          int                           `json:"max_segment_generation_calls"`
	MaxRunExecutions                   int                           `json:"max_run_executions"`
	MinimumNarrationWords              int                           `json:"minimum_narration_words"`
	LongformEpilogueMinWords           int                           `json:"longform_epilogue_min_words"`
	LongformEpilogueMaxWords           int                           `json:"longform_epilogue_max_words"`
	LongformEpilogueMinDurationSeconds int64                         `json:"longform_epilogue_min_duration_seconds"`
	LongformEpilogueMaxDurationSeconds int64                         `json:"longform_epilogue_max_duration_seconds"`
	LongformRaccordoMaxWords           int                           `json:"longform_raccordo_max_words"`
	LongformMinDurationMS              int64                         `json:"longform_min_duration_ms"`
	LongformMinClipPlacements          int                           `json:"longform_min_clip_placements"`
	LongformMinClipAudioMS             int64                         `json:"longform_min_clip_audio_ms"`
	ClipDurationToleranceMS            int64                         `json:"clip_duration_tolerance_ms"`
	Items                              []itemEffectiveGeneratorLimit `json:"items,omitempty"`
}

type itemEffectiveGeneratorLimit struct {
	ItemID                       string   `json:"item_id"`
	Languages                    []string `json:"languages,omitempty"`
	DeclaredSegments             int      `json:"declared_segments"`
	SegmentsRemaining            int      `json:"segments_remaining,omitempty"`
	DeclaredClipPlacements       int      `json:"declared_clip_placements"`
	DeclaredLocalizedClipRenders int      `json:"declared_localized_clip_renders"`
}

func collectEffectiveGeneratorLimits(env *scriptpkg.GenerationEnvelopeV2, validator *gencore.PayloadValidator) *effectiveGeneratorLimits {
	maxSegments, regenerationAttempts := validator.EffectiveLimits()
	report := &effectiveGeneratorLimits{
		RulesVersion:                       "script-generate-limits.v1",
		MaxSegmentsPerItem:                 maxSegments,
		SegmentCapDisabled:                 maxSegments < 0,
		MaxSegmentRegenerationAttempts:     regenerationAttempts,
		MaxSegmentGenerationCalls:          regenerationAttempts + 1,
		MaxRunExecutions:                   scriptgen.MaxRetries,
		MinimumNarrationWords:              scriptpkg.MinimumClipSceneWords,
		LongformEpilogueMinWords:           scriptpkg.LongformEpilogueMinWords,
		LongformEpilogueMaxWords:           scriptpkg.LongformEpilogueMaxWords,
		LongformEpilogueMinDurationSeconds: scriptaudio.EditorialMinEpilogueUS / 1_000_000,
		LongformEpilogueMaxDurationSeconds: scriptaudio.EditorialMaxEpilogueUS / 1_000_000,
		LongformRaccordoMaxWords:           payloadcheck.RaccordoMaxWords,
		LongformMinDurationMS:              payloadcheck.LongformMinDurationMS,
		LongformMinClipPlacements:          payloadcheck.MinLongformClipPlacements,
		LongformMinClipAudioMS:             payloadcheck.MinOriginalClipAudioMS,
		ClipDurationToleranceMS:            scriptpkg.ClipDurationToleranceMS,
	}
	if env == nil {
		return report
	}
	for index := range env.Items {
		item := &env.Items[index]
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			itemID = "items[" + strconv.Itoa(index) + "]"
		}
		languages := effectiveItemLanguages(item)
		placements := len(item.Source.ClipIDs)
		for _, segment := range item.ScriptParams.Segments {
			placements += len(segment.ClipIDs)
		}
		localizedRenders := placements * len(languages)
		remaining := -1
		if maxSegments >= 0 {
			remaining = max(0, maxSegments-len(item.ScriptParams.Segments))
		}
		report.Items = append(report.Items, itemEffectiveGeneratorLimit{
			ItemID: itemID, Languages: languages,
			DeclaredSegments: len(item.ScriptParams.Segments), SegmentsRemaining: remaining,
			DeclaredClipPlacements: placements, DeclaredLocalizedClipRenders: localizedRenders,
		})
	}
	return report
}

func effectiveItemLanguages(item *scriptpkg.GenerationItemV2) []string {
	if item == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(item.Output.Languages)+1)
	languages := make([]string, 0, len(item.Output.Languages)+1)
	for _, raw := range item.Output.Languages {
		language := strings.TrimSpace(raw)
		if language == "" {
			continue
		}
		key := strings.ToLower(language)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		languages = append(languages, language)
	}
	if len(languages) == 0 {
		if language := strings.TrimSpace(item.Language); language != "" {
			languages = append(languages, language)
		}
	}
	return languages
}
