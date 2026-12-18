package config

// DefaultSeparateItemRenderWorkers is the certified fallback width for the
// per-item overlay render queue. Keep the struct-tag default pinned to this
// value by TestScriptsSeparateItemRenderWorkersResolution.
const DefaultSeparateItemRenderWorkers = 4

// ScriptCapabilityConfig gates the ScriptFlow module wiring. In production
// (DeliveryInsecureDev=false) a required dependency that is missing aborts
// the boot. In development mode the module is disabled explicitly and no
// route is registered.
type ScriptCapabilityConfig struct {
	// Enabled turns the ScriptFlow module on. Default true so existing
	// deployments keep working; set to false to disable explicitly.
	Enabled bool `yaml:"enabled" env:"VELOX_SCRIPTS_CAPABILITY_ENABLED" default:"true"`

	// RequireAI makes a non-nil AI bundle (ScriptEngine) mandatory.
	RequireAI bool `yaml:"require_ai" env:"VELOX_SCRIPTS_REQUIRE_AI" default:"true"`

	// RequireDrive makes a non-nil Drive bundle mandatory.
	RequireDrive bool `yaml:"require_drive" env:"VELOX_SCRIPTS_REQUIRE_DRIVE" default:"true"`

	// RequireDatabase makes a non-nil SQLite DB mandatory. When false,
	// the script-generation run repository is skipped, but routes that
	// depend on it may return errors at runtime.
	RequireDatabase bool `yaml:"require_database" env:"VELOX_SCRIPTS_REQUIRE_DATABASE" default:"true"`
}

