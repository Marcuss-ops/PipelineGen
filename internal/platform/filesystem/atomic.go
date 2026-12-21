package filesystem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// PublishStagedFile publishes a fully written staged file at destPath without
// ever replacing different bytes. The staged file must live on the same
// filesystem as destPath. os.Link is atomic and fails with EEXIST when another
// producer wins, so the first verified writer commits and every later writer
// either observes identical bytes (dedup success) or fails closed on a
// conflicting variant.
//
// expectedSHA256 and expectedSize are the certified identity the caller
// verified while writing stagedPath. An empty expectedSHA256 hashes stagedPath
// here. A destination that already exists is re-hashed before it is accepted
// as an identical result; a different digest/size is an error and is never
// overwritten.
func PublishStagedFile(stagedPath, destPath, expectedSHA256 string, expectedSize int64) (string, int64, error) {
	stagedPath = strings.TrimSpace(stagedPath)
	destPath = strings.TrimSpace(destPath)
	if stagedPath == "" || destPath == "" {
		return "", 0, fmt.Errorf("publish staged file: staged and destination paths are required")
	}
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))

	info, err := os.Stat(stagedPath)
	if err != nil {
		return "", 0, fmt.Errorf("publish staged file: stat staged %s: %w", stagedPath, err)
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("publish staged file: staged %s is not a regular file", stagedPath)
	}
	if expectedSize > 0 && info.Size() != expectedSize {
		return "", 0, fmt.Errorf("publish staged file: staged size %d, want %d", info.Size(), expectedSize)
	}
	if expectedSHA256 == "" {
		sha, size, err := digest.SHA256File(stagedPath)
		if err != nil {
			return "", 0, fmt.Errorf("publish staged file: hash staged %s: %w", stagedPath, err)
		}
		expectedSHA256 = strings.ToLower(sha)
		expectedSize = size
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", 0, fmt.Errorf("publish staged file: create destination directory: %w", err)
	}
	if err := os.Link(stagedPath, destPath); err == nil {
		syncPublishedDir(filepath.Dir(destPath))
		return expectedSHA256, expectedSize, nil
	} else if !errors.Is(err, os.ErrExist) {
		return "", 0, fmt.Errorf("publish staged file: link %s -> %s: %w", stagedPath, destPath, err)
	}

	existingSHA, existingSize, err := digest.SHA256File(destPath)
	if err != nil {
		return "", 0, fmt.Errorf("publish staged file: verify existing %s: %w", destPath, err)
	}
	if existingSize != expectedSize || !strings.EqualFold(existingSHA, expectedSHA256) {
		return "", 0, fmt.Errorf("publish staged file: destination %s already holds different bytes (sha256=%s size=%d, want sha256=%s size=%d)",
			destPath, existingSHA, existingSize, expectedSHA256, expectedSize)
	}
	return strings.ToLower(existingSHA), existingSize, nil
}

// syncPublishedDir best-effort fsyncs the destination directory so the new
// directory entry survives a crash once the caller records the receipt.
func syncPublishedDir(dir string) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = f.Sync()
	_ = f.Close()
}
