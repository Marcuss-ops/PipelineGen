// Package generation owns the canonical plan-builder implementation during
// the WAVE-21 EXPAND/BACKFILL migration. The legacy usecase implementation is
// intentionally retained until parity is complete and CUTOVER is approved.
package generation

import (
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/adapters"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// BuildPlan converts one normalized generation item into the plan consumed by
// the engine and ordered post-processing pipeline.
func BuildPlan(item scriptpkg.GenerationItemV2) scriptpkg.ResolvedGenerationPlan {
	topic := item.Source.Topic
	if topic == "" {
		topic = item.Title
	}
	title := item.Title
	if title == "" {
		title = topic
	}
	if title == "" {
		title = "Untitled Script"
	}
	plan := scriptpkg.ResolvedGenerationPlan{
		ID: item.ID, MotionSeed: item.MotionSeed, Title: title, Topic: topic, Language: item.Language,
		GenerationItemID: item.ID,
		EpisodeID:        scriptpkg.EpisodeID(item.Project, item.ID),
		EpisodeRevision:  scriptpkg.NormalizeEpisodeRevision(item.EpisodeRevision),
		// Project is the canonical artifact-routing namespace. Keep it on
		// the resolved plan because the batch postprocessor path builds
		// voiceover commands from this plan (the durable runner carries the
		// same fact through its routing context).
		Project: item.Project,
		Tone:    item.Tone, Model: item.Model, Mode: scriptpkg.ModeForSource(item.Source.Type),
		Concurrency: item.ScriptParams.Concurrency,
		MediaMode:   item.MediaMode, SourceText: item.Source.SourceText,
		Guidelines: editorialGuidelines(item), TargetWords: item.ScriptParams.TargetWords,
		SingleScene: item.ScriptParams.SingleScene, Duration: item.ScriptParams.Duration,
		MinWords: item.ScriptParams.MinWords, NumClips: item.Source.NumClips,
		MinTotalWords: item.ScriptParams.MinTotalWords, MaxTotalWords: item.ScriptParams.MaxTotalWords,
		SegmentWords:       item.ScriptParams.SegmentWords,
		Segments:           scriptpkg.CloneScriptSegments(item.ScriptParams.Segments),
		ExtractEntities:    item.Output.ExtractEntities,
		SourceTextVerbatim: item.ScriptParams.SourceTextVerbatim,
		AutoBeats:          item.ScriptParams.AutoBeats,
		SentencesPerImage:  item.ScriptParams.SentencesPerImage,
		ImagesPerScene:     item.ScriptParams.ImagesPerScene,
		MinImagesPerSource: item.ScriptParams.MinImagesPerSource,
		MediaDensity:       item.ScriptParams.MediaDensity, Style: item.Style,
		PromptVersion:       item.ScriptParams.PromptVersion,
		EditorPromptVersion: item.ScriptParams.EditorPromptVersion,
		QAPromptVersion:     item.ScriptParams.QAPromptVersion, UseMemory: item.ScriptParams.UseMemory,
		ForceRefresh: item.ScriptParams.ForceRefresh, DriveFolderID: item.Output.DriveFolderID,
		VoiceoverEnabled:  item.Output.VoiceoverEnabled,
		VoiceoverGroup:    item.Output.VoiceoverGroup,
		VoiceoverFolderID: item.Output.VoiceoverFolderID, MaxChars: item.Output.MaxChars,
		OutputFmt: item.Output.OutputFmt, SaveToDB: item.Output.SaveToDB,
		StockEnabled:  item.Output.StockEnabled,
		StockBindings: append([]scriptpkg.StockBindingInput(nil), item.Output.StockBindings...),
		Languages:     append([]string(nil), item.Output.Languages...), TranslateTo: item.Output.TranslateTo,
		FallbackPolicy: item.Source.FallbackPolicy, MediaPlan: item.MediaPlan.Clone(),
		VideoMetadata: scriptpkg.CloneVideoMetadata(item.VideoMetadata),
	}
	plan.AudioMode = item.Audio.Mode
	plan.Timing = item.Audio.Timing
	// Legacy callers may declare clip ownership at source level while using
	// explicit editorial segments. Materialize that one-to-one ownership on
	// the canonical segment plan so downstream binding never loses the
	// caller's scene skeleton when evidence hydration is unavailable.
	if len(plan.Segments) > 0 && len(item.Source.ClipIDs) > 0 {
		for i := range plan.Segments {
			if len(plan.Segments[i].ClipIDs) == 0 && i < len(item.Source.ClipIDs) {
				plan.Segments[i].ClipIDs = []string{item.Source.ClipIDs[i]}
			}
		}
	}
	if plan.AudioMode == "" {
		plan.AudioMode = item.Output.Audio.Mode
	}
	if plan.Timing == nil {
		plan.Timing = item.Output.Audio.Timing
	}
	if plan.VideoMetadata != nil {
		if strings.TrimSpace(plan.VideoMetadata.Language) == "" {
			plan.VideoMetadata.Language = plan.Language
		}
		plan.VideoMetadata.TranslationStatus = ""
	}
	plan.MediaRequirements = buildMediaRequirements(item)
	plan.Postprocessors = adapters.ProcessorNamesToStrings(buildPostprocessorListForItem(item))
	plan.RenderedPrompt = buildEditorialPrompt(item)
	plan.SourceKind = string(item.Source.Type)
	plan.PromptProfile = "default-v1"
	plan.Model, plan.Concurrency = resolveModelPolicy(item, plan)
	plan.Intro = scriptpkg.CloneFixedSection(item.Intro)
	plan.Outro = scriptpkg.CloneFixedSection(item.Outro)
	return plan
}

const (
	shortScriptWordLimit = 300
	smallGemmaModel      = "gemma4:e2b"
	largeGemmaModel      = "gemma4:e4b"
)

func resolveModelPolicy(item scriptpkg.GenerationItemV2, plan scriptpkg.ResolvedGenerationPlan) (string, int) {
	model := strings.TrimSpace(plan.Model)
	if !item.ModelAuto && model != "" && !strings.EqualFold(model, "auto") {
		if plan.Concurrency <= 0 {
			if strings.Contains(strings.ToLower(model), "e2b") {
				plan.Concurrency = 4
			} else {
				plan.Concurrency = 2
			}
		}
		return model, plan.Concurrency
	}
	target := plan.TargetWords
	if target <= 0 {
		for _, seg := range plan.Segments {
			target += seg.TargetWords
		}
	}
	if target <= 0 {
		target = len(strings.Fields(plan.SourceText))
	}
	if target > 0 && target <= shortScriptWordLimit {
		if plan.Concurrency <= 0 {
			plan.Concurrency = 4
		}
		return smallGemmaModel, plan.Concurrency
	}
	if plan.Concurrency <= 0 {
		plan.Concurrency = 2
	}
	return largeGemmaModel, plan.Concurrency
}

// BuildPlans builds plans for an already-normalized envelope.
func BuildPlans(items []scriptpkg.GenerationItemV2) []scriptpkg.ResolvedGenerationPlan {
	if len(items) == 0 {
		return nil
	}
	plans := make([]scriptpkg.ResolvedGenerationPlan, len(items))
	for i := range items {
		plans[i] = BuildPlan(items[i])
	}
	return plans
}

func mediaPlanRequested(item scriptpkg.GenerationItemV2) bool {
	return media.IsActiveMediaPlanMode(item.MediaPlan.Mode)
}

func insertProcessorAfterClipBindings(processors []adapters.ProcessorName, proc adapters.ProcessorName) []adapters.ProcessorName {
	out := make([]adapters.ProcessorName, 0, len(processors)+1)
	for _, processor := range processors {
		out = append(out, processor)
		if processor == adapters.ProcessorClipBindings {
			out = append(out, proc)
		}
	}
	return out
}

func buildPostprocessorListForItem(item scriptpkg.GenerationItemV2) []adapters.ProcessorName {
	out := item.Output
	if out.ExtractEntities != scriptpkg.ToggleDisabled && !out.ExtractEntities.AsBool() &&
		(item.MediaPlan.Extraction.Enabled || item.MediaPlan.Extraction.EntityExtractionExplicitlyRequested()) {
		out.ExtractEntities = scriptpkg.ToggleEnabled
	}
	if item.VideoMetadata != nil && item.VideoMetadata.HasContent() {
		out.GenerateMetadata = scriptpkg.ToggleEnabled
	}
	processors := buildPostprocessorList(out)
	// Extraction and acquisition are separate capabilities. Entity extraction
	// alone must not arm the provider-image/materialization processors when the
	// resolved contract requests neither scene images nor entity images.
	if !imageAcquisitionRequested(item) {
		processors = removeProcessors(processors, adapters.ProcessorInternetImages, adapters.ProcessorVidRushMaterialization)
	}
	if mediaPlanRequested(item) {
		processors = insertProcessorAfterClipBindings(processors, adapters.ProcessorVisualSlots)
		processors = insertProcessorAfterClipBindings(processors, adapters.ProcessorVisualPlanning)
	}
	if item.Source.Type == scriptpkg.SourceClips || item.Source.Type == scriptpkg.SourceSearch || item.Source.Type == scriptpkg.SourceCatalog || item.Source.Type == scriptpkg.SourceCurate {
		if item.MediaMode == scriptpkg.MediaModeClipOnly {
			processors = ensureInlineClipArtifactsWithoutVoiceover(processors)
		} else {
			processors = ensureInlineClipArtifacts(processors)
		}
	}
	return ensureAssetLocationReconciliation(processors)
}

func ensureAssetLocationReconciliation(processors []adapters.ProcessorName) []adapters.ProcessorName {
	result := make([]adapters.ProcessorName, 0, len(processors)+1)
	needsPersistence := false
	for _, processor := range processors {
		switch processor {
		case adapters.ProcessorAssetLocationReconciliation:
		case adapters.ProcessorPersistence:
			needsPersistence = true
		default:
			result = append(result, processor)
		}
	}
	result = append(result, adapters.ProcessorAssetLocationReconciliation)
	if needsPersistence {
		result = append(result, adapters.ProcessorPersistence)
	}
	return result
}

func buildPostprocessorList(output scriptpkg.OutputSpec) []adapters.ProcessorName {
	var processors []adapters.ProcessorName
	extractEntities := output.ExtractEntities.AsBool()
	if strings.TrimSpace(output.TranslateTo) != "" {
		processors = append(processors, adapters.ProcessorTranslation)
	}
	if extractEntities {
		processors = append(processors, adapters.ProcessorClipSearch)
	}
	if output.GenerateMetadata.AsBool() {
		processors = append(processors, adapters.ProcessorMetadata)
	}
	processors = append(processors, adapters.ProcessorClipBindings)
	// Overlay-only runs never render a scene clip, so binding stock assets
	// would only acquire base-video input they cannot consume. Keep the stock
	// processor out of that plan entirely.
	if !output.Render.OverlaysOnly &&
		(output.StockEnabled == scriptpkg.ToggleEnabled || output.StockEnabled == scriptpkg.ToggleDisabled || len(output.StockBindings) > 0) {
		processors = append(processors, adapters.ProcessorStockBindings)
	}
	if extractEntities {
		// Entities is deliberately registered once, before provider search.
		// Re-running it here would rematerialize the narrative scenes after
		// clip_search has attached candidates, breaking segment identity and
		// orphaning provider candidates from the materialization stage.
		processors = append(processors, adapters.ProcessorInternetImages, adapters.ProcessorVidRushMaterialization)
	}
	// Scene/entity visuals are retrieved from the real-image pipeline above
	// (DuckDuckGo/catalog) and animated later by Chronon. Do not append the
	// legacy AI-image processor: it requires the retired Chrome/Python bridge.
	if output.VoiceoverEnabled.AsBool() {
		processors = append(processors, adapters.ProcessorVoiceover)
	}
	if output.SaveToDB {
		processors = append(processors, adapters.ProcessorPersistence)
	}
	return processors
}

// buildMediaRequirements is the single place where output toggles become
// acquisition requirements. A planner budget (ImagesPerScene) is copied into
// ImageFanout only when the generic scene-image lane is actually requested.
func buildMediaRequirements(item scriptpkg.GenerationItemV2) *scriptpkg.MediaRequirements {
	return scriptpkg.ResolveMediaRequirements(
		item.MediaMode,
		item.Output.GenerateSceneImages,
		item.ScriptParams.ImagesPerScene,
		item.OverlayCategories,
		item.MediaPlan.Extraction.EntityImages,
	)
}

func imageAcquisitionRequested(item scriptpkg.GenerationItemV2) bool {
	requirements := buildMediaRequirements(item)
	return requirements.SceneImages || requirements.EntityImages != scriptpkg.MediaRequirementDisabled
}

func removeProcessors(processors []adapters.ProcessorName, remove ...adapters.ProcessorName) []adapters.ProcessorName {
	blocked := make(map[adapters.ProcessorName]struct{}, len(remove))
	for _, name := range remove {
		blocked[name] = struct{}{}
	}
	out := make([]adapters.ProcessorName, 0, len(processors))
	for _, processor := range processors {
		if _, drop := blocked[processor]; drop {
			continue
		}
		out = append(out, processor)
	}
	return out
}

func ensureInlineClipArtifacts(processors []adapters.ProcessorName) []adapters.ProcessorName {
	// Voiceover is a resolved capability, not an implicit consequence of a
	// clip source. If enabled, buildPostprocessorList has already inserted
	// ProcessorVoiceover; this helper only guarantees clip-side artifacts.
	result := make([]adapters.ProcessorName, 0, len(processors)+1)
	persist := false
	for _, processor := range processors {
		switch processor {
		case adapters.ProcessorPersistence:
			persist = true
		default:
			result = append(result, processor)
		}
	}
	if persist {
		result = append(result, adapters.ProcessorPersistence)
	}
	return result
}

func ensureInlineClipArtifactsWithoutVoiceover(processors []adapters.ProcessorName) []adapters.ProcessorName {
	result := make([]adapters.ProcessorName, 0, len(processors)+1)
	persist := false
	for _, processor := range processors {
		switch processor {
		case adapters.ProcessorVoiceover:
		case adapters.ProcessorPersistence:
			persist = true
		default:
			result = append(result, processor)
		}
	}
	if persist {
		result = append(result, adapters.ProcessorPersistence)
	}
	return result
}

func buildEditorialPrompt(item scriptpkg.GenerationItemV2) string {
	var parts []string
	cleanSourceText := strings.TrimSpace(item.Source.SourceText)
	if item.Source.Topic != "" {
		parts = append(parts, "Topic: "+item.Source.Topic)
	}
	if cleanSourceText != "" {
		parts = append(parts, "Source text:\n"+cleanSourceText)
	}
	if guidelines := editorialGuidelines(item); guidelines != "" {
		parts = append(parts, "Guidelines:\n"+guidelines)
	}
	if item.ScriptParams.TargetWords > 0 {
		parts = append(parts, "Target words: "+strconv.Itoa(item.ScriptParams.TargetWords))
	}
	if item.ScriptParams.MinWords > 0 {
		parts = append(parts, "Min words: "+strconv.Itoa(item.ScriptParams.MinWords))
	}
	if item.Style != "" {
		parts = append(parts, "Style: "+item.Style)
	}
	if item.Language != "" {
		parts = append(parts, "Language: "+item.Language)
	}
	if item.Tone != "" {
		parts = append(parts, "Tone: "+item.Tone)
	}
	if item.ScriptParams.PromptVersion != "" {
		parts = append(parts, "Prompt version: "+item.ScriptParams.PromptVersion)
	}
	parts = append(parts, "Do not include raw URLs, hyperlinks, or source citations in the prose output.")
	return strings.Join(parts, "\n\n")
}

func editorialGuidelines(item scriptpkg.GenerationItemV2) string {
	seen := make(map[string]struct{}, 2)
	parts := make([]string, 0, 2)
	for _, raw := range []string{item.Source.Guidelines, item.ScriptParams.Guidelines} {
		guidelines := strings.TrimSpace(raw)
		if guidelines == "" {
			continue
		}
		if _, exists := seen[guidelines]; exists {
			continue
		}
		seen[guidelines] = struct{}{}
		parts = append(parts, guidelines)
	}
	return strings.Join(parts, "\n")
}
