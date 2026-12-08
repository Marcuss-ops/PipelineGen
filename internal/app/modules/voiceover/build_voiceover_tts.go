// Package app — build_voiceover_tts.go
// TTS provider chain construction for the voiceover bundle. The raw
// audio processor is wrapped by the use-case adapter, then by the
// retryable (backoff + circuit breaker) and rate-limited wrappers so
// the voiceover package only ever sees the canonical TTSProvider port.
//
// Extracted from buildVoiceoverService (build_bundles_voiceover.go) as
// part of the July 2026 domain split: tts / destinations / jobs /
// validators.
package voiceover

import (
	"strings"
	"time"

	"go.uber.org/zap"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	audioasset "github.com/Marcuss-ops/PipelineGen/internal/platform/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
)

// BuildVoiceoverTTSProvider constructs the TTS provider chain used by
// both the legacy batch service and the canonical per-item use case.
//
// P1-2 (June 2026): the application layer no longer constructs the
// production *audioasset.Processor. Construction moves UP to the
// composition root (this file) so the voiceover package can stay free
// of any internal/platform/* import. The processor is wrapped by
// newUseCaseTTSAdapter so the voiceover.Service only sees the canonical
// TTSProvider port.
func BuildVoiceoverTTSProvider(
	cfg *config.Config,
	log *zap.Logger,
	mediaConfig mediaexec.ExecutionConfig,
) (*audioasset.Processor, voiceover.TTSProvider) {
	if cfg.Paths.PythonScriptsDir == "" {
		log.Warn("voiceover: cfg.Paths.PythonScriptsDir is empty; audioasset.NewProcessor will be called with an empty string (TTS invocation will fail at runtime)")
	}
	audioProcessor := audioasset.NewProcessor(cfg.Paths.PythonScriptsDir, log)
	if whisperPython := strings.TrimSpace(cfg.Paths.WhisperPythonBin); whisperPython != "" {
		// The Edge sidecar remains on the standard Python runtime, while its
		// Italian language gate imports faster-whisper from the dedicated ASR
		// environment configured for the same worker.
		audioProcessor.SetBridgeEnv(map[string]string{
			"VELOX_WHISPER_PYTHON": whisperPython,
		})
	}
	requestConcurrency := cfg.Voiceover.MaxConcurrentTTS
	if requestConcurrency <= 0 {
		requestConcurrency = audioasset.DefaultTTSRequestConcurrency
	}
	audioProcessor.SetRequestConcurrency(requestConcurrency)
	mediaProcessor := rustexec.NewConfiguredVideoProcessor(cfg.External.RustMusclesPath, cfg.External.FfmpegPath, mediaConfig.Policy, mediaConfig.Profile, log)
	audioProcessor.SetMediaExecutor(mediaProcessor)
	// Register the minimum-loudness gate: a non-empty but silent VO (edge-tts
	// glitch) is retried/failed instead of shipping an inaudible voiceover.
	audioProcessor.SetLoudnessProber(capabilityaudio.NewFFmpegLoudnessProber(cfg.External.FfmpegPath))
	var ttsProvider voiceover.TTSProvider = newUseCaseTTSAdapter(audioProcessor)

	// Local TTS pilot (English only). Disabled by default. When enabled,
	// only the configured base languages are routed to the local sidecar;
	// every other language keeps using the Edge bridge above.
	if local := cfg.Voiceover.LocalTTS; local.Enabled {
		bridgeScript := strings.TrimSpace(local.BridgeScript)
		if bridgeScript == "" {
			bridgeScript = "bridges/tts_local_server.py"
		}
		providerID := strings.TrimSpace(local.ProviderID)
		if providerID == "" {
			providerID = "local-tts"
		}
		if providerID == "local-tts" {
			if engine := strings.TrimSpace(local.Engine); engine != "" {
				providerID = "local-tts:" + engine
			}
		}
		maxConcurrent := local.MaxConcurrent
		if maxConcurrent <= 0 {
			maxConcurrent = 1
		}

		// Empty legacyScript is deliberate: if the local worker cannot
		// start, the call must fail instead of silently producing Edge
		// audio under the local provider identity.
		localProcessor := audioasset.NewProcessorWithBridge(
			cfg.Paths.PythonScriptsDir, bridgeScript, "", providerID, log,
		)
		localProcessor.SetRequestConcurrency(maxConcurrent)
		localProcessor.SetMediaExecutor(mediaProcessor)
		localProcessor.SetLoudnessProber(capabilityaudio.NewFFmpegLoudnessProber(cfg.External.FfmpegPath))
		bridgeEnv := map[string]string{}
		if engine := strings.TrimSpace(local.Engine); engine != "" {
			bridgeEnv["LOCAL_TTS_ENGINE"] = engine
		}
		if voice := strings.TrimSpace(local.Voice); voice != "" {
			bridgeEnv["LOCAL_TTS_DEFAULT_VOICE"] = voice
		}
		localProcessor.SetBridgeEnv(bridgeEnv)

		ttsProvider = newLanguageRoutedTTS(
			newUseCaseTTSAdapter(localProcessor),
			ttsProvider,
			local.Languages,
			local.Voice,
			providerID,
			audioProcessor.ProviderID(),
		)
		log.Info("voiceover: local TTS pilot enabled",
			zap.String("engine", local.Engine),
			zap.String("provider_id", providerID),
			zap.Strings("languages", local.Languages),
			zap.Int("max_concurrent", maxConcurrent))
	}

	// FASE 6 (July 2026): wrap TTS provider with exponential-backoff
	// retry + circuit breaker. The retry fires INSIDE the rate limiter
	// (each semaphore slot owns its retries). Circuit breaker opens
	// after N consecutive failures across all calls.
	ttsProvider = NewRetryableTTSProvider(ttsProvider, cfg.Voiceover, log)

	// Per-chunk voice fallback (2026-12-03 TTS resilience): a chunk that the
	// primary voice could not deliver (Edge 500, hung websocket, or the 422
	// language gate on the cross-locale Italian voice) is re-synthesised with
	// a language-native voice instead of failing the whole scene.
	ttsProvider = newFallbackVoiceTTSProvider(ttsProvider, cfg.Voiceover.VoiceFallbacks, log)

	// FASE 8 (July 2026): wrap adapters with bounded concurrency,
	// per-call timeouts, and Drive-upload retry. The voiceover package
	// stays unaware of rate-limiting; the composition root swaps the
	// raw adapters with these wrappers in-place.
	// The wrapper merges ordered chunks back into one track per language.
	//
	// WST-07 (2026-11-23): the CHUNKER now sits INSIDE the rate limiter. Before
	// this swap the gate was acquired once per chunk (24 words at the time), so one
	// scene paid the TTS queue ~4 times — measured 20.034 acquisitions for 4.919
	// synthesize calls, 4,57 h of `semaphore_wait/tts`. The unit is the thing
	// that must be admitted once: it now holds ONE slot for its whole fan-out,
	// while the speech-service ceiling is still enforced by the processor's own
	// request slots (audioasset.Processor.requestSlots, sized by
	// voiceover.max_concurrent_tts) — the gate bounds units in flight, the
	// processor bounds HTTP requests in flight.
	chunkTimeout := time.Duration(cfg.Voiceover.TTSChunkTimeoutSec) * time.Second
	if chunkTimeout <= 0 {
		chunkTimeout = 25 * time.Second
	}
	ttsProvider = &chunkedTTSProvider{
		inner:        ttsProvider,
		merger:       mediaProcessor,
		concurrency:  cfg.Voiceover.Defaults.ChunkConcurrency,
		chunkTimeout: chunkTimeout,
	}
	ttsProvider = NewRateLimitedTTSProvider(ttsProvider, cfg.Voiceover, log)

	// Voice/language gate (2026-12-08): the matrix is the single source of
	// truth, and it sits OUTSIDE the retry/fallback wrappers so a certified
	// impossibility (Remy + Italian on Edge) consumes zero attempts and zero
	// provider calls. The fallback voice must never mask it as a different
	// speaker without the preflight having refused first.
	ttsProvider = newVoiceLanguageGateTTSProvider(ttsProvider, log)

	return audioProcessor, ttsProvider
}
