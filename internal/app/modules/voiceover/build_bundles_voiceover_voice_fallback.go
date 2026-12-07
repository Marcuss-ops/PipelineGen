// Package app — per-chunk TTS voice fallback.
//
// A single Edge TTS chunk can fail for reasons that belong to the voice, not
// to the provider: the multilingual Italian voice (Remy) sometimes answers in
// French and the language gate rejects it (HTTP 422), and the same voice can
// 500 on one short paragraph while the next one succeeds. Before this wrapper
// those failures failed the whole scene, which failed scene_ready_wait and the
// run, throwing away every chunk already synthesised.
//
// The fallback is deliberately scoped to ONE chunk: it re-synthesises the same
// text with a language-native voice (it → it-IT-DiegoNeural by default) and the
// chunked provider merges the result like any other chunk. A native voice also
// bypasses the cross-locale language gate, because the gate only runs when the
// voice's primary locale differs from the requested language.
package voiceover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"go.uber.org/zap"
)

// defaultVoiceFallbacks is the built-in last-resort voice map. It is only
// consulted after the primary voice already failed; the user-selected voice
// stays the first choice for every chunk.
var defaultVoiceFallbacks = map[string]string{
	"it": "it-IT-DiegoNeural",
}

// Compile-time assertion: the wrapper satisfies the TTSProvider port.
var _ voiceover.TTSProvider = (*fallbackVoiceTTSProvider)(nil)

type fallbackVoiceTTSProvider struct {
	inner     voiceover.TTSProvider
	fallbacks map[string]string
	log       *zap.Logger
}

// newFallbackVoiceTTSProvider resolves the effective fallback map: a configured
// entry wins per language, and the built-in default only fills languages the
// configuration left out. An empty configured map therefore keeps the Italian
// Remy → Diego fallback that 2026-12-03 needed.
func newFallbackVoiceTTSProvider(inner voiceover.TTSProvider, configured map[string]string, log *zap.Logger) voiceover.TTSProvider {
	if inner == nil {
		panic("app.newFallbackVoiceTTSProvider: inner is required (TTSProvider)")
	}
	if log == nil {
		log = zap.NewNop()
	}
	effective := make(map[string]string, len(defaultVoiceFallbacks)+len(configured))
	for language, voice := range defaultVoiceFallbacks {
		effective[language] = voice
	}
	for language, voice := range configured {
		key := baseVoiceLanguage(language)
		if key == "" || strings.TrimSpace(voice) == "" {
			continue
		}
		effective[key] = strings.TrimSpace(voice)
	}
	return &fallbackVoiceTTSProvider{inner: inner, fallbacks: effective, log: log}
}

func (p *fallbackVoiceTTSProvider) Synthesize(ctx context.Context, in voiceover.TTSInput) (voiceover.TTSOutput, error) {
	out, err := p.inner.Synthesize(ctx, in)
	if err == nil {
		return out, nil
	}
	// A production run may require a specific voice. When this switch is set,
	// preserve the primary voice's error instead of silently changing the
	// speaker; the caller's language gate remains authoritative.
	disableFallback := strings.TrimSpace(os.Getenv("VELOX_TTS_DISABLE_VOICE_FALLBACK"))
	if strings.EqualFold(disableFallback, "true") || disableFallback == "1" {
		return out, err
	}
	// A cancelled or expired caller context is not a voice problem: retrying
	// with another voice would spend the same dead budget and double-count the
	// failure against provider health.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return out, err
	}
	language := baseVoiceLanguage(string(in.Language))
	fallback, ok := p.fallbacks[language]
	if !ok {
		return out, err
	}
	if strings.EqualFold(fallback, in.Voice) {
		// A configured fallback that repeats the primary voice is dead: the
		// retry would spend the same failing voice twice. This is the shape the
		// 2026-12-06 config had (it → fr-FR-RemyMultilingualNeural, the same
		// Remy the Italian run uses). Replace it with the built-in native voice
		// when that one is genuinely different; otherwise stay terminal.
		builtin, hasBuiltin := defaultVoiceFallbacks[language]
		if !hasBuiltin || strings.EqualFold(builtin, in.Voice) {
			return out, err
		}
		fallback = builtin
	}
	retryInput := in
	retryInput.Voice = fallback
	fallbackOut, fallbackErr := p.inner.Synthesize(ctx, retryInput)
	if fallbackErr == nil {
		p.log.Warn("voiceover TTS primary voice failed; fallback voice succeeded",
			zap.String("language", string(in.Language)),
			zap.String("primary_voice", in.Voice),
			zap.String("fallback_voice", fallback),
			zap.Error(err),
		)
		return fallbackOut, nil
	}
	return out, fmt.Errorf("voice %q failed (%w); fallback voice %q also failed: %w", in.Voice, err, fallback, fallbackErr)
}

// baseVoiceLanguage normalizes a language or locale tag to its base code
// ("pt-BR" → "pt"), matching the bridge's own normalization.
func baseVoiceLanguage(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(value, "_", "-")))
	if normalized == "" {
		return ""
	}
	return strings.SplitN(normalized, "-", 2)[0]
}