// ScriptsConfig holds tunables for the unified script generation endpoints
// (POST /api/script/generate and batch generation).
//
// Why centralize these here:
//   - Batch web search concurrency and chapter generation concurrency were
//     previously hard-coded as `make(chan struct{}, 4)` and `make(chan
//     struct{}, 3)` inside batch_websearch.go / batch_chapters.go. Operators
//     had to recompile to tune them for their Ollama / SearXNG latency.
//
// Defaults match the previous hard-coded values to preserve behavior.
type ScriptsConfig struct {
	// AudioRenderOverlap allows independent localized scene renders to continue
	// while the frozen audio plan is compiled. Disable to restore the serial
	// render-then-audio order during an incident.
	AudioRenderOverlap bool `yaml:"audio_render_overlap" env:"VELOX_SCRIPTS_AUDIO_RENDER_OVERLAP" default:"true"`

	// Defaults is the canonical script-generation default set. It is
	// resolved after YAML and environment overrides during bootstrap.
	Defaults ScriptDefaultsConfig `yaml:"defaults"`

	// SemanticProductionSearch executes the semantic production plan's
	// exact-source query ladder against the real image provider and records
	// hit rate and latency. Enabled by default from 2026-10-24: the planner is
	// the measured retrieval path (routing by query class, provider budget,
	// durable plan cache) and the run reports every attempt. Set false to fall
	// back to the per-segment media stage only.
	SemanticProductionSearch bool `yaml:"semantic_production_search" env:"VELOX_SCRIPTS_SEMANTIC_PRODUCTION_SEARCH" default:"true"`

	// SemanticPlanCacheTTLSeconds bounds how long one plan-cache answer stays
	// reusable. It applies to the durable SQLite cache and to the process-local
	// cache, so a warm run and a restarted process agree on staleness. 0 falls
	// back to one hour (scriptgeneration default).
	SemanticPlanCacheTTLSeconds int `yaml:"semantic_plan_cache_ttl_seconds" env:"VELOX_SCRIPTS_SEMANTIC_PLAN_CACHE_TTL_SECONDS" default:"3600"`

	// SemanticStableEntityCacheTTLSeconds is the freshness window for positive
	// location and organization retrievals; source-scoped invalidation can evict
	// answers earlier when a provider's index changes.
	SemanticStableEntityCacheTTLSeconds int `yaml:"semantic_stable_entity_cache_ttl_seconds" env:"VELOX_SCRIPTS_SEMANTIC_STABLE_ENTITY_CACHE_TTL_SECONDS" default:"2592000"`

	// BatchWebSearchConcurrency caps the parallel SearXNG searches in
	// batch generation. Each search is a network call; 4 is a
	// safe default for a single SearXNG instance. Raise for a clustered
	// SearXNG deployment, lower if you see 429s from SearXNG.
	BatchWebSearchConcurrency int `yaml:"batch_web_search_concurrency" env:"VELOX_SCRIPTS_BATCH_WEBSEARCH_CONCURRENCY" default:"4"`

	// BatchChapterConcurrency caps the parallel Ollama chapter generations
	// in batch generation. Each goroutine sends one LLM call to
	// Ollama, which serializes requests internally, so going above the
	// Ollama queue depth just adds latency. 3 is the safe default.
	BatchChapterConcurrency int `yaml:"batch_chapter_concurrency" env:"VELOX_SCRIPTS_BATCH_CHAPTER_CONCURRENCY" default:"3"`

	// MaxBatchWorkers caps the number of concurrent items processed by
	// GenerateManyUseCase. Each worker runs the full unified pipeline
	// (normalize → validate → resolve → build → generate → postprocess)
	// for one item. Default 4.
	MaxBatchWorkers int `yaml:"max_batch_workers" env:"VELOX_SCRIPTS_MAX_BATCH_WORKERS" default:"4"`

	// LocalizedRenderConcurrency bounds concurrent clip renders within one
	// script. Set to 4 for high-throughput Vulkan/Direct-YUV rendering.
	//
	// CAUTION: this single knob is ALSO the runner's TTS pool width
	// (script_generation_runtime.go::SetTTSConcurrency), so raising it does not
	// only widen rendering — it widens the certified voiceover fan-out too
	// (DefaultTTSConcurrency=4 is measured: pool 8 → wall 51.2s→58.2s). Change
	// it only with a fresh TTS measurement; use the GLOBAL/upload knobs below to
	// widen the render lane on its own.
	LocalizedRenderConcurrency int `yaml:"localized_render_concurrency" env:"VELOX_SCRIPTS_LOCALIZED_RENDER_CONCURRENCY" default:"4"`

	// LocalizedRenderGlobalConcurrency bounds the number of render jobs allowed
	// across the script fan-out. It is the MACHINE bound shared by every
	// concurrent Localize call, so a payload whose render_concurrency is higher
	// than this value is silently throttled to it.
	//
	// 6, not 4: the localized fan-out fires ONE Localize call per (scene,
	// language), so with a 5-scene job the fifth render always waited for a
	// slot while the certified payload width was 5 (2026-09-21 tail audit:
	// last render → job close was ~11s of pure gate + doc assembly). This is a
	// PIPELINING bound, not a GPU bound: the RenderingGen worker owns
	// worker.gpu_lanes and remains the only authority on concurrent GPU work
	// (PERFORMANCE-BLOAT-AUDIT §R1), so widening it fills the worker queue
	// rather than oversubscribing the GPU. Lower it via env on a GPU-constrained
	// host; render_concurrency is clamped with a WARN (not silently capped).
	LocalizedRenderGlobalConcurrency int `yaml:"localized_render_global_concurrency" env:"VELOX_SCRIPTS_LOCALIZED_RENDER_GLOBAL_CONCURRENCY" default:"6"`

	// SubtitleWindowGateShadow rolls back the ticket-#137 subtitle window
	// certificate binding WITHOUT removing the existing preflight/prober and
	// window guards. false (default) enforces the certificate; true logs the
	// violation and proceeds so an operator can disable only the new binding
	// during an incident rollback.
	SubtitleWindowGateShadow bool `yaml:"subtitle_window_gate_shadow" env:"VELOX_SCRIPTS_SUBTITLE_WINDOW_GATE_SHADOW" default:"false"`

	// LocalizedRenderDriveReuse reuses the Drive file a localized clip was
	// already published under when the exact same bytes are rendered again
	// (same plan fingerprint + content hash). ON by default since 2026-11-23:
	// a cache hit that re-uploaded 400 MB into the run folder bought nothing
	// but latency (Augias r39: 25/25 cache hits, 188 s in upload). Reuse is
	// gated by the certified pair (plan fingerprint + content hash); an
	// uncertified or differing artifact still renders and publishes normally,
	// and VELOX_SCRIPTS_LOCALIZED_RENDER_DRIVE_REUSE=false restores the old
	// per-run-folder behaviour when a run must own fresh Drive copies.
	LocalizedRenderDriveReuse bool `yaml:"localized_render_drive_reuse" env:"VELOX_SCRIPTS_LOCALIZED_RENDER_DRIVE_REUSE" default:"true"`

	// LocalizedRenderUploadConcurrency bounds Drive uploads independently from
	// GPU rendering. Uploads must not retain a render slot while waiting on I/O.
	//
	// 6, not 4: the upload pool must be at least as wide as the render pool, or
	// the last clip's Drive publish re-serialises the tail the render gate just
	// paid for (a 5-upload queue behind a 4-slot pool delays the final
	// document by one full upload). Upload is API-I/O, not a GPU budget.
	LocalizedRenderUploadConcurrency int `yaml:"localized_render_upload_concurrency" env:"VELOX_SCRIPTS_LOCALIZED_RENDER_UPLOAD_CONCURRENCY" default:"6"`

	// SeparateItemRenderWorkers bounds how many PER-ITEM overlay renders may be
	// in flight at once when production renders one video per semantic overlay
	// item. It is a PIPELINING bound, not a GPU bound: the RenderingGen worker
	// owns worker.gpu_lanes and stays the only authority on concurrent GPU
	// work, so raising this overlaps the per-item pre/post chain (materialize,
	// upload, ffprobe contract, Drive publish) without touching GPU load.
	// Default 4 (config default was 2; queue fallback was 12 before 2026-11-27):
	// retuned 2026-10-23 with
	// TICKET-OVERLAY-THROUGHPUT fix 1 — the receipt verification (~0,9 s/item)
	// runs OFF the render lane, so one lane needs ≈1,6 in-flight children to
	// stay fed through the off-lane tail and the dual-lane topology needs 3,2
	// → 4. Capped at 16 by the capability boundary for up to three lanes. 0 falls
	// back to the same default at the capability boundary.
	SeparateItemRenderWorkers int `yaml:"separate_item_render_workers" env:"VELOX_SCRIPTS_SEPARATE_ITEM_RENDER_WORKERS" default:"4"`

	// OverlayPublicationWorkers bounds concurrent Drive/analytics publication
	// after a certified overlay render. This is an API-I/O budget, not a GPU
	// budget, and is capped at eight by WithDefaults.
	OverlayPublicationWorkers int `yaml:"overlay_publication_workers" env:"VELOX_SCRIPTS_OVERLAY_PUBLICATION_WORKERS" default:"6"`

	// MaxInsightEntities caps the number of important words, important phrases,
	MaxInsightEntities int `yaml:"max_insight_entities" env:"VELOX_SCRIPTS_MAX_INSIGHT_ENTITIES" default:"12"`

	// ── Default values for request fields ────────────────────────────────

	// DefaultTone is the default tone for script generation (single + batch).
	DefaultTone string `yaml:"default_tone" env:"VELOX_SCRIPTS_DEFAULT_TONE" default:"documentary"`

	// DefaultLanguage is the default language for all generate endpoints.
	DefaultLanguage string `yaml:"default_language" env:"VELOX_SCRIPTS_DEFAULT_LANGUAGE" default:"it"`

	// DefaultDurationSeconds is the default script duration in seconds.
	// 600 = 10 minutes (standard YouTube clip). Used by /generate and batch jobs.
	DefaultDurationSeconds int `yaml:"default_duration_seconds" env:"VELOX_SCRIPTS_DEFAULT_DURATION" default:"600"`

	// GenerateTimeoutSeconds overrides the default request timeout for
	// POST /api/script/generate (10 min). 0 = use endpoint default.
	GenerateTimeoutSeconds int `yaml:"generate_timeout_seconds" env:"VELOX_SCRIPTS_GENERATE_TIMEOUT" default:"600"`

	// BatchTimeoutSeconds overrides the default request timeout for
	// batch generation (30 min sync) and individual chapters.
	BatchTimeoutSeconds int `yaml:"batch_timeout_seconds" env:"VELOX_SCRIPTS_BATCH_TIMEOUT" default:"1800"`

	// MaxTopicChars caps the Topic field length (single generate).
	MaxTopicChars int `yaml:"max_topic_chars" env:"VELOX_SCRIPTS_MAX_TOPIC_CHARS" default:"5000"`

	// MaxGuidelinesChars caps the Guidelines field length.
	MaxGuidelinesChars int `yaml:"max_guidelines_chars" env:"VELOX_SCRIPTS_MAX_GUIDELINES_CHARS" default:"4000"`

	// MaxPhraseSuggestions caps how many ImportantPhrases produce clip
	// suggestions in the insights output.
	MaxPhraseSuggestions int `yaml:"max_phrase_suggestions" env:"VELOX_SCRIPTS_MAX_PHRASE_SUGGESTIONS" default:"5"`

	// MinWordFloor is the minimum word count floor when deriving MinWords
	// from Duration.
	MinWordFloor int `yaml:"min_word_floor" env:"VELOX_SCRIPTS_MIN_WORD_FLOOR" default:"200"`

	// ChannelID is the default memory-gate channel for /api/script/generate.
	ChannelID string `yaml:"channel_id" env:"VELOX_SCRIPTS_CHANNEL_ID" default:"default"`

	// BatchChannelID is the default memory-gate channel for batch generation.
	BatchChannelID string `yaml:"batch_channel_id" env:"VELOX_SCRIPTS_BATCH_CHANNEL_ID" default:"default-batch"`

	// ClipSearchMinScore is the minimum similarity score for clip suggestions
	// returned in insights (phrase clips, intro clips).
	ClipSearchMinScore float64 `yaml:"clip_search_min_score" env:"VELOX_SCRIPTS_CLIP_SEARCH_MIN_SCORE" default:"0.7"`

	// SaveTimeoutSeconds is the context timeout for DB persistence operations
	// in engine.Generate. These run in a background context so they survive
	// HTTP disconnection.
	SaveTimeoutSeconds int `yaml:"save_timeout_seconds" env:"VELOX_SCRIPTS_SAVE_TIMEOUT" default:"30"`

	// ── Source text limits for /api/script/generate ────────────────────
	// MaxSourceTextChars caps the source_text field length in characters.
	MaxSourceTextChars int `yaml:"max_source_text_chars" env:"VELOX_SCRIPTS_MAX_SOURCE_TEXT_CHARS" default:"50000"`
	// MaxSourceTextBytes caps the source_text field length in bytes.
	MaxSourceTextBytes int `yaml:"max_source_text_bytes" env:"VELOX_SCRIPTS_MAX_SOURCE_TEXT_BYTES" default:"100000"`
	// MaxSourceTextTokens caps the estimated token count for source_text.
	MaxSourceTextTokens int `yaml:"max_source_text_tokens" env:"VELOX_SCRIPTS_MAX_SOURCE_TEXT_TOKENS" default:"10000"`
	// MaxSourceTextToTargetWordsRatio caps source_text words / target_words.
	MaxSourceTextToTargetWordsRatio float64 `yaml:"max_source_text_to_target_words_ratio" env:"VELOX_SCRIPTS_MAX_SOURCE_TEXT_TO_TARGET_WORDS_RATIO" default:"5.0"`

	// WordsPerSecondClipEvidence is the max source_text words supported
	// per second of resolved clip evidence duration. Used to reject
	// source_text that exceeds what the clip evidence can plausibly
	// support (SOURCE_TEXT_EXCEEDS_CLIP_EVIDENCE).
	WordsPerSecondClipEvidence float64 `yaml:"words_per_second_clip_evidence" env:"VELOX_SCRIPTS_WORDS_PER_SECOND_CLIP_EVIDENCE" default:"2.5"`

	// LogSourceTextPreview controls whether a short preview of the
	// source_text is included in structured logs. When false, only
	// hash, length and token estimates are logged.
	LogSourceTextPreview bool `yaml:"log_source_text_preview" env:"VELOX_SCRIPTS_LOG_SOURCE_TEXT_PREVIEW" default:"true"`

	// SourceTextPreviewChars caps the source_text preview length in
	// characters when LogSourceTextPreview is true. 0 falls back to 80.
	SourceTextPreviewChars int `yaml:"source_text_preview_chars" env:"VELOX_SCRIPTS_SOURCE_TEXT_PREVIEW_CHARS" default:"80"`

	// MaxSegmentsCap caps the number of ScriptSegment entries the
	// payload validator accepts on POST /api/script/generate. Operators
	// may set a negative value to disable the cap. Default 50 — chosen
	// to comfortably exceed typical 4-12-per-script ranges (news/gossip,
	// multi-act narratives) while preventing pathological payloads from
	// poisoning the engine prompt. PR-CS-1 / FASE 6 (DoD #8).
	MaxSegmentsCap int `yaml:"max_segments_cap" env:"VELOX_SCRIPTS_MAX_SEGMENTS_CAP" default:"50"`

	// SegmentWordsTolerancePercent derives per-segment bounds when a
	// segment does not provide explicit min_words/max_words. Default 40.
	SegmentWordsTolerancePercent float64 `yaml:"segment_words_tolerance_percent" env:"VELOX_SCRIPTS_SEGMENT_WORDS_TOLERANCE_PERCENT" default:"40"`
	// TotalWordsTolerancePercent derives the aggregate script bounds.
	// Default 40, so short local-model completions can pass the total gate.
	TotalWordsTolerancePercent float64 `yaml:"total_words_tolerance_percent" env:"VELOX_SCRIPTS_TOTAL_WORDS_TOLERANCE_PERCENT" default:"40"`
	// MaxSegmentRegenerationAttempts bounds retries after the initial
	// generation. Default 2 (at most three provider calls total).
	MaxSegmentRegenerationAttempts int `yaml:"max_segment_regeneration_attempts" env:"VELOX_SCRIPTS_MAX_SEGMENT_REGENERATION_ATTEMPTS" default:"2"`
	// SegmentSoftFloorMax bounds how many scenes in ONE run may be accepted
	// below their explicit minimum by a small, word-count-only deficit.
	// Default 2; 0 disables the soft floor (the pre-ticket behaviour).
	SegmentSoftFloorMax int `yaml:"segment_soft_floor_max" env:"VELOX_SCRIPTS_SEGMENT_SOFT_FLOOR_MAX" default:"2"`

	// NLPConcurrency bounds concurrent SceneAnalysis (entity / important phrase
	// / important word extraction) scenes in the incremental VidRush pipeline.
	// It bounds CPU semantic extraction independently from script text generation.
	NLPConcurrency int `yaml:"nlp_concurrency" env:"VELOX_SCRIPTS_NLP_CONCURRENCY" default:"4"`

	// ScriptGenerationConcurrency bounds concurrent Ollama calls that write
	// scene narration. It is deliberately separate from NLPConcurrency because
	// entity extraction and script writing are different workloads. Default 3,
	// matching the certified e4b/A4000 server parallelism baseline.
	ScriptGenerationConcurrency int `yaml:"script_generation_concurrency" env:"VELOX_SCRIPTS_SCRIPT_GENERATION_CONCURRENCY" default:"3"`

	// TTSConcurrency bounds the concurrent voiceover synthesis calls in the
	// script-generation voiceover phase (the TTS worker pool). When 0
	// (unset) the runner falls back to the voiceover provider bound
	// (VELOX_VOICEOVER_MAX_CONCURRENT_TTS) and then the certified default (4).
	// Note: the low-level TTS provider semaphore (voiceover.max_concurrent_tts)
	// is still the hard ceiling — raising this above that bound only
	// over-schedules, it never oversubscribes the synthesizer.
	TTSConcurrency int `yaml:"tts_concurrency" env:"VELOX_SCRIPTS_TTS_CONCURRENCY"`

	// TranslationConcurrency bounds concurrent scene×language translation
	// calls. It is the third pool of the SceneTextReady fan-out, independent
	// from both script generation and TTS: a target language translates its
	// own text and then synthesises, so translation has to be tunable on its
	// own rather than living only in a Go constant. Default 4
	// (scriptgeneration.DefaultTranslationConcurrency).
	TranslationConcurrency int `yaml:"translation_concurrency" env:"VELOX_SCRIPTS_TRANSLATION_CONCURRENCY" default:"4"`

	// TranslationTimeoutSeconds bounds ONE translation request (batched or
	// per-scene). It is deliberately its own budget: inheriting the generation
	// client's 600 s let a single poisoned scene hold the phase for ten minutes
	// per attempt, which is how 49 failed translations cost more wall time than
	// the 251 successful ones. Default 60, the certified short-request budget.
	TranslationTimeoutSeconds int `yaml:"translation_timeout_seconds" env:"VELOX_SCRIPTS_TRANSLATION_TIMEOUT_SECONDS" default:"60"`

	// OverlayRenderConcurrency bounds the multilingual overlay render
	// fan-out: how many per-language OverlayPlans the overlay_render phase
	// may have in flight against RenderingGen at once. It replaces the
	// former serial per-language render loop, where N languages cost N
	// sequential Chronon round-trips. It is a PIPELINING bound, not a GPU
	// bound — the RenderingGen worker owns worker.gpu_lanes and remains the
	// only authority on concurrent GPU work. Default 2, matching
	// scriptgeneration.DefaultOverlayRenderConcurrency: the certified FIRST
	// step that must be validated for byte-determinism before an operator
	// raises it.
	OverlayRenderConcurrency int `yaml:"overlay_render_concurrency" env:"VELOX_SCRIPTS_OVERLAY_RENDER_CONCURRENCY" default:"2"`

	// Capability gates ScriptFlow wiring.
	Capability ScriptCapabilityConfig `yaml:"capability"`
}

