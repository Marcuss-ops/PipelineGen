// Package scriptgeneration — builder.go is the canonical pure
// transformation layer that converts a validated request envelope
// into a typed GenerateRequest.
//
// Verdetto invariant:
//
//	func BuildGenerateRequest(env *GenerationEnvelopeV2, idempotencyKey string) (GenerateRequest, error)
//
// Zero I/O — no network, no database, no Google Drive. The builder
// is demoted from the original ingress registry which called
// TranslateScenes inline.
//
// The canonical caller is the HTTP handler (HandlerGenerate) which
// previously built a SubmitRequest directly from the envelope. After
// this change the handler calls:
//
//	req, err := scriptgeneration.BuildGenerateRequest(env, idempotencyKey)
//	// then: svc.Start(ctx, req)
//
// No Ollama, no Drive. Pure field mapping only.
package scriptgeneration

import (
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/channelprofile"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlayplan"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"log"
	"strings"
)

// BuildGenerateRequest is the sole canonical builder for
// GenerateRequest. It accepts a validated GenerationEnvelopeV2
// and produces the domain-level request with zero side effects.
//
// Verdetto rules:
//   - NO translation.TranslateScenes(ctx, ...)
//   - NO Ollama, NO database, NO Drive
//   - Returns only struct-literal construction + field mapping
//
// Source of truth: the first item in the envelope defines the
// primary generation parameters. Multi-item envelopes are treated
// as batch — the primary item configures the top-level parameters
// and each item is handled independently downstream.
func BuildGenerateRequest(env *scriptpkg.GenerationEnvelopeV2, idempotencyKey string) (contract.GenerateRequest, error) {
	if env == nil {
		return contract.GenerateRequest{}, fmt.Errorf("scriptgeneration: envelope is nil")
	}
	if len(env.Items) == 0 {
		return contract.GenerateRequest{}, fmt.Errorf("scriptgeneration: envelope has no items")
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	idempotencyKeySource := "explicit"
	if idempotencyKey == "" {
		primary := env.Items[0]
		episodeID := scriptpkg.EpisodeID(primary.Project, primary.ID)
		revision := scriptpkg.NormalizeEpisodeRevision(primary.EpisodeRevision)
		if derived := scriptpkg.EpisodeIdempotencyKey(episodeID, revision, digest.SHA256Bytes([]byte(primary.ID+"|"+primary.Title+"|"+primary.Source.Topic+"|"+primary.Source.SourceText)), scriptpkg.NormalizeAttemptKind("", revision), 1); derived != "" {
			idempotencyKey = derived
			idempotencyKeySource = "episode"
		} else {
			return contract.GenerateRequest{}, fmt.Errorf("scriptgeneration: idempotency key is required when the item has no episode identity")
		}
	}
	item, err := normalizeBuilderItem(env, idempotencyKey)
	if err != nil {
		return contract.GenerateRequest{}, err
	}
	if err := promoteFinalJobVisualSlots(env, &item); err != nil {
		return contract.GenerateRequest{}, err
	}
	// Publishing intent is validated at the ingress, before translation, media
	// resolution and TTS: a destination the catalog cannot resolve would only
	// fail after the render had already been paid for.
	if err := validateBuilderPublishingIntent(env, item); err != nil {
		return contract.GenerateRequest{}, err
	}
	// The chapter directive is validated here, once, against the shared
	// `editorial_composition.v1` chapter rules: the worker re-checks it, but a
	// payload the contract rejects never reaches a run.
	if err := overlayplan.ValidateChapterOverlay(item.ChapterOverlay); err != nil {
		return contract.GenerateRequest{}, err
	}
	// SSOT: output.render.watermark / output.render.subtitles are the only
	// spellings. The legacy top-level output.watermark/output.subtitles
	// compatibility blocks were removed; requests carrying them fail at the
	// schema boundary instead of silently merging two sources of truth.

	source := buildBuilderSource(item)
	languages, sourceLang, err := resolveBuilderTranslation(item)
	if err != nil {
		return contract.GenerateRequest{}, err
	}
	generateTimeline, audio, err := resolveBuilderAudio(item, languages, sourceLang)
	if err != nil {
		return contract.GenerateRequest{}, err
	}
	mapCfg, err := resolveBuilderMapConfig(item)
	if err != nil {
		return contract.GenerateRequest{}, err
	}
	req := buildGenerateRequestCore(item, env, idempotencyKey, source, languages, sourceLang, mapCfg)
	req.IdempotencyKeySource = idempotencyKeySource
	req.GenerationItemID = strings.TrimSpace(item.ID)
	req.EpisodeID = scriptpkg.EpisodeID(item.Project, item.ID)
	req.EpisodeRevision = scriptpkg.NormalizeEpisodeRevision(item.EpisodeRevision)
	req.AttemptKind = scriptpkg.NormalizeAttemptKind(req.AttemptKind, req.EpisodeRevision)
	if req.AttemptNumber < 1 {
		req.AttemptNumber = 1
	}
	// Targeted invalidation scope "assets" refreshes only the media bindings
	// (catalog/stock lookup), not the whole pipeline: script and TTS checkpoints
	// stay valid. ForceRefresh remains the explicit global switch.
	if req.Invalidates(scriptpkg.InvalidationScopeAssets) {
		req.MediaPlan.ForceRefreshAssets = true
	}
	applyBuilderOutput(&req, item, generateTimeline, audio)
	req.ScriptParams.Segments = scriptpkg.CloneScriptSegments(item.ScriptParams.Segments)
	// Channel profile: curated per-channel defaults for the choices this
	// request left BLANK (subtitles, watermark, overlay style, SFX, mix
	// policy, phrase-motion pool). Applied BEFORE the editing asset policy so
	// the policy can still fill whatever the profile — like the caller — left
	// unset. An unknown/empty channel is a no-op: profiles are curated, not a
	// closed vocabulary.
	if profile, ok := channelprofile.Lookup(item.ChannelID); ok {
		if err := ApplyChannelProfile(&req, profile); err != nil {
			return contract.GenerateRequest{}, fmt.Errorf("scriptgeneration: apply channel profile: %w", err)
		}
	}
	// Background centralizzato ON (Intro V2): the canonical editorial
	// selection policy fills the assets the caller left blank (background
	// plate, BGM in COMBINED_TIMELINE). It NEVER overrides a
	// caller-provided selection — an explicit mode (including "none") is
	// preserved — so this is a pure default-fill at the single ingress
	// point both job handlers share.
	if err := ApplyEditingAssetPolicy(&req, mediaregistry.DefaultEditingAssetsPolicy()); err != nil {
		return contract.GenerateRequest{}, fmt.Errorf("scriptgeneration: apply editing asset policy: %w", err)
	}
	// Every request carries the certified entity-image and caption pools. The
	// Rust planner rejects an admitted entity image or caption when these pools
	// are empty; an omitted pool means "automatic rotation", not "no motion",
	// so resolve them once here instead of failing after script, translation
	// and voiceover work.
	req.EntityImageMotions = resolveEntityImageMotionPool(req.EntityImageMotions)
	req.EntityCaptionMotions = resolveEntityCaptionMotionPool(req.EntityCaptionMotions)
	// Three knobs describe the same generic-image lane: output.generate_scene_images,
	// script_params.images_per_scene and max_image_overlays. Resolve them once so a
	// payload cannot say "disabled" twice and still arm the lane through a stale
	// budget (CFG-05).
	normalizeImageToggleCoherence(&req)
	return req, nil
}

// buildGenerateRequestCore projects the identity, source, media and overlay
// fields. Output/audio fields are applied by applyBuilderOutput.
func buildGenerateRequestCore(item scriptpkg.GenerationItemV2, env *scriptpkg.GenerationEnvelopeV2, idempotencyKey string, source contract.Source, languages []contract.Language, sourceLang contract.Language, mapCfg builderMapConfig) contract.GenerateRequest {
	mediaPlan := item.MediaPlan.Clone()
	// The run-level ceiling governs both generic scene photos and the distinct
	// entity portraits bound during media resolution.
	mediaPlan.Extraction.EntityImages.MaxImageOverlays = item.MaxImageOverlays
	req := contract.GenerateRequest{
		Model:                          item.Model,
		TranslationProvider:            strings.ToLower(strings.TrimSpace(item.Translation.Provider)),
		TranslationModel:               strings.TrimSpace(item.Translation.Model),
		TranslationConcurrency:         item.Translation.Concurrency,
		Tone:                           item.Tone,
		Style:                          item.Style,
		Render:                         item.Output.Render,
		SkipScriptJSONDrivePublication: resolveScriptJSONDrivePublication(item.Output),
		PublishScriptJSONToDrive:       item.Output.PublishScriptJSONToDrive,
		PublishFinalAudioToDrive:       item.Output.PublishFinalAudioToDrive,
		PublishFinalVideoToDrive:       item.Output.PublishFinalVideoToDrive,
		Delivery:                       item.Output.Delivery,
		GenerateMetadata:               item.Output.GenerateMetadata,
		OverlayBackground:              item.OverlayBackground,
		OverlayStyle:                   item.OverlayStyle,
		MapType:                        mapCfg.typ,
		MapCameraAnimation:             mapCfg.camera,
		MapLabelAnimation:              mapCfg.label,
		MapAnimation:                   mapCfg.animation,
		MapLevel:                       mapCfg.level,
		MapPresentation:                mapCfg.presentation,
		ShortPhraseMotion:              strings.TrimSpace(item.ShortPhraseMotion),
		PhraseMotionFamily:             item.PhraseMotionFamily,
		ChapterOverlay:                 item.ChapterOverlay,
		EditorialBulletStyles:          append([]scriptpkg.EditorialBulletStyle(nil), item.EditorialBulletStyles...),
		DateMotionFamily:               item.DateMotionFamily,
		MetricMotionFamily:             item.MetricMotionFamily,
		MotionSeed:                     strings.TrimSpace(item.MotionSeed),
		ImageMotions:                   append([]string(nil), item.ImageMotions...),
		ImageWithTextMotions:           append([]string(nil), item.ImageWithTextMotions...),
		EntityImageMotions:             append([]string(nil), item.EntityImageMotions...),
		EntityCaptionMotions:           append([]string(nil), item.EntityCaptionMotions...),
		RandomLightLeakOnClipStart:     item.RandomLightLeakOnClipStart,
		ClipEffects:                    item.ClipEffects,
		ClipSilenceEdges:               item.ClipSilenceEdges,
		RandomLightLeakOnOverlayStart:  item.RandomLightLeakOnOverlayStart,
		RandomLightLeakOnOverlayEnd:    item.RandomLightLeakOnOverlayEnd,
		RandomImageEffects:             item.RandomImageEffects,
		MaxPhraseOverlays:              item.MaxPhraseOverlays,
		MaxPhrasesPerScene:             item.MaxPhrasesPerScene,
		MaxShortPhrasesPerScene:        item.MaxShortPhrasesPerScene,
		MaxLongPhrasesPerScene:         item.MaxLongPhrasesPerScene,
		PhraseMotionFamilyPolicy:       strings.TrimSpace(item.PhraseMotionFamilyPolicy),
		MaxOverlaysPerScene:            item.MaxOverlaysPerScene,
		MapsOnly:                       item.MapsOnly,
		MaxMapOverlays:                 item.MaxMapOverlays,
		MaxImageOverlays:               item.MaxImageOverlays,
		EditorialGatePolicy:            strings.ToLower(strings.TrimSpace(item.EditorialGatePolicy)),
		EditorialAcceptanceProfile:     strings.ToLower(strings.TrimSpace(item.EditorialAcceptanceProfile)),
		MinVisualMomentsPerScene:       item.MinVisualMomentsPerScene,
		EditorialDensity:               strings.TrimSpace(item.EditorialDensity),
		AnimationCounts:                cloneAnimationCounts(item.AnimationCounts),
		AnimationContractVersion:       item.AnimationContractVersion,
		AnimationDirectives:            append([]scriptpkg.AnimationDirective(nil), item.AnimationDirectives...),
		OverlayGroupLimits:             cloneOverlayGroupLimits(item.OverlayGroupLimits),
		EntityStyleID:                  strings.TrimSpace(item.EntityStyleID),
		DisableNumberOverlays:          item.DisableNumberOverlays,
		DisableRecapOverlays:           item.DisableRecapOverlays,
		DisableChartOverlays:           item.DisableChartOverlays,
		DisableEditorialOverlays:       item.DisableEditorialOverlays,
		DisableEditorialEnrichment:     item.DisableEditorialEnrichment,
		EnableCharts:                   item.EnableCharts,
		EnableEditorialCompositions:    item.EnableEditorialCompositions,
		HeavyPhrasePriority:            item.HeavyPhrasePriority,
		OverlayCategories:              scriptpkg.CloneOverlayCategories(item.OverlayCategories),
		OverlayImages:                  append([]scriptpkg.OverlayImageAsset(nil), item.OverlayImages...),
		IdempotencyKey:                 idempotencyKey,
		ForceRefresh:                   env.ForceRefresh,
		InvalidationScope:              append([]string(nil), env.InvalidationScope...),
		// One flag at the envelope and one in the durable request. Language
		// fan-out children set FinalJob directly; there is no second
		// "force remote" spelling for the same Master handoff.
		FinalJob:                        env.FinalJob,
		AllowScriptOverlap:              env.AllowScriptOverlap,
		ScriptOverlapAuthorization:      cloneScriptOverlapAuthorization(env.ScriptOverlapAuthorization),
		PublishingTargets:               clonePublishingTargets(env.PublishingTargets),
		PublicationMetadata:             clonePublicationMetadata(env.PublicationMetadata),
		Source:                          source,
		MediaMode:                       item.MediaMode,
		AllowOriginalSourceClipFallback: item.AllowOriginalSourceClipFallback,
		StockBindings:                   append([]scriptpkg.StockBindingInput(nil), item.Output.StockBindings...),
		ScriptParams:                    item.ScriptParams,
		MediaPlan:                       mediaPlan,
		ExtractEntities:                 item.Output.ExtractEntities,
		GenerateSceneImages:             item.Output.GenerateSceneImages,
		SourceLanguage:                  sourceLang,
		Languages:                       languages,
		ChannelID:                       item.ChannelID,
	}
	return req
}

// applyBuilderOutput projects the output, project, documentation and audio
// fields onto the request built from the envelope item.
func applyBuilderOutput(req *contract.GenerateRequest, item scriptpkg.GenerationItemV2, generateTimeline bool, audio builderAudioIntent) {
	req.GenerateTimeline = generateTimeline
	req.Timing = audio.timing
	req.VoiceoverLanguages = audio.voiceoverLanguages
	req.Docs = item.Docs
	req.DocsEnabled = item.Docs.Enabled
	req.SaveToDB = item.Output.SaveToDB
	req.Title = item.Title
	req.Intro = scriptpkg.CloneFixedSection(item.Intro)
	req.Outro = scriptpkg.CloneFixedSection(item.Outro)
	req.Project = item.Project
	req.OutputName = item.Title
	req.VoiceoverFolderID = item.Output.VoiceoverFolderID
	req.TTSRate = item.Output.TTSRate
	req.Audio = audio.mode
	req.MixPolicy = audio.mixPolicy
	req.BackgroundMusic = audio.backgroundMusic
	req.SoundEffects = audio.soundEffects
	req.ClipStartSoundEffects = audio.clipStartSoundEffects
	req.RandomSFXOnClipStart = audio.randomSFXOnClipStart
	req.RandomSFXOnImageOverlay = audio.randomSFXOnImageOverlay
	req.RandomSFXOnPhraseOverlay = audio.randomSFXOnPhraseOverlay
	req.OverlaySFXMode = audio.overlaySFXMode
	req.TypingSoundMode = audio.typingSoundMode
	req.TypingSoundAssetID = audio.typingSoundAssetID
	req.TypingSoundGainDB = audio.typingSoundGainDB
	req.TypingSoundMinGapMS = audio.typingSoundMinGapMS
	req.TypingSoundMaxTicksSec = audio.typingSoundMaxTicksSec
	req.OverlayGroupSFX = audio.overlayGroupSFX
}

// normalizeImageToggleCoherence turns the explicit "no scene images" pair into
// a zero budget. The entity-image lane is independent and keeps its budget.
// A single disabled knob is not enough: the payload contract treats an omitted
// value as "keep the certified default", so only both-at-once is an opt-out.
func normalizeImageToggleCoherence(req *contract.GenerateRequest) {
	if req == nil || req.GenerateSceneImages != scriptpkg.ToggleDisabled || req.ScriptParams.ImagesPerScene != 0 {
		return
	}
	if req.MediaPlan.Extraction.EntityImages.Enabled || req.MediaPlan.Extraction.EntityImageSurfaceEnabled() {
		return
	}
	if req.MaxImageOverlays <= 0 {
		return
	}
	log.Printf("scriptgeneration: output.generate_scene_images=disabled and script_params.images_per_scene=0; clearing max_image_overlays=%d for the generic image lane", req.MaxImageOverlays)
	req.MaxImageOverlays = 0
}

// defaultRenderSubfolderName returns the run-scoped Drive folder used when the
// caller did not name one. The idempotency-key suffix keeps two submissions of
// the same title in separate folders, while a retry of the same submission
// (same key) reuses its folder. Explicit caller folders are never rewritten.
func defaultRenderSubfolderName(title, topic, idempotencyKey string) string {
	base := strings.TrimSpace(title)
	if base == "" {
		base = strings.TrimSpace(topic)
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		return base
	}
	// Digest SSOT: kernel/digest owns the algorithm (godlike/06); the first
	// four bytes of the SHA-256 stay byte-identical to the retired inline call.
	suffix := digest.SHA256String(key)[:8]
	if base == "" {
		return "run-" + suffix
	}
	return base + "-" + suffix
}

// ── Editorial asset SELECTION policy application ──────────────────────────
//
// The catalogs own WHICH editorial assets exist
// (internal/capabilities/mediaregistry); the policy owns WHICH of them a job
// picks when it does not name one. ApplyEditingAssetPolicy is the integration
// seam between the two: the pipeline decides WHEN to opt in, the policy decides
// WHAT is selected.
//
// This lives beside the builder because it is the same pure, zero-I/O request
// transformation surface: it mutates only the in-memory GenerateRequest.
