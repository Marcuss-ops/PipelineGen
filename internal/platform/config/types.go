// Package config provides configuration management for the PipelineGen system.
package config

import (
	"fmt"
	"strings"
)

// ConcurrencyConfig holds system-wide concurrency limits for resource-bound
// operations. Every limit was previously hardcoded as a package-level channel
// capacity or a const (values 1–3). For a 100-worker deployment these defaults
// have been raised to ≥10 so workers don't serialise behind a single bottleneck.
// Each field accepts a zero value (0) to disable the limit entirely, though
// disabling video extraction or script generation is rarely useful in practice.
type ConcurrencyConfig struct {
	// MaxConcurrentVideoExtracts limits parallel yt-dlp download + cut operations.
	// Was hardcoded at 1 (SQLite lock serialisation); WAL mode now allows ≥10.
	// June 2026 GPU tuning: lowered from 10 to 2 to avoid I/O oversubscription.
	// Speed audit (Sept 2026): raised to 5 (default 2 serialised fanout, 5 overlaps
	// download+cut without saturating yt-dlp/network on 4-8 core hosts; operator
	// can override via VELOX_CONCURRENT_VIDEO_EXTRACTS).
	MaxConcurrentVideoExtracts int `yaml:"max_concurrent_video_extracts" env:"VELOX_CONCURRENT_VIDEO_EXTRACTS" default:"5"`

	// MaxConcurrentOllamaCalls limits concurrent Ollama model invocations.
	// Was hardcoded at 2; raised to 50 (model server should handle this load).
	// June 2026 GPU tuning: lowered from 50 to 1 to avoid RAM saturation on single GPU.
	// Speed audit (Sept 2026): raised to 4 (concurrent metadata enrichment for 3-9
	// clips per extract job; Ollama handles this under 2GB VRAM for gemma4:e2b;
	// lowered again only if host RAM < 16GB via env override).
	MaxConcurrentOllamaCalls int `yaml:"max_concurrent_ollama_calls" env:"VELOX_CONCURRENT_OLLAMA_CALLS" default:"4"`

	// MaxConcurrentChannelChecks limits concurrent YouTube channel monitor checks.
	// Was hardcoded at 3; raised to 20.
	MaxConcurrentChannelChecks int `yaml:"max_concurrent_channel_checks" env:"VELOX_CONCURRENT_CHANNEL_CHECKS" default:"20"`

	// MaxConcurrentStockDownloads bounds the stock pipeline's SOURCE DOWNLOAD
	// fan-out (stock.stage_sources). It is deliberately independent from
	// MaxConcurrentStockCuts: a download's cost is yt-dlp's fixed
	// per-invocation overhead (~15-20s measured on the production host: JS
	// challenge, format negotiation, muxer spawn, 2-5s rate-limit pacing),
	// not the bytes fetched, while a cut is CPU-bound and scales with core
	// count. Sharing one bound of 3 turned a 15-source actor set into
	// ceil(15/3) = 5 sequential waves of that constant (~90s measured), which
	// no shorter window can pay back. Default 6 stays inside the rate-limit
	// budget the pacing sleep exists to protect.
	MaxConcurrentStockDownloads int `yaml:"max_concurrent_stock_downloads" env:"VELOX_CONCURRENT_STOCK_DOWNLOADS" default:"6"`

	// MaxConcurrentStockCuts bounds the stock pipeline's CPU-BOUND cut fan-out
	// (stock.extract_clips): one clip is one FFmpeg process (~1.8s measured,
	// of which ~0.6s is NVENC session init) and ~3.5 cores are busy for its
	// duration, so this is a core-count knob, not a latency knob. Default 3
	// matches the orchestrator's DefaultMaxConcurrentJobs.
	MaxConcurrentStockCuts int `yaml:"max_concurrent_stock_cuts" env:"VELOX_CONCURRENT_STOCK_CUTS" default:"3"`

	// MaxConcurrentStockUploads bounds the stock pipeline's Drive upload
	// pool (stock.extract_clips publication). It is deliberately separate
	// from the cut knob: uploads wait on the Drive API, not on CPU, and the
	// serial publisher only ever ran 3 at a time (measured 1m30s-2m05s of
	// post-cut tail on 120-135 clips). Default 6 = 2x the old constant,
	// still inside the Drive request budget; the accepted range is 1-8.
	MaxConcurrentStockUploads int `yaml:"max_concurrent_stock_uploads" env:"VELOX_CONCURRENT_STOCK_UPLOADS" default:"6"`

	// MediaOutboxConcurrency bounds the aggregate-ordered lanes that drain one
	// claimed media outbox batch. Default 4 matches the worker default; 1
	// restores the historical serial drain.
	MediaOutboxConcurrency int `yaml:"media_outbox_concurrency" env:"VELOX_MEDIA_OUTBOX_CONCURRENCY" default:"4"`

	// FFprobeMaxConcurrent bounds concurrent real `ffprobe -count_frames`
	// certificate probes across the whole process (assemblyready semaphore,
	// TP-15). Zero restores the host-derived default max(2, NumCPU/4). Cache
	// hits and coalesced singleflight waiters never consume a slot.
	FFprobeMaxConcurrent int `yaml:"ffprobe_max_concurrent" env:"VELOX_FFPROBE_MAX_CONCURRENT" default:"0"`
}

