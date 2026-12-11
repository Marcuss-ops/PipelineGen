package extract

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
)

// The certifier replaces the cutter's bytes with the canonical normalize when
// the first packet PTS is not zero. A commit that reused the cutter's hash and
// size would describe a file nobody uploaded (ticket
// 2026-12-11-saucedat-stock/01).
func TestRefreshCertifiedClipBytesForcesHashOfNormalizedBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	normalized := []byte("post-normalize-bytes")
	if err := os.WriteFile(path, normalized, 0o644); err != nil {
		t.Fatalf("write clip: %v", err)
	}

	item := core.CutItemResult{OutputPath: path, SizeBytes: 3, SHA256Hex: "hash-of-the-pre-repair-file"}
	runner := &fakeStepRunner{}
	if err := refreshCertifiedClipBytes(runner, &item); err != nil {
		t.Fatalf("refreshCertifiedClipBytes: %v", err)
	}
	if item.SizeBytes != int64(len(normalized)) {
		t.Fatalf("size = %d, want %d (the normalized bytes)", item.SizeBytes, len(normalized))
	}
	if item.SHA256Hex != "" {
		t.Fatalf("hash = %q, want empty so resolveClipHash re-hashes the repaired file", item.SHA256Hex)
	}

	hash, err := resolveClipHash(context.Background(), runner, nil, "artifact-1", item, 0)
	if err != nil {
		t.Fatalf("resolveClipHash: %v", err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(normalized))
	if hash != want {
		t.Fatalf("hash = %q, want %q", hash, want)
	}
}
