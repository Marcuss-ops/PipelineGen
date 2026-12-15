package scriptgeneration

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type checkpointFingerprintGenerator struct{ expected string }

func (g checkpointFingerprintGenerator) Generate(context.Context, VoiceoverInput) (AudioReference, error) {
	return AudioReference{}, nil
}

func (g checkpointFingerprintGenerator) ExpectedSynthesisFingerprint(context.Context, VoiceoverInput) (string, error) {
	return g.expected, nil
}

func TestValidateCheckpointVoiceoversRequiresMatchingProfileAndBytes(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "voiceover.mp3")
	contents := []byte("certified voiceover bytes")
	require.NoError(t, os.WriteFile(file, contents, 0o600))
	hash, _, err := digest.SHA256File(file)
	require.NoError(t, err)

	ref := AudioReference{
		ID: "asset-1", FilePath: file, SynthesisFingerprint: "profile-v1", ArtifactSHA256: hash,
	}
	newResult := func(audio AudioReference) *contract.GenerateResult {
		return &contract.GenerateResult{Scenes: []contract.Scene{{
			ID: "scene-1", Text: map[Language]string{"it": "Ciao."},
			Voiceover: map[Language]AudioReference{"it": audio},
		}}}
	}
	request := contract.GenerateRequest{SourceLanguage: "it", Languages: []Language{"it"}}
	routing := kernelscript.ArtifactRoutingContext{Project: "test-project"}

	t.Run("matching fingerprint and bytes are reusable", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		result := newResult(ref)
		runner.validateCheckpointVoiceovers(ctx, "run-1", request, routing, result)
		require.Equal(t, ref, result.Scenes[0].Voiceover["it"])
	})

	t.Run("different pitch/profile is regenerated", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v2"}, log: zap.NewNop()}
		result := newResult(ref)
		runner.validateCheckpointVoiceovers(ctx, "run-1", request, routing, result)
		_, exists := result.Scenes[0].Voiceover["it"]
		require.False(t, exists)
	})

	t.Run("tampered artifact is regenerated", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		result := newResult(ref)
		require.NoError(t, os.WriteFile(file, []byte("changed bytes"), 0o600))
		runner.validateCheckpointVoiceovers(ctx, "run-1", request, routing, result)
		_, exists := result.Scenes[0].Voiceover["it"]
		require.False(t, exists)
	})

	t.Run("legacy reference without identity is regenerated", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		legacy := AudioReference{ID: "legacy"}
		result := newResult(legacy)
		runner.validateCheckpointVoiceovers(ctx, "run-1", request, routing, result)
		_, exists := result.Scenes[0].Voiceover["it"]
		require.False(t, exists)
	})

	t.Run("force refresh invalidates even a matching checkpoint", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		force := request
		force.ForceRefresh = true
		oldRunRef := ref
		oldRunRef.SynthesisRunID = "previous-run"
		result := newResult(oldRunRef)
		runner.validateCheckpointVoiceovers(ctx, "run-1", force, routing, result)
		_, exists := result.Scenes[0].Voiceover["it"]
		require.False(t, exists)
	})

	t.Run("invalidation_scope tts invalidates checkpoint", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		scoped := request
		scoped.InvalidationScope = []string{"tts"}
		oldRunRef := ref
		oldRunRef.SynthesisRunID = "previous-run"
		result := newResult(oldRunRef)
		runner.validateCheckpointVoiceovers(ctx, "run-1", scoped, routing, result)
		_, exists := result.Scenes[0].Voiceover["it"]
		require.False(t, exists)
	})

	t.Run("force refresh preserves audio already synthesized in this run", func(t *testing.T) {
		runner := &Runner{voiceoverGen: checkpointFingerprintGenerator{expected: "profile-v1"}, log: zap.NewNop()}
		force := request
		force.ForceRefresh = true
		require.NoError(t, os.WriteFile(file, contents, 0o600))
		currentRunRef := ref
		currentRunRef.SynthesisRunID = "run-1"
		result := newResult(currentRunRef)
		runner.validateCheckpointVoiceovers(ctx, "run-1", force, routing, result)
		require.Equal(t, currentRunRef, result.Scenes[0].Voiceover["it"])
	})
}

// TestBuildVoiceoverWorkRequiresVerifiedReferenceIdentity pins the single
// reuse predicate: a bare asset ID never skips synthesis, even when a caller
// reaches buildVoiceoverWorkForLanguages without validateCheckpointVoiceovers.
func TestBuildVoiceoverWorkRequiresVerifiedReferenceIdentity(t *testing.T) {
	scene := func(ref AudioReference) contract.Scene {
		return contract.Scene{
			ID:        "scene-1",
			Text:      map[Language]string{"it": "Ciao."},
			Voiceover: map[Language]AudioReference{"it": ref},
		}
	}

	legacy := scene(AudioReference{ID: "legacy-asset"})
	work := buildVoiceoverWorkForLanguages([]contract.Scene{legacy}, "it", []Language{"it"}, nil)
	require.Len(t, work, 1, "an ID-only reference must not be reused")

	verified := scene(AudioReference{
		ID:                   "asset-1",
		FilePath:             "/tmp/voiceover.mp3",
		SynthesisFingerprint: "profile-v1",
		ArtifactSHA256:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	})
	work = buildVoiceoverWorkForLanguages([]contract.Scene{verified}, "it", []Language{"it"}, nil)
	require.Empty(t, work, "a reference with fingerprint, SHA and path is reusable")
}