// TranslationConfig holds translation-service policy (FASE 9 VO-OPERATIONAL-READINESS, July 2026).
//
// When Required=true, the voiceover composition root MUST receive a non-nil
// translation.TranslationPort at boot time. A nil port causes a fail-fast
// panic with an actionable error message — no silent fallback to "return text
// unchanged". Default is false (dev mode: translation is optional, missing
// port degrades gracefully).
type TranslationConfig struct {
	// Required gates the translation port at composition time. When true,
	// buildVoiceoverService panics if translationPort is nil. Operators
	// should set this to true in production configs. Default: false.
	Required bool `yaml:"required" default:"false"`
}

// LinguisticsConfig selects the languages that must be present in the
// Rust-generated lexicon snapshot. The data itself is owned by
// BrainRust/lexicon and embedded at build time; there is no runtime lexicon
// directory to configure.
//
// RequiredLanguages lists the language codes that MUST have a profile. If any
// required language is missing, the boot fails explicitly with a clear error —
// no silent degradation.
type LinguisticsConfig struct {
	RequiredLanguages []string `yaml:"required_languages"`
}

// VoiceoverConcurrencyConfig holds voiceover-pipeline concurrency limits,
// retry budgets, and per-stage timeouts (FASE 8 VO-OPERATIONAL-READINESS, July 2026).
//
// Concurrency limits use channel-based semaphores wired as thin adapters in
// the composition root (build_bundles_voiceover_rate_limits.go). Retry for
// Drive uploads routes through pkg/retry.Do with exponential backoff.
// Per-stage timeouts are applied via context.WithTimeout in the respective
// adapters BEFORE the semaphore acquire so the timeout budget includes both
// the queue-wait and the actual execution.
// LocalTTSConfig is the local-TTS pilot policy. The provider id is part of
// the cache fingerprint, so switching engine (pocket -> phonon) invalidates
// cached audio instead of reusing the previous engine's output.
type LocalTTSConfig struct {
	Enabled       bool   `yaml:"enabled" env:"VELOX_VOICEOVER_LOCAL_TTS_ENABLED" default:"false"`
	Engine        string `yaml:"engine" env:"VELOX_VOICEOVER_LOCAL_TTS_ENGINE" default:"pocket"`
	Voice         string `yaml:"voice" env:"VELOX_VOICEOVER_LOCAL_TTS_VOICE" default:"alba"`
	ProviderID    string `yaml:"provider_id" env:"VELOX_VOICEOVER_LOCAL_TTS_PROVIDER_ID" default:"local-tts"`
	BridgeScript  string `yaml:"bridge_script" env:"VELOX_VOICEOVER_LOCAL_TTS_BRIDGE_SCRIPT" default:"bridges/tts_local_server.py"`
	MaxConcurrent int    `yaml:"max_concurrent" env:"VELOX_VOICEOVER_LOCAL_TTS_MAX_CONCURRENT" default:"1"`
	// Languages defaults to ["en"] when empty (fail-closed pilot scope).
	Languages []string `yaml:"languages"`
}

