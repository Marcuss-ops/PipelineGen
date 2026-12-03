package config

// MultilingualConfig holds settings for multilingual media-language
// generation. The canonical runtime SSOT is Languages.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 1.b (July 2026): the
// language policy shifted from hardcoded fallbacks to a config-driven,
// BCP-47-normalized registry. godlike/06 SSOT: the canonical source
// for pipeline language capabilities is `Languages`.
type MultilingualConfig struct {
	Enabled        bool   `yaml:"enabled" default:"false"`
	SourceLanguage string `yaml:"source_language" default:"en"`
	// Languages is the canonical SSOT for the pipeline's
	// language capabilities (PR-CATALOG-MULTILINGUA step 3,
	// July 2026). Loaded from `multilingual.languages:` in the
	// YAML; accepts BOTH the legacy CSV shape
	// ( `[it, en, es, ...]`, auto-promoted) AND the typed
	// struct-list shape
	// ( `[{code: it, enabled: true, translate_clips: true, generate_tts: false}, ...]` ).
	// The composition root constructs a single
	// asset.LanguageRegistry from this slice and threads it
	// into every pipeline that needs to know which languages
	// are enabled (texttracks materializer is the
	// first-migrated consumer; future steps migrate voices,
	// scripts, etc.). godlike/06 SSOT: this is the canonical
	// YAML surface for pipeline language capabilities.
	Languages LanguageSpecSlice `yaml:"languages"`
	// RequireLanguageCertainty, when true, makes the YouTube
	// acquisition chain (TextTrackResolver.AcquireSegmentText) fail
	// with asset.ErrLanguageUndeterminable PRE-STEP-9 if no chain
	// level (1: payload, 2: DB READY, 3+4: YT subtitles, 5: Whisper)
	// surfaces a real BCP-47 language. Default false preserves the
	// pre-Fase-1.b behavior where the chain degrades to "und" silently.
	// godlike/07 fail-closed at the policy gate: when this is true
	// the writer (CommitClipTextAndIndexEvent) ALSO surfaces
	// ErrClipLocaleNotReady if a non-und language was never resolved.
	RequireLanguageCertainty bool `yaml:"require_language_certainty" default:"false"`

	// RequireTranscriptReady is the Fase 5 (PR-PY-CLIPS-CORRETTE-TRADOTTE,
	// July 2026) wire-up of the pre-existing
	// localized.CommitLocalizedClipCommand.RequireTranscriptReady
	// policy gate. When true, the YouTube segment pipeline's
	// Step 9 super-tx fails PRE-TX with
	// localized.ErrClipLocaleNotReady if no transcript-origin
	// READY track is present in the command's TextTracks.
	// Default false preserves the Fase 2.b atomic-super-tx
	// behaviour (every well-formed clip is persisted; backfill
	// is decoupled from clip-write). Operators flip to true
	// after a successful Fase 5 admin backfill pass to harden
	// the pipeline (cmd/admin/text_tracks_backfill.go).
	RequireTranscriptReady bool `yaml:"require_transcript_ready" default:"false"`

	// RequireAllLanguagesBeforeVideo is the Fase 5.1 (Aug 2026)
	// decoupled policy gate. When true, the YouTube segment pipeline's
	// Step 9 super-tx fails PRE-TX with
	// localized.ErrClipLocaleNotReady unless EVERY PreferredLanguage has
	// a READY transcript-origin track. Default false: the pipeline
	// persists well-formed clips with only the languages actually
	// produced (e.g. a single "en" Whisper transcript) without waiting
	// for the full multilingual fan-out. This flag is independent from
	// Enabled: an operator may keep the multilingual registry active
	// for voiceover/subtitle generation while NOT gating clip-write on
	// full translation coverage.
	RequireAllLanguagesBeforeVideo bool `yaml:"require_all_languages_before_video" default:"false"`

	// MigrationFallbackLegacyMetadata REMOVED in Fase 4 strict cutover (July 2026).
	// The legacy metadata_json["transcript"] / metadata_json["clean_transcript"] read is
	// RETIRED; the video pipeline reads transcripts EXCLUSIVELY from asset_text_tracks
	// via the TextTrackReader port. See
	// internal/capabilities/scripts/usecase/clip_source_builder_transcript.go for the
	// canonical audit trail.
	// TranslationPolicy controls the application-layer model
	// selection passed to the TranslationPort for the
	// TextTrackMaterializer (Fase 3, PR-PY-CLIPS-CORRETTE-TRADOTTE,
	// July 2026). Maps onto the canonical `domain.ModelPolicy`
	// enum values:
	//   - "auto"    → server default (translation.TranslationPort
	//                 resolves the model from source/target
	//                 language pair + content length)
	//   - "fast"    → fast model (e.g. ollama gemma3:4b)
	//   - "quality" → quality model (e.g. ollama llama3:70b)
	//
	// Default "auto" — matches the pre-Fase-3 server-default
	// behaviour. Operators wanting explicit control set this to
	// "fast" or "quality" in config/multilingual.yaml.
	//
	// godlike/07 fail-closed: an invalid value is a startup
	// error (the composition root validates against the
	// domain.ModelPolicy enum at boot time, not a silent
	// fallback to "auto").
	TranslationPolicy string `yaml:"translation_policy" default:"auto"`

	// YouTubeSubtitlesDisabled, when true, removes the YouTube
	// subtitle levels (3+4) from the acquisition chain so the local
	// Whisper transcriber becomes the transcript source. Default
	// false keeps the canonical priority (payload -> DB -> YT manual
	// -> YT auto -> Whisper).
	//
	// MOTIVATION (Sept 2026): YouTube now auto-generates captions for
	// essentially every public video, so priorities 3+4 win for
	// virtually every clip and the local Whisper transcriber never
	// runs. Operators who require a locally generated transcript — no
	// dependency on YouTube captions, deterministic input for the
	// Argos translation fan-out — set this to true. It is also the
	// switch the Whisper -> Argos -> subtitle-artifact certificate
	// uses to bypass captions on a video that HAS them.
	YouTubeSubtitlesDisabled bool `yaml:"youtube_subtitles_disabled" env:"VELOX_MEDIA_YOUTUBE_SUBTITLES_DISABLED" default:"false"`

	// TranslationProvider selects the translation provider strategy
	// for the TextTrackMaterializer (PR-ARGOS-TRANSLATION, Aug 2026):
	//   - "argos"  → Argos Translate primary + Ollama fallback (default)
	//   - "ollama" → Ollama-only
	TranslationProvider string `yaml:"translation_provider" default:"argos"`

	// SourcePriority selects the ACQUISITION ORDER of the last two levels
	// of the YouTube text-track chain:
	//
	//   - "captions_first" (default, and anything unrecognised) — the
	//     canonical chain: YouTube subtitles (manual then auto), then the
	//     local Whisper transcriber;
	//   - "whisper_first" — the local Whisper transcriber runs FIRST and the
	//     YouTube subtitle levels stay as the fallback, so the transcript is
	//     locally generated (the "audio -> Whisper -> timed transcript"
	//     contract) while a broken transcription stack still yields a
	//     transcript instead of a clip with no text.
	//
	// This is a REORDER, not a removal: youtube_subtitles_disabled remains the
	// switch for "never use YouTube captions" (it removes levels 3+4
	// entirely). Levels 1 and 2 (payload text, durable DB transcript) always
	// run first, so a clip that already has a transcript is never
	// re-transcribed.
	SourcePriority string `yaml:"source_priority" env:"VELOX_MEDIA_SOURCE_PRIORITY" default:"captions_first"`

	// TextTracksFanout bounds the per-language translation fan-out inside ONE
	// asset.text.materialize job (A2, October 2026). Default 10 = full
	// expansion: every target language of the canonical 10-language fan-out
	// is one in-flight translation, so the job pays ~1 translation latency
	// instead of ~10 serial ones. All shipped translators are
	// concurrency-safe (Argos spawns a subprocess per call,
	// ArgosServerTranslator owns an in-flight semaphore, Ollama is HTTP), so
	// the only real bound is translator capacity. Values <1 clamp to 1 (the
	// documented sequential rollback — FanoutConcurrency); the composition
	// root clamps the upper bound at 16.
	TextTracksFanout int `yaml:"texttracks_fanout" env:"PIPELINEGEN_TEXTTRACKS_FANOUT" default:"10"`

	// MaterializeLanguages optionally limits the post-commit
	// `asset.text.materialize` fan-out to this ordered subset of languages.
	// Empty (the default) keeps the historical full expansion: every enabled
	// language is translated and its subtitle artifact delivered at ingest.
	// A subset cuts the ingest fan-out (measured 2026-12-03: 168 jobs/day,
	// ~126 s each, nine languages per clip) while a localized render still
	// materializes a requested language on demand through
	// BackfillService.EnsureTranslatedSubtitleTrack. The source language is
	// always excluded from the target set. Comma-separated env form:
	// PIPELINEGEN_TEXTTRACKS_MATERIALIZE_LANGUAGES=it,en.
	MaterializeLanguages []string `yaml:"materialize_languages" env:"PIPELINEGEN_TEXTTRACKS_MATERIALIZE_LANGUAGES"`
}

// FanoutConcurrency returns the clamped translation fan-out: values <1
// collapse to 1 (the documented sequential rollback) and values >16 clamp to
// 16 (a single materialize job must never monopolise the whole translator —
// other jobs and the settle path share it). Garbage env values never reach
// this method: applyEnvVars silently skips unparseable strings, so the
// struct keeps the default 10.
func (m MultilingualConfig) FanoutConcurrency() int {
	if m.TextTracksFanout < 1 {
		return 1
	}
	if m.TextTracksFanout > 16 {
		return 16
	}
	return m.TextTracksFanout
}
