// Package app — TTS voice/language gate.
//
// This wrapper runs before the retry, fallback and chunking wrappers. A pair
// the certification matrix rejects is a deterministic contract error, not a
// transient provider failure: it must consume zero attempts and produce zero
// audio in the wrong language.

package voiceover

import (
	"context"

	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio/voicelanguage"
	"go.uber.org/zap"
)

var _ voiceover.TTSProvider = (*voiceLanguageGateTTSProvider)(nil)

type voiceLanguageGateTTSProvider struct {
	inner voiceover.TTSProvider
	log   *zap.Logger
}

func newVoiceLanguageGateTTSProvider(inner voiceover.TTSProvider, log *zap.Logger) voiceover.TTSProvider {
	if inner == nil {
		panic("app.newVoiceLanguageGateTTSProvider: inner is required (TTSProvider)")
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &voiceLanguageGateTTSProvider{inner: inner, log: log}
}

func (p *voiceLanguageGateTTSProvider) Synthesize(ctx context.Context, in voiceover.TTSInput) (voiceover.TTSOutput, error) {
	if err := voicelanguage.Validate(string(in.Language), in.Voice); err != nil {
		p.log.Error("voiceover TTS voice/language pair refused before provider",
			zap.String("language", string(in.Language)),
			zap.String("voice", in.Voice),
			zap.Error(err))
		return voiceover.TTSOutput{}, err
	}
	return p.inner.Synthesize(ctx, in)
}
