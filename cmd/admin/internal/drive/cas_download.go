// Content-addressed, atomic storage for Drive clips.
//
// The local filesystem used to be an index by filename: two Drive files named
// clip_08.mp4 in the same local_subdir wrote the same path, and an interrupted
// io.Copy left a truncated file at a path the catalog called certified. The
// path is now derived only from the SHA-256 of the bytes, and the final name is
// published with one rename after fsync, so a visible CAS file is complete.

package drive

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

var casExtensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// downloadDriveClipToCAS streams src into a temp file under casDir, computing
// the content address as it goes, then publishes it atomically at
// <casDir>/<sha[:2]>/<sha><ext>. A failed or short download leaves no final
// file. expectedSize > 0 is checked against the served bytes (Drive metadata).
//
// If the address already exists, its bytes are verified before reuse; a
// corrupt existing file is replaced, never trusted by name.
func downloadDriveClipToCAS(casDir string, src io.Reader, ext string, expectedSize int64) (localPath, contentSHA string, size int64, err error) {
	casDir = strings.TrimSpace(casDir)
	if casDir == "" {
		return "", "", 0, fmt.Errorf("CAS directory is required")
	}
	if src == nil {
		return "", "", 0, fmt.Errorf("download source is required")
	}
	ext = normalizeCASExtension(ext)
	if err := os.MkdirAll(casDir, 0o755); err != nil {
		return "", "", 0, fmt.Errorf("create CAS directory: %w", err)
	}

	tmp, err := os.CreateTemp(casDir, ".part-*")
	if err != nil {
		return "", "", 0, fmt.Errorf("create CAS temp file: %w", err)
	}
	tmpName := tmp.Name()
	published := false
	defer func() {
		_ = tmp.Close()
		if !published {
			_ = os.Remove(tmpName)
		}
	}()

	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(tmp, h), src)
	if err != nil {
		return "", "", 0, fmt.Errorf("stream Drive clip: %w", err)
	}
	if size <= 0 {
		return "", "", 0, fmt.Errorf("Drive clip is empty")
	}
	if expectedSize > 0 && size != expectedSize {
		return "", "", 0, fmt.Errorf("Drive clip size %d does not match metadata size %d", size, expectedSize)
	}
	if err := tmp.Sync(); err != nil {
		return "", "", 0, fmt.Errorf("fsync CAS temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", "", 0, fmt.Errorf("close CAS temp file: %w", err)
	}

	contentSHA = hex.EncodeToString(h.Sum(nil))
	finalDir := filepath.Join(casDir, contentSHA[:2])
	if err := os.MkdirAll(finalDir, 0o755); err != nil {
		return "", "", 0, fmt.Errorf("create CAS shard: %w", err)
	}
	finalPath := filepath.Join(finalDir, contentSHA+ext)

	if info, statErr := os.Stat(finalPath); statErr == nil && info.Mode().IsRegular() {
		computed, existingSize, hashErr := digest.SHA256File(finalPath)
		if hashErr == nil && strings.EqualFold(computed, contentSHA) {
			// Same content address: the bytes are identical by definition, so
			// the temp copy can be discarded.
			return finalPath, contentSHA, existingSize, nil
		}
		_ = os.Remove(finalPath)
	}
	if err := os.Rename(tmpName, finalPath); err != nil {
		return "", "", 0, fmt.Errorf("publish CAS file: %w", err)
	}
	published = true
	return finalPath, contentSHA, size, nil
}

func normalizeCASExtension(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if !casExtensionPattern.MatchString(ext) {
		return ".bin"
	}
	return ext
}
