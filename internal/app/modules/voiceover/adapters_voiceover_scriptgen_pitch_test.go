package voiceover

import (
	"context"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	voiceover "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
	"go.uber.org/zap"
)

func TestScriptVoiceoverGeneratorForwardsConfiguredPitch(t *testing.T) {
	t.Parallel()

	exec := &capturingVoiceoverExecutor{}
	g := NewScriptVoiceoverGenerator(exec, t.TempDir(), zap.NewNop())
	g.ConfigureVoices(map[string]string{"it": "it-IT-GiuseppeMultilingualNeural"})
	g.ConfigurePitches(map[string]string{"it": "-12hz"})

	if _, err := g.Generate(context.Background(), scriptgen.VoiceoverInput{
		SceneID:  "scene-0",
		Language: "it",
		Text:     "ciao mondo",
		Project:  "project",
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if exec.cmd == nil {
		t.Fatal("executor did not receive a command")
	}
	if exec.cmd.Voice != "it-IT-GiuseppeMultilingualNeural" {
		t.Errorf("cmd.Voice = %q, want the configured Giuseppe voice", exec.cmd.Voice)
	}
	if exec.cmd.TTSPitch != "-12Hz" {
		t.Errorf("cmd.TTSPitch = %q, want canonical -12Hz", exec.cmd.TTSPitch)
	}
}

func TestScriptVoiceoverGeneratorRejectsInvalidPitchBeforeTTS(t *testing.T) {
	t.Parallel()

	exec := &capturingVoiceoverExecutor{}
	g := NewScriptVoiceoverGenerator(exec, t.TempDir(), zap.NewNop())
	g.ConfigurePitches(map[string]string{"it": "-101Hz"})

	_, err := g.Generate(context.Background(), scriptgen.VoiceoverInput{
		SceneID:  "scene-0",
		Language: "it",
		Text:     "ciao mondo",
		Project:  "project",
	})
	if err == nil || !strings.Contains(err.Error(), "invalid TTS pitch") {
		t.Fatalf("Generate error = %v, want invalid TTS pitch", err)
	}
	if exec.calls != 0 {
		t.Fatalf("executor called %d times, want 0 (pitch must fail before TTS)", exec.calls)
	}
}

func TestVoiceoverPitchSeparatesCacheFingerprint(t *testing.T) {
	t.Parallel()

	natural := voiceover.VoiceoverPostPolicy{
		Rate:    "+0%",
		Silence: capabilityaudio.SilenceRemovalPolicy{},
	}
	basso := natural
	basso.Pitch = "-12Hz"

	if natural.Fingerprint() == basso.Fingerprint() {
		t.Fatal("two pitch tones of the same voice produced the same cache fingerprint")
	}
	if strings.Contains(natural.Fingerprint(), "pitch=") {
		t.Fatalf("an empty pitch must keep the pre-pitch cache key, got %q", natural.Fingerprint())
	}
	if !strings.Contains(basso.Fingerprint(), "pitch=-12Hz") {
		t.Fatalf("explicit pitch missing from fingerprint %q", basso.Fingerprint())
	}
}
