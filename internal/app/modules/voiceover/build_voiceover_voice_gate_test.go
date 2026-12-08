package voiceover

import (
	"context"
	"errors"
	"testing"

	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio/voicelanguage"
	"go.uber.org/zap"
)

type countingTTS struct {
	calls int
	voice string
}

func (c *countingTTS) Synthesize(context.Context, voiceover.TTSInput) (voiceover.TTSOutput, error) {
	c.calls++
	return voiceover.TTSOutput{}, nil
}

func TestVoiceLanguageGateFailsClosedBeforeProvider(t *testing.T) {
	inner := &countingTTS{}
	gate := newVoiceLanguageGateTTSProvider(inner, zap.NewNop())
	_, err := gate.Synthesize(context.Background(), voiceover.TTSInput{
		Voice:    "fr-FR-RemyMultilingualNeural",
		Language: "it-IT",
	})
	var unsupported *voicelanguage.UnsupportedError
	if !errors.As(err, &unsupported) {
		t.Fatalf("Synthesize error = %v, want TTS_VOICE_LANGUAGE_UNSUPPORTED", err)
	}
	if inner.calls != 0 {
		t.Fatalf("provider called %d times for an unsupported pair; retries must not start", inner.calls)
	}
}

func TestVoiceLanguageGateAllowsFrenchRemy(t *testing.T) {
	inner := &countingTTS{}
	gate := newVoiceLanguageGateTTSProvider(inner, zap.NewNop())
	if _, err := gate.Synthesize(context.Background(), voiceover.TTSInput{
		Voice:    "fr-FR-RemyMultilingualNeural",
		Language: "fr-FR",
	}); err != nil {
		t.Fatalf("French Remy rejected: %v", err)
	}
	if inner.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", inner.calls)
	}
}
