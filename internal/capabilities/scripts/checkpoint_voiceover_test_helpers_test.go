package scriptgeneration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func checkpointTestFingerprint(input VoiceoverInput) string {
	return digest.SHA256String(strings.Join([]string{input.SceneID, string(input.Language), input.Text}, "\x00"))
}

func checkpointTestAudioReference(input VoiceoverInput, id string) AudioReference {
	fingerprint := checkpointTestFingerprint(input)
	path := filepath.Join(os.TempDir(), "pipelinegen-checkpoint-tests", fmt.Sprintf("%s-%s.mp3", input.SceneID, input.Language))
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	contents := []byte("checkpoint-test-audio:" + fingerprint)
	_ = os.WriteFile(path, contents, 0o600)
	hash, _, _ := digest.SHA256File(path)
	return AudioReference{
		ID: id, FilePath: path, Duration: 1, SynthesisFingerprint: fingerprint,
		SynthesisRunID: input.RunID, ArtifactSHA256: hash,
	}
}