type VoiceoverConcurrencyConfig struct {
	// Defaults is the immutable voiceover request/pipeline policy resolved
	// during bootstrap. Constructors consume these values; they do not
	// synthesize local replacements when a field is zero.
	Defaults VoiceoverDefaultsConfig `yaml:"defaults"`

	// MaxConcurrentDriveUploads limits parallel Google Drive upload calls
	// across the voiceover pipeline. Recommended range: 2-5.
	// Default: 3.
	MaxConcurrentDriveUploads int `yaml:"max_concurrent_drive_uploads" env:"VELOX_VOICEOVER_MAX_CONCURRENT_DRIVE_UPLOADS" default:"3"`

	// MaxConcurrentTTS limits parallel text-to-speech synthesis calls sent
	// to the persistent Edge TTS worker. Default: 8 (2026-12-04 A/B first
	// step). Certification (September 2026): an 8-slot pool on the live
	// 5-scene docs job regressed wall time 51.2s → 58.2s (provider
	// contention); that measurement predates the pooled language gate and
	// remains the reason 12 still needs a fresh A/B. The CPU gate itself is
	// no longer a reason to stay at 4: it borrows from a pooled model set
	// (VELOX_TTS_LANGUAGE_MODEL_POOL, default 6) and uses detect_language
	// instead of a full transcription. Revert to 4 with
	// VELOX_VOICEOVER_MAX_CONCURRENT_TTS=4 if 429s or p95 regress.
	MaxConcurrentTTS int `yaml:"max_concurrent_tts" env:"VELOX_VOICEOVER_MAX_CONCURRENT_TTS" default:"8"`

	// LocalTTS selects the English-only local TTS pilot. Disabled by
	// default: every language keeps using the Edge bridge. When enabled,
	// only the listed base languages are routed to the local sidecar; the
	// remaining languages stay on Edge, so the multilingual fan-out is
	// unchanged.
	LocalTTS LocalTTSConfig `yaml:"local_tts"`

	// Drive retry budget.

	// DriveUploadMaxRetries is the maximum number of Drive upload attempts
	// (inclusive) before the call fails permanently. Default: 3.
	DriveUploadMaxRetries int `yaml:"drive_upload_max_retries" env:"VELOX_VOICEOVER_DRIVE_UPLOAD_MAX_RETRIES" default:"3"`

	// DriveUploadRetryBackoffMs is the initial backoff in milliseconds
	// before the first Drive upload retry. The pkg/retry loop applies
	// exponential backoff with factor 2.0 capped at 10s. Default: 1000 (1s).
	DriveUploadRetryBackoffMs int `yaml:"drive_upload_retry_backoff_ms" env:"VELOX_VOICEOVER_DRIVE_UPLOAD_RETRY_BACKOFF_MS" default:"1000"`

	// Per-stage timeout budgets (seconds).

	// TTSTimeoutSec is the per-unit timeout for a whole TTS synthesis unit
	// (one scene, including its chunk fan-out and merge). Default: 120 (2 min).
	TTSTimeoutSec int `yaml:"tts_timeout_sec" env:"VELOX_VOICEOVER_TTS_TIMEOUT_SEC" default:"120"`

	// TTSChunkTimeoutSec is the per-chunk synthesis timeout. A chunk is one
	// provider request of at most 120 words. A healthy call completes in
	// seconds, but a 120-word chunk is 45-50 s of audio and the provider can
	// queue behind other jobs (observed ~14 s of tts_queue_ms), so 25 s cut
	// healthy requests during the 2026-12-04 trilogy (ticket 39). The deploy
	// already ran with a 90 s drop-in override; this default removes the
	// code/deployment drift. It stays well below the 300 s per-unit budget.
	// Default: 90 (seconds).
	TTSChunkTimeoutSec int `yaml:"tts_chunk_timeout_sec" env:"VELOX_VOICEOVER_TTS_CHUNK_TIMEOUT_SEC" default:"90"`

	// VoiceFallbacks maps a base language to the voice used when the primary
	// voice fails (provider 500, hung websocket or a language-gate rejection).
	// The fallback is per chunk, so one bad chunk no longer fails the scene or
	// the run. Empty = the built-in default (it → it-IT-DiegoNeural).
	VoiceFallbacks map[string]string `yaml:"voice_fallbacks"`

	// DriveUploadTimeoutSec is the per-call timeout for a single Drive
	// upload attempt (NOT the cumulative retry budget). Default: 300 (5 min).
	DriveUploadTimeoutSec int `yaml:"drive_upload_timeout_sec" env:"VELOX_VOICEOVER_DRIVE_UPLOAD_TIMEOUT_SEC" default:"300"`

	// TTS retry + circuit breaker (FASE 6, July 2026).

	// TTSMaxRetries is the maximum number of TTS synthesis attempts
	// (inclusive) before the call fails permanently. Default: 3.
	TTSMaxRetries int `yaml:"tts_max_retries" env:"VELOX_VOICEOVER_TTS_MAX_RETRIES" default:"3"`

	// TTSRetryBackoffMs is the initial backoff in milliseconds before
	// the first TTS retry. Exponential backoff with factor 2.0, capped at
	// 10 s and jittered by pkg/retry. Edge TTS 500s last seconds, so the old
	// 500 ms start spent the whole 3-attempt budget inside the outage.
	// Default: 2000 (2s → 4s → 8s).
	TTSRetryBackoffMs int `yaml:"tts_retry_backoff_ms" env:"VELOX_VOICEOVER_TTS_RETRY_BACKOFF_MS" default:"2000"`

	// TTSCircuitBreakerThreshold is the number of consecutive TTS
	// failures after which the circuit breaker opens and TTS calls
	// are rejected immediately (no attempt). Default: 5.
	TTSCircuitBreakerThreshold int `yaml:"tts_circuit_breaker_threshold" env:"VELOX_VOICEOVER_TTS_CIRCUIT_BREAKER_THRESHOLD" default:"5"`

	// TTSCircuitBreakerCooldownMs is the cooldown period in
	// milliseconds before the circuit breaker transitions from
	// open → half-open, allowing a single probe call. Default: 30000 (30s).
	TTSCircuitBreakerCooldownMs int `yaml:"tts_circuit_breaker_cooldown_ms" env:"VELOX_VOICEOVER_TTS_CIRCUIT_BREAKER_COOLDOWN_MS" default:"30000"`
}

