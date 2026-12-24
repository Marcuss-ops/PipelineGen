package drive

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"go.uber.org/zap"
)

func (m *CanonicalAssetMaterializer) driveDigestPath(driveFileID string) string {
	safe := true
	for _, r := range driveFileID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			safe = false
		}
	}
	name := driveFileID
	if !safe {
		// The digest SSOT owns the algorithm: a direct crypto/sha256 import in
		// this package is a hard architecture gate (godlike/06).
		name = "h-" + digest.SHA256String(driveFileID)
	}
	return filepath.Join(m.driveIndexDir(), name)
}

// lookupDriveDigest returns the digest a previous download recorded for this
// Drive id, or "" when the id was never materialized here. A read error is
// indistinguishable from a miss on purpose: the index is an optimisation, so a
// missing or unreadable pointer falls through to the normal resolution path.
func (m *CanonicalAssetMaterializer) lookupDriveDigest(driveFileID string) string {
	driveFileID = strings.TrimSpace(driveFileID)
	if driveFileID == "" {
		return ""
	}
	raw, err := os.ReadFile(m.driveDigestPath(driveFileID))
	if err != nil {
		return ""
	}
	return cleanExpectedSHA256(strings.TrimSpace(string(raw)))
}

// recordDriveDigest writes the join atomically. A failure is logged and
// ignored: the bytes are already safely cached under their content address, so
// the only cost of a missing pointer is one extra Cache lookup next time.
func (m *CanonicalAssetMaterializer) recordDriveDigest(driveFileID, digest string) {
	driveFileID = strings.TrimSpace(driveFileID)
	digest = cleanExpectedSHA256(strings.TrimSpace(digest))
	if driveFileID == "" || digest == "" {
		return
	}
	path := m.driveDigestPath(driveFileID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.log.Warn("canonical_materializer.drive_index.mkdir", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".digest-*.tmp")
	if err != nil {
		m.log.Warn("canonical_materializer.drive_index.create", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.WriteString(digest); err != nil {
		_ = tmp.Close()
		m.log.Warn("canonical_materializer.drive_index.write", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	if err := tmp.Close(); err != nil {
		m.log.Warn("canonical_materializer.drive_index.close", zap.String("drive_file_id", driveFileID), zap.Error(err))
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		m.log.Warn("canonical_materializer.drive_index.rename", zap.String("drive_file_id", driveFileID), zap.Error(err))
	}
}

// legacyPath returns scratch/assets/<assetID><ext> (used when
// expectedSHA256 is not known — a transitional path).
func (m *CanonicalAssetMaterializer) legacyPath(assetID, ext string) string {
	return filepath.Join(m.scratchDir, "assets", assetID+ext)
}

// ── helpers ─────────────────────────────────────────────────────────

// contentVerifier returns the materializer's verifier, tolerating a
// zero-value materializer (a nil verifier still hashes correctly, it just
// loses the memo).
func (m *CanonicalAssetMaterializer) contentVerifier() *digest.Verifier {
	if m == nil {
		return nil
	}
	return m.verifier
}

// copyFile copies src to dst (used as a fallback when os.Rename fails
// across device boundaries).

// cleanExpectedSHA256 returns the value when it is a canonical 64-char
// lowercase hex SHA-256, and "" otherwise. A prefixed, uppercase, or
// legacy hash must never be used for content-addressed caching.
func cleanExpectedSHA256(s string) string {
	if len(s) != 64 {
		return ""
	}
	for i := 0; i < 64; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ""
		}
	}
	return s
}