// WithDefaults returns a copy of ScriptsConfig with zero-values replaced by
// defaults. Negative values are clamped to 1. The pattern mirrors
// VideoConfig.WithDefaults.
func (s ScriptsConfig) WithDefaults() ScriptsConfig {
	if s.BatchWebSearchConcurrency <= 0 {
		s.BatchWebSearchConcurrency = 4
	}
	if s.BatchChapterConcurrency <= 0 {
		s.BatchChapterConcurrency = 3
	}
	if s.MaxBatchWorkers <= 0 {
		s.MaxBatchWorkers = 4
	}
	if s.MaxInsightEntities <= 0 {
		s.MaxInsightEntities = 12
	}
	if s.NLPConcurrency <= 0 {
		s.NLPConcurrency = 4
	}
	if s.ScriptGenerationConcurrency <= 0 {
		s.ScriptGenerationConcurrency = 3
	}
	if s.TranslationConcurrency <= 0 {
		s.TranslationConcurrency = 4
	}
	if s.TranslationTimeoutSeconds <= 0 {
		s.TranslationTimeoutSeconds = 60
	}
	// The overlay render fan-out must never resolve to 0: a zero-slot pool
	// would render nothing at all instead of falling back to the certified
	// width, so an unset/invalid value is clamped to 2.
	if s.OverlayRenderConcurrency <= 0 {
		s.OverlayRenderConcurrency = 2
	}
	// The per-item render pool must never resolve to 0: a zero-slot pool would
	// render nothing, so an unset/invalid value is clamped to the certified
	// default rather than silently disabling per-item overlay output.
	if s.SeparateItemRenderWorkers <= 0 {
		s.SeparateItemRenderWorkers = DefaultSeparateItemRenderWorkers
	}
	if s.OverlayPublicationWorkers <= 0 {
		s.OverlayPublicationWorkers = 6
	}
	if s.OverlayPublicationWorkers > 8 {
		s.OverlayPublicationWorkers = 8
	}
	// TTSConcurrency is intentionally not defaulted here: 0 means "defer to
	// the voiceover provider bound", resolved at the capability wiring
	// boundary (internal/app/capabilities/script_generation_runtime.go).
	// Defaults for new centralised fields
	if s.DefaultTone == "" {
		s.DefaultTone = "documentary"
	}
	if s.DefaultLanguage == "" {
		s.DefaultLanguage = "it"
	}
	if s.DefaultDurationSeconds <= 0 {
		s.DefaultDurationSeconds = 600
	}
	if s.GenerateTimeoutSeconds <= 0 {
		s.GenerateTimeoutSeconds = 600
	}
	if s.BatchTimeoutSeconds <= 0 {
		s.BatchTimeoutSeconds = 1800
	}
	if s.MaxTopicChars <= 0 {
		s.MaxTopicChars = 5000
	}
	if s.MaxGuidelinesChars <= 0 {
		s.MaxGuidelinesChars = 4000
	}
	if s.MaxPhraseSuggestions <= 0 {
		s.MaxPhraseSuggestions = 5
	}
	if s.MinWordFloor <= 0 {
		s.MinWordFloor = 200
	}
	if s.ChannelID == "" {
		s.ChannelID = "default"
	}
	if s.BatchChannelID == "" {
		s.BatchChannelID = "default-batch"
	}
	if s.ClipSearchMinScore <= 0 {
		s.ClipSearchMinScore = 0.7
	}
	if s.SaveTimeoutSeconds <= 0 {
		s.SaveTimeoutSeconds = 30
	}
	if s.MaxSourceTextChars <= 0 {
		s.MaxSourceTextChars = 50000
	}
	if s.MaxSourceTextBytes <= 0 {
		s.MaxSourceTextBytes = 100000
	}
	if s.MaxSourceTextTokens <= 0 {
		s.MaxSourceTextTokens = 10000
	}
	if s.MaxSourceTextToTargetWordsRatio <= 0 {
		s.MaxSourceTextToTargetWordsRatio = 5.0
	}
	if s.SourceTextPreviewChars <= 0 {
		s.SourceTextPreviewChars = 80
	}
	if s.MaxSegmentsCap == 0 {
		s.MaxSegmentsCap = 50
	}
	if s.SegmentWordsTolerancePercent <= 0 {
		s.SegmentWordsTolerancePercent = 40
	}
	if s.TotalWordsTolerancePercent <= 0 {
		s.TotalWordsTolerancePercent = 40
	}
	if s.MaxSegmentRegenerationAttempts <= 0 {
		s.MaxSegmentRegenerationAttempts = 2
	}
	if s.SemanticPlanCacheTTLSeconds <= 0 {
		s.SemanticPlanCacheTTLSeconds = 3600
	}
	if s.SemanticStableEntityCacheTTLSeconds <= 0 {
		s.SemanticStableEntityCacheTTLSeconds = 2592000
	}
	return s
}
