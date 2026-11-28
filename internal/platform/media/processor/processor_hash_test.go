package processor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
)

func TestHashStepReturnsCanonicalSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asset.mp4")
	content := []byte("canonical media identity")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	want, _, err := digest.SHA256File(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (&Processor{log: zap.NewNop()}).hashStep(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || !digest.IsCanonicalSHA256(got) {
		t.Fatalf("hashStep() = %q, want canonical SHA-256 %q", got, want)
	}
}
