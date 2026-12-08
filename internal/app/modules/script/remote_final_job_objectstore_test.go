package script

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

func TestVerifyFinalJobLocalSourceMatchesCertifiedBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	content := []byte("certified clip bytes")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	sha, size, err := digest.SHA256File(path)
	if err != nil {
		t.Fatalf("hash fixture: %v", err)
	}
	if err := verifyFinalJobLocalSource(path, sha, size); err != nil {
		t.Fatalf("matching source rejected: %v", err)
	}
}

func TestVerifyFinalJobLocalSourceRejectsOverwrittenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("different clip"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	expected := strings.Repeat("a", 64)
	err := verifyFinalJobLocalSource(path, expected, 0)
	if !errors.Is(err, ErrFinalJobLocalAssetMismatch) {
		t.Fatalf("mismatch error = %v, want LOCAL_ASSET_MISMATCH", err)
	}
}

func TestVerifyFinalJobLocalSourceRejectsSizeMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	sha, size, _ := digest.SHA256File(path)
	if err := verifyFinalJobLocalSource(path, sha, size+1); !errors.Is(err, ErrFinalJobLocalAssetMismatch) {
		t.Fatalf("size mismatch error = %v, want LOCAL_ASSET_MISMATCH", err)
	}
}

func TestVerifyFinalJobLocalSourceRejectsMissingFile(t *testing.T) {
	err := verifyFinalJobLocalSource(filepath.Join(t.TempDir(), "gone.mp4"), strings.Repeat("a", 64), 0)
	if !errors.Is(err, ErrFinalJobLocalAssetMismatch) {
		t.Fatalf("missing file error = %v, want LOCAL_ASSET_MISMATCH", err)
	}
}

func TestVerifyFinalJobLocalSourceRejectsUncertifiedDigest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if err := verifyFinalJobLocalSource(path, "", 0); err == nil {
		t.Fatal("empty certified digest accepted")
	}
}
