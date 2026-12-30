package scriptgeneration

import (
	"fmt"
	"sort"
	"strings"

	audiocap "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// promoteFinalJobVisualSlots turns a manual intro into a fixed media section
// before generation. Post-segment clips remain timeline placement metadata:
// the final-job builder resolves and appends them after narration generation.
func promoteFinalJobVisualSlots(env *scriptpkg.GenerationEnvelopeV2, item *scriptpkg.GenerationItemV2) error {
	if env == nil || item == nil || !env.FinalJob {
		return nil
	}
	if item.Intro == nil && item.MediaPlan.Intro != nil && strings.EqualFold(strings.TrimSpace(string(item.MediaPlan.Intro.Mode)), "manual") && len(item.MediaPlan.Intro.Clips) > 0 {
		clips := append([]mediadomain.VisualClip(nil), item.MediaPlan.Intro.Clips...)
		sort.SliceStable(clips, func(i, j int) bool {
			if clips[i].Position == nil {
				return false
			}
			if clips[j].Position == nil {
				return true
			}
			return *clips[i].Position < *clips[j].Position
		})
		first := clips[0]
		// duration_ms == 0 means "the whole clip": the catalog duration fills
		// the window in the fixed-media resolver (requested window 0 is the
		// complete-clip sentinel). Requiring a hand-copied duration was how
		// 14000ms ended up on a 17s clip (ticket 16, P0-2).
		if strings.TrimSpace(first.AssetID) == "" || first.DurationMs < 0 || first.StartMs < 0 {
			return fmt.Errorf("final_job media_plan.intro manual clips require asset_id, duration_ms >= 0, and non-negative start_ms")
		}
		ids := make([]string, 0, len(clips))
		for _, clip := range clips {
			if strings.TrimSpace(clip.AssetID) == "" || clip.DurationMs != first.DurationMs || clip.StartMs != first.StartMs {
				return fmt.Errorf("final_job media_plan.intro manual clips must share a source window so ClipRender can certify the ordered fixed section")
			}
			ids = append(ids, strings.TrimSpace(clip.AssetID))
		}
		// A zero window stays zero: the fixed-media resolver then uses the
		// catalog duration instead of a null [start,start) window.
		sourceOutMS := int64(0)
		if first.DurationMs > 0 {
			sourceOutMS = first.StartMs + first.DurationMs
		}
		item.Intro = &scriptpkg.FixedSection{
			ClipIDs: ids,
			Title:   strings.TrimSpace(item.MediaPlan.Intro.Goal),
			Playback: scriptpkg.FixedPlaybackPolicy{
				AudioMode:   finalJobVisualSlotAudioMode(ids),
				SourceInMS:  first.StartMs,
				SourceOutMS: sourceOutMS,
				UseFullClip: first.DurationMs == 0,
			},
		}
		item.MediaPlan.Intro = nil
	}
	// Keep post_segments as timeline placement instructions. They are consumed by
	// finaljob.appendSegments after narration is generated; projecting them into
	// ScriptParams.Segments makes source_text_verbatim treat visual cutaways as
	// authored narration and fail when those synthetic segments have no text.
	return nil
}

// Fixed visual slots use their source audio by default. Their audio bytes are
// resolved through the same canonical materializer as other clip audio,
// including its content-addressed object-store fallback for ClipRender assets.
func finalJobVisualSlotAudioMode(ids []string) scriptpkg.FixedPlaybackAudioMode {
	return scriptpkg.FixedPlaybackOriginalClip
}

// normalizeBuilderItem validates the envelope shape and applies the input
// normalizations that must happen before any field is projected.
func normalizeBuilderItem(env *scriptpkg.GenerationEnvelopeV2, idempotencyKey string) (scriptpkg.GenerationItemV2, error) {
	if env == nil {
		return scriptpkg.GenerationItemV2{}, fmt.Errorf("scriptgeneration: envelope is nil")
	}
	if len(env.Items) == 0 {
		return scriptpkg.GenerationItemV2{}, fmt.Errorf("scriptgeneration: envelope has no items")
	}
	item := env.Items[0]
	// Project canonical envelope/output owners into internal execution fields.
	// The nested V2 spellings remain decode tombstones for actionable ingress
	// errors, but they never select runtime behavior.
	item.ScriptParams.ForceRefresh = env.ForceRefresh
	item.ScriptParams.VoiceoverGroup = strings.TrimSpace(item.Output.VoiceoverGroup)
	// A job that does not pin a motion seed still rotates its automatic
	// animations. The idempotency key is the job identity: retries of the same
	// job reuse it (so a replay is identical), while a new submission gets a
	// new key and therefore a new creative seed. An explicit payload seed
	// remains authoritative, and an empty key keeps the historical
	// plan/video/project-derived default.
	if strings.TrimSpace(item.MotionSeed) == "" {
		item.MotionSeed = strings.TrimSpace(idempotencyKey)
	}
	// Envelope-level force refresh is authoritative across every cache layer,
	// not only the job/idempotency boundary.
	if env.ForceRefresh {
		item.ScriptParams.ForceRefresh = true
		item.Source.ForceRefresh = true
		item.MediaPlan.ForceRefreshAssets = true
		item.MediaPlan.ForceRefreshExtraction = true
		item.MediaPlan.ForceRefreshBindings = true
	}
	// Rendered clips are grouped under the generated script name. The default
	// is run-scoped so two submissions with the same title never publish into
	// one folder; an explicit caller folder remains authoritative.
	if strings.TrimSpace(item.Output.Render.DriveSubfolderName) == "" && !item.Output.Render.DriveRootOnly {
		item.Output.Render.DriveSubfolderName = defaultRenderSubfolderName(item.Title, item.Source.Topic, idempotencyKey)
	}
	if err := resolveBackgroundReference(&item.Output.Render); err != nil {
		return scriptpkg.GenerationItemV2{}, fmt.Errorf("scriptgeneration: resolve render background: %w", err)
	}
	item.Output.Render.Normalize()
	// output.drive_folder_id is the job's explicit artifact root. Keep it
	// connected to the render contract as well.
	if strings.TrimSpace(item.Output.Render.DriveFolderID) == "" {
		item.Output.Render.DriveFolderID = item.Output.DriveFolderID
	}
	return item, nil
}

// resolveBuilderTranslation validates the translation contract and resolves
// the deduplicated target languages plus the source language.
func resolveBuilderTranslation(item scriptpkg.GenerationItemV2) ([]contract.Language, contract.Language, error) {
	provider := strings.ToLower(strings.TrimSpace(item.Translation.Provider))
	if provider != "" && provider != "ollama" && provider != "argos" {
		return nil, "", fmt.Errorf("scriptgeneration: unsupported translation provider %q", item.Translation.Provider)
	}
	if item.Translation.Concurrency < 0 || item.Translation.Concurrency > 16 {
		return nil, "", fmt.Errorf("scriptgeneration: translation concurrency must be between 0 and 16")
	}
	languages := make([]contract.Language, 0, len(item.Output.Languages))
	seenLanguages := make(map[contract.Language]struct{}, len(item.Output.Languages))
	for _, raw := range item.Output.Languages {
		lang := contract.Language(strings.TrimSpace(raw))
		if lang == "" {
			continue
		}
		if _, exists := seenLanguages[lang]; exists {
			return nil, "", fmt.Errorf("scriptgeneration: output.languages repeats %q", lang)
		}
		seenLanguages[lang] = struct{}{}
		languages = append(languages, lang)
	}
	sourceLang := contract.Language(strings.TrimSpace(item.Language))
	if sourceLang == "" {
		sourceLang = "en"
	}
	if provider != "" {
		hasTarget := false
		for _, lang := range languages {
			if lang != sourceLang {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			return nil, "", fmt.Errorf("scriptgeneration: translation provider %q is configured but output.languages has no target different from source language %q; add the target language or remove translation.provider", provider, sourceLang)
		}
	}
	return languages, sourceLang, nil
}

// buildBuilderSource projects SourceSpec into the durable source contract.
func buildBuilderSource(item scriptpkg.GenerationItemV2) contract.Source {
	return contract.Source{
		Type:               contract.SourceType(item.Source.Type),
		Topic:              item.Source.Topic,
		SourceText:         item.Source.SourceText,
		Guidelines:         item.Source.Guidelines,
		ClipIDs:            copyStrings(item.Source.ClipIDs),
		NumClips:           item.Source.NumClips,
		Query:              item.Source.Query,
		MaxClips:           item.Source.MaxClips,
		MinCoverage:        item.Source.MinCoverage,
		MinQualityScore:    cloneFloat64(item.Source.MinQualityScore),
		MinTranscriptWords: cloneInt(item.Source.MinTranscriptWords),
		TranscriptPolicy:   item.Source.TranscriptPolicy,
		OrderingStrategy:   item.Source.OrderingStrategy,
		GroundingPolicy:    item.Source.GroundingPolicy,
		FallbackPolicy:     item.Source.FallbackPolicy,
		ForceRefresh:       item.Source.ForceRefresh,
		Search:             item.Source.Search,
		AllowTextOnly:      item.Source.AllowTextOnly,
		SourceFilter:       item.Source.SourceFilter,
		MediaTypeFilter:    item.Source.MediaTypeFilter,
		CachePolicy:        item.Source.CachePolicy,
		Research:           item.Source.Research,
	}
}

// builderAudioIntent is the validated audio projection consumed by the
// request builder.
type builderAudioIntent struct {
	mode                     audiocap.AudioMode
	timing                   *audiocap.TimingRequest
	mixPolicy                audiocap.AudioMixPolicy
	backgroundMusic          []scriptpkg.BackgroundMusicIntent
	soundEffects             []scriptpkg.SoundEffectIntent
	clipStartSoundEffects    []scriptpkg.ClipStartSoundEffectIntent
	overlaySFXMode           string
	typingSoundMode          string
	typingSoundAssetID       string
	typingSoundGainDB        *float64
	typingSoundMinGapMS      int64
	typingSoundMaxTicksSec   int
	randomSFXOnClipStart     bool
	randomSFXOnImageOverlay  bool
	randomSFXOnPhraseOverlay bool
	overlayGroupSFX          map[string]scriptpkg.GroupSFXPolicy
	voiceoverLanguages       []contract.Language
}

// resolveBuilderAudio validates the canonical item.audio intent.
func resolveBuilderAudio(item scriptpkg.GenerationItemV2, languages []contract.Language, sourceLang contract.Language) (bool, builderAudioIntent, error) {
	audioModeInput := item.Audio.Mode
	timing := item.Audio.Timing
	mixPolicy := item.Audio.MixPolicy
	backgroundMusic := item.Audio.BackgroundMusic
	soundEffects := item.Audio.SoundEffects
	clipStartSoundEffects := item.Audio.ClipStartSoundEffects
	overlayGroupSFX := item.Audio.OverlayGroupSFX
	overlaySFXMode := strings.ToLower(strings.TrimSpace(item.Audio.OverlaySFX))
	typingSoundMode := strings.ToLower(strings.TrimSpace(item.Audio.TypingSound))
	typingSoundAssetID := strings.TrimSpace(item.Audio.TypingSoundAssetID)
	typingSoundGainDB := item.Audio.TypingSoundGainDB
	typingSoundMinGapMS := item.Audio.TypingSoundMinGapMS
	typingSoundMaxTicksSec := item.Audio.TypingSoundMaxTicksSec
	voiceoverLanguages := item.Audio.VoiceoverLanguages
	randomSFXOnClipStart := item.Audio.RandomSFXOnClipStart
	randomSFXOnImageOverlay := item.Audio.RandomSFXOnImageOverlay
	randomSFXOnPhraseOverlay := item.Audio.RandomSFXOnPhraseOverlay
	hasAudioIntents := len(backgroundMusic) > 0 || len(soundEffects) > 0 || len(clipStartSoundEffects) > 0 ||
		randomSFXOnClipStart || randomSFXOnImageOverlay || randomSFXOnPhraseOverlay || len(overlayGroupSFX) > 0
	if strings.TrimSpace(audioModeInput) == "" && hasAudioIntents {
		// An explicitly selected SFX/BGM block must produce a compiled final
		// audio track. When the caller omitted the mode, select that lane here;
		// otherwise the runner's NONE/CHUNKED path would accept and then omit
		// the effects from the delivered audio.
		audioModeInput = string(audiocap.AudioModeCombinedTimeline)
	}
	audioMode, err := audiocap.ResolveAudioMode(audiocap.AudioMode(audioModeInput), item.Output.VoiceoverEnabled.AsBool())
	if err != nil {
		return false, builderAudioIntent{}, fmt.Errorf("scriptgeneration: %w", err)
	}
	if hasAudioIntents && audioMode != audiocap.AudioModeCombinedTimeline {
		return false, builderAudioIntent{}, fmt.Errorf("scriptgeneration: audio sound effects and music require audio.mode=COMBINED_TIMELINE; got %q", audioMode)
	}
	needsVoiceover := audioMode == audiocap.AudioModeChunkedVoiceover || audioMode == audiocap.AudioModeCombinedTimeline
	if needsVoiceover && strings.TrimSpace(item.Project) == "" {
		return false, builderAudioIntent{}, fmt.Errorf("%w: voiceover publishing requires a resolved Project", ErrProjectRequired)
	}
	if needsVoiceover && voiceoverLanguages != nil {
		if len(voiceoverLanguages) == 0 {
			return false, builderAudioIntent{}, fmt.Errorf("scriptgeneration: audio.voiceover_languages must not be empty when audio is enabled")
		}
		allowed := make(map[string]struct{}, len(languages)+1)
		allowed[string(sourceLang)] = struct{}{}
		for _, lang := range languages {
			allowed[string(lang)] = struct{}{}
		}
		for _, lang := range voiceoverLanguages {
			if _, ok := allowed[lang]; !ok {
				return false, builderAudioIntent{}, fmt.Errorf("scriptgeneration: audio.voiceover_languages entry %q must be the source language or included in output.languages", lang)
			}
		}
	}
	return item.Output.GenerateTimeline, builderAudioIntent{
		mode:                     audioMode,
		timing:                   timing,
		mixPolicy:                mixPolicy,
		backgroundMusic:          backgroundMusic,
		soundEffects:             soundEffects,
		clipStartSoundEffects:    clipStartSoundEffects,
		randomSFXOnClipStart:     randomSFXOnClipStart,
		randomSFXOnImageOverlay:  randomSFXOnImageOverlay,
		randomSFXOnPhraseOverlay: randomSFXOnPhraseOverlay,
		overlaySFXMode:           overlaySFXMode,
		typingSoundMode:          typingSoundMode,
		typingSoundAssetID:       typingSoundAssetID,
		typingSoundGainDB:        typingSoundGainDB,
		typingSoundMinGapMS:      typingSoundMinGapMS,
		typingSoundMaxTicksSec:   typingSoundMaxTicksSec,
		overlayGroupSFX:          overlayGroupSFX,
		voiceoverLanguages:       toLanguages(voiceoverLanguages),
	}, nil
}

// builderMapConfig is the resolved map presentation and composition.
type builderMapConfig struct {
	typ, camera, label, animation, level string
	presentation                         *scriptpkg.MapPresentation
}

// resolveBuilderMapConfig resolves the single map_presentation contract and
// rejects mixed legacy spellings instead of guessing a winner.
func resolveBuilderMapConfig(item scriptpkg.GenerationItemV2) (builderMapConfig, error) {
	cfg := builderMapConfig{animation: item.MapAnimation}
	if item.MapPresentation == nil {
		return cfg, nil
	}
	if strings.TrimSpace(cfg.animation) != "" {
		return builderMapConfig{}, fmt.Errorf("scriptgeneration: map_presentation and map_animation cannot both select a map composition")
	}
	spec := *item.MapPresentation
	if err := resolveMapPresentationPresetSpec(&spec); err != nil {
		return builderMapConfig{}, fmt.Errorf("scriptgeneration: %w", err)
	}
	resolved, err := spec.Normalize()
	if err != nil {
		return builderMapConfig{}, fmt.Errorf("scriptgeneration: %w", err)
	}
	if len(resolved.AnimationPool) == 0 {
		resolved.AnimationPool = capabilityoverlay.MapCompositionRandomPool()
	}
	if len(resolved.StylePool) == 0 {
		resolved.StylePool = capabilityoverlay.NativeMapBasemapPool()
	}
	if err := validateMapPresentationPools(resolved); err != nil {
		return builderMapConfig{}, fmt.Errorf("scriptgeneration: %w", err)
	}
	cfg.presentation = &resolved
	cfg.typ = resolved.Style
	cfg.level = resolved.Level
	cfg.label = "none"
	cfg.animation = resolved.Animation
	if resolved.Camera != "auto" {
		cfg.camera = resolved.Camera
	}
	return cfg, nil
}

// resolveScriptJSONDrivePublication answers the ONE question the persistence
// layer asks: must script.json be skipped on Drive? An explicit legacy
// skip_script_json_drive_publication wins (backward compatibility with payloads
// that wrote `false` to mean "publish"); otherwise the artifact is local-only
// unless the caller opted in with publish_script_json_to_drive.
func resolveScriptJSONDrivePublication(output scriptpkg.OutputSpec) *bool {
	if output.SkipScriptJSONDrivePublication != nil {
		explicit := *output.SkipScriptJSONDrivePublication
		return &explicit
	}
	skip := !output.PublishScriptJSONToDrive
	return &skip
}

// clonePublishingTargets deep-copies the envelope selection so a run never
// aliases the caller's slice: language fan-out children are built from the same
// envelope and must not observe each other's mutations.
func clonePublishingTargets(targets []scriptpkg.PublishingTarget) []scriptpkg.PublishingTarget {
	if len(targets) == 0 {
		return nil
	}
	return append([]scriptpkg.PublishingTarget(nil), targets...)
}

// clonePublicationMetadata copies the metadata block, including its tag slice,
// for the same reason.
func clonePublicationMetadata(metadata *scriptpkg.PublicationMetadata) *scriptpkg.PublicationMetadata {
	if metadata == nil {
		return nil
	}
	cloned := *metadata
	cloned.Tags = append([]string(nil), metadata.Tags...)
	return &cloned
}

func cloneScriptOverlapAuthorization(in *scriptpkg.ScriptOverlapAuthorization) *scriptpkg.ScriptOverlapAuthorization {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}
