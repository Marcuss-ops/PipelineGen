package voiceover

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"go.uber.org/zap"
)

// fallbackFakeTTS records the voice of every call and fails the voices listed
// in failVoices.
type fallbackFakeTTS struct {
	mu         sync.Mutex
	voices     []string
	failVoices map[string]error
}

func (f *fallbackFakeTTS) Synthesize(_ context.Context, in voiceover.TTSInput) (voiceover.TTSOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.voices = append(f.voices, in.Voice)
	if err, ok := f.failVoices[in.Voice]; ok {
		return voiceover.TTSOutput{}, err
	}
	return voiceover.TTSOutput{LocalPath: "chunk.mp3", Voice: in.Voice}, nil
}

func (f *fallbackFakeTTS) calledVoices() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.voices...)
}

func TestFallbackVoiceRetriesOneChunkWithNativeVoice(t *testing.T) {
	primary := "fr-FR-RemyMultilingualNeural"
	fake := &fallbackFakeTTS{failVoices: map[string]error{
		primary: errors.New("synthesize returned 422: voice language mismatch"),
	}}
	provider := newFallbackVoiceTTSProvider(fake, nil, zap.NewNop())

	out, err := provider.Synthesize(context.Background(), voiceover.TTSInput{
		Text:     "Testo italiano.",
		Language: voiceover.Language("it"),
		Voice:    primary,
	})
	if err != nil {
		t.Fatalf("fallback should have recovered the chunk: %v", err)
	}
	if out.Voice != "it-IT-DiegoNeural" {
		t.Fatalf("fallback voice=%q want it-IT-DiegoNeural", out.Voice)
	}
	got := fake.calledVoices()
	if len(got) != 2 || got[0] != primary || got[1] != "it-IT-DiegoNeural" {
		t.Fatalf("calls=%v want [%s it-IT-DiegoNeural]", got, primary)
	}
}

func TestFallbackVoiceIsNotUsedWhenPrimarySucceeds(t *testing.T) {
	primary := "fr-FR-RemyMultilingualNeural"
	fake := &fallbackFakeTTS{}
	provider := newFallbackVoiceTTSProvider(fake, nil, zap.NewNop())

	if _, err := provider.Synthesize(context.Background(), voiceover.TTSInput{
		Text:     "Testo italiano.",
		Language: voiceover.Language("it"),
		Voice:    primary,
	}); err != nil {
		t.Fatal(err)
	}
	got := fake.calledVoices()
	if len(got) != 1 || got[0] != primary {
		t.Fatalf("calls=%v want a single primary call", got)
	}
}

func TestFallbackVoiceSkipsCancelledContext(t *testing.T) {
	fake := &fallbackFakeTTS{failVoices: map[string]error{
		"it-IT-DiegoNeural": context.Canceled,
	}}
	provider := newFallbackVoiceTTSProvider(fake, nil, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := provider.Synthesize(ctx, voiceover.TTSInput{
		Text:     "Testo italiano.",
		Language: voiceover.Language("it"),
		Voice:    "it-IT-DiegoNeural",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
	if got := fake.calledVoices(); len(got) != 1 {
		t.Fatalf("calls=%v want no fallback attempt after a cancel", got)
	}
}

func TestFallbackVoiceLeavesUnmappedLanguagesTerminal(t *testing.T) {
	fake := &fallbackFakeTTS{failVoices: map[string]error{
		"en-CA-LiamNeural": errors.New("edge tts 500"),
	}}
	provider := newFallbackVoiceTTSProvider(fake, nil, zap.NewNop())

	_, err := provider.Synthesize(context.Background(), voiceover.TTSInput{
		Text:     "English.",
		Language: voiceover.Language("en"),
		Voice:    "en-CA-LiamNeural",
	})
	if err == nil {
		t.Fatal("expected the primary failure to surface")
	}
	if got := fake.calledVoices(); len(got) != 1 {
		t.Fatalf("calls=%v want a single call for a language with no fallback", got)
	}
}

// TestFallbackVoiceReplacesConfiguredPrimaryWithBuiltinDefault pins the
// 2026-12-06 config drift: `it: fr-FR-RemyMultilingualNeural` named the same
// Remy voice the Italian run uses, so the fallback was silently dead. The
// runtime guard must substitute the built-in native voice instead of retrying
// the failing voice.
func TestFallbackVoiceReplacesConfiguredPrimaryWithBuiltinDefault(t *testing.T) {
	primary := "fr-FR-RemyMultilingualNeural"
	fake := &fallbackFakeTTS{failVoices: map[string]error{
		primary: errors.New("synthesize returned 422: voice language mismatch"),
	}}
	provider := newFallbackVoiceTTSProvider(fake, map[string]string{"it": primary}, zap.NewNop())

	out, err := provider.Synthesize(context.Background(), voiceover.TTSInput{
		Text:     "Testo italiano.",
		Language: voiceover.Language("it"),
		Voice:    primary,
	})
	if err != nil {
		t.Fatalf("a same-voice fallback must degrade to the built-in native voice: %v", err)
	}
	if out.Voice != "it-IT-DiegoNeural" {
		t.Fatalf("fallback voice=%q want the built-in it-IT-DiegoNeural", out.Voice)
	}
	got := fake.calledVoices()
	if len(got) != 2 || got[0] != primary || got[1] != "it-IT-DiegoNeural" {
		t.Fatalf("calls=%v want [%s it-IT-DiegoNeural]", got, primary)
	}
}

func TestFallbackVoiceConfigurationOverridesDefault(t *testing.T) {
	fake := &fallbackFakeTTS{failVoices: map[string]error{
		"fr-FR-RemyMultilingualNeural": errors.New("edge tts 500"),
	}}
	provider := newFallbackVoiceTTSProvider(fake, map[string]string{"IT": "it-IT-ElsaNeural"}, zap.NewNop())

	out, err := provider.Synthesize(context.Background(), voiceover.TTSInput{
		Text:     "Testo italiano.",
		Language: voiceover.Language("it-IT"),
		Voice:    "fr-FR-RemyMultilingualNeural",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Voice != "it-IT-ElsaNeural" {
		t.Fatalf("voice=%q want the configured it-IT-ElsaNeural", out.Voice)
	}
	got := fake.calledVoices()
	if len(got) != 2 || !strings.EqualFold(got[1], "it-IT-ElsaNeural") {
		t.Fatalf("calls=%v want configured fallback", got)
	}
}