// Config holds all configuration for the application.
// All fields are public and read-only after bootstrap. The previous
// sync.RWMutex was decorative (fields were mutated directly without locking)
// so it has been removed to avoid a false guarantee of thread safety.
type Config struct {
	Server           ServerConfig               `yaml:"server"`
	Logging          LoggingConfig              `yaml:"logging"`
	Storage          StorageConfig              `yaml:"storage"`
	MediaPostgreSQL  PostgreSQLMediaConfig      `yaml:"media_postgresql"`
	Security         SecurityConfig             `yaml:"security"`
	External         ExternalConfig             `yaml:"external"`
	Paths            PathsConfig                `yaml:"paths"`
	Drive            DriveConfig                `yaml:"drive"`
	Concurrency      ConcurrencyConfig          `yaml:"concurrency"`
	Voiceover        VoiceoverConcurrencyConfig `yaml:"voiceover"`
	Translation      TranslationConfig          `yaml:"translation"`
	Linguistics      LinguisticsConfig          `yaml:"linguistics"`
	Jobs             JobsConfig                 `yaml:"jobs"`
	Workers          WorkersConfig              `yaml:"workers"`
	Video            VideoConfig                `yaml:"video"`
	Features         FeaturesConfig             `yaml:"features"`
	GoogleAccounting GoogleAccountingConfig     `yaml:"google_accounting"`
	ClipIndexer      ClipIndexerConfig          `yaml:"clip_indexer"`
	Reranker         RerankerConfig             `yaml:"reranker"`
	VLM              VLMConfig                  `yaml:"vlm"`
	Multilingual     MultilingualConfig         `yaml:"multilingual"`
	// Media is the canonical namespace for media-pipeline configuration
	// (PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 1.b, July 2026). The nested
	// Media.Multilingual is the SSOT path consumed by the YouTube
	// acquisition chain (buildDomainMediaServices). The top-level
	// Multilingual field is retained for back-compat with pre-Fase-1.b
	// callers; both shapes carry the same MultilingualConfig type.
	Media   MediaConfig   `yaml:"media"`
	Scripts ScriptsConfig `yaml:"scripts"`
	Outbox  OutboxConfig  `yaml:"outbox"`
	// Finalization selects the owner of the final MP4: "remote" (default,
	// Producer/Master boundary), "local" (official clip-only assembler,
	// ST-02/VS-17) or "auto" (local for clip-only plans without overlays,
	// remote otherwise).
	Finalization FinalizationConfig `yaml:"finalization"`
}

// FinalizationConfig selects the final-render owner.
type FinalizationConfig struct {
	Mode string `yaml:"mode" env:"VELOX_FINALIZATION_MODE" default:"remote"`
}

// Normalize folds the configured value and fails closed on an unknown mode
// instead of silently treating it as remote.
func (c FinalizationConfig) Normalize() (string, error) {
	switch strings.ToLower(strings.TrimSpace(c.Mode)) {
	case "", "remote":
		return "remote", nil
	case "local":
		return "local", nil
	case "auto":
		return "auto", nil
	default:
		return "", fmt.Errorf("finalization.mode=%q: want remote|local|auto", c.Mode)
	}
}

// AuthSecurityPort compatibility helpers. These keep the application-layer
// middleware ports satisfied without forcing the router to construct an
// extra adapter layer.
func (c *Config) EnableAuth() bool {
	if c == nil {
		return false
	}
	return c.Security.EnableAuth
}

func (c *Config) AdminToken() string {
	if c == nil {
		return ""
	}
	return c.Security.AdminToken
}

func (c *Config) EnableM2M() bool {
	if c == nil {
		return false
	}
	return c.Security.EnableM2M
}

func (c *Config) WorkerToken() string {
	if c == nil {
		return ""
	}
	return c.Security.WorkerToken
}

// RateLimitPort compatibility helpers.
func (c *Config) RateLimitEnabled() bool {
	if c == nil {
		return false
	}
	return c.Security.RateLimitEnabled
}

func (c *Config) RateLimitRequests() int {
	if c == nil {
		return 0
	}
	return c.Security.RateLimitRequests
}

// FeatureFlagsPort compatibility helpers.
func (c *Config) ScriptClipsEnabled() bool {
	if c == nil {
		return false
	}
	return c.Features.ScriptClipsEnabled
}

// GoogleAccountingConfig configures the Google Accounting sidecar used for
// AI-video flows. The sidecar is OFF by default; when Enabled=true the
// pipeline routes per-clip image and AI-avatar requests through it and
