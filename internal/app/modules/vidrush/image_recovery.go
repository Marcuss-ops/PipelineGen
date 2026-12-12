// Package vidrush — image_recovery.go owns the LOCAL-FIRST resolution of an
// entity image: the bytes this host already has, then the permanent Drive
// archive, and only then the Internet.
//
// Ticket 01 (2026-12-07) requires that a library image recovered after a cache
// wipe does not repeat the Internet search. The catalog row carries the
// content address (SHA-256) and, once the archive worker has run, the Drive
// locator — which is exactly the information needed to rehydrate the bytes
// without contacting a search provider.
package vidrush

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
	"go.uber.org/zap"
)

// imageDriveRecovery is the narrow Drive rehydration surface acquisition
// needs: given a Drive file id and the expected content address, return
// verified local bytes. The concrete implementation is
// *drive.CanonicalAssetMaterializer — the canonical mechanic every other
// consumer uses — and the interface keeps the provider testable without a
// live Drive stack.
type imageDriveRecovery interface {
	Materialize(ctx context.Context, req drive.MaterializeRequest) (*drive.MaterializeResult, error)
}

// buildVidRushImageDriveMaterializer builds the optional Drive rehydration
// surface. Nil reader (no Drive in this deployment) keeps acquisition at
// CAS → Internet: a recovery attempt must never make the provider fail.
func buildVidRushImageDriveMaterializer(cfg *config.Config, reader drive.Reader, log *zap.Logger) imageDriveRecovery {
	if reader == nil || cfg == nil {
		return nil
	}
	scratch := filepath.Join(cfg.Storage.AbsDataDir(), "tmp", "image-archive")
	materializer, err := drive.NewCanonicalAssetMaterializer(reader, scratch, log)
	if err != nil {
		if log != nil {
			log.Warn("vidrush image provider: Drive recovery unavailable", zap.Error(err))
		}
		return nil
	}
	return materializer
}

// acquireFromLocalCAS answers acquisition from bytes this host already holds:
// the CAS object named by the candidate's content address, or the path the
// catalog provided. The content address is mandatory — bytes nobody can name
// are not a reuse decision.
func (p *vidRushInternetImageProvider) acquireFromLocalCAS(candidate scriptpkg.SegmentAssetCandidate) (scriptports.LocalArtifact, bool) {
	contentSHA256 := asset.ResolveContentAddress(candidate.ContentSHA256)
	if contentSHA256 == "" {
		return scriptports.LocalArtifact{}, false
	}
	if p != nil && p.cas != nil {
		if path, err := p.cas.LocalPath(contentSHA256); err == nil && localImageMatchesAddress(path, contentSHA256) {
			return vidRushLocalArtifact(candidate, path, contentSHA256), true
		}
	}
	if path := strings.TrimSpace(candidate.LocalPath); localImageMatchesAddress(path, contentSHA256) {
		return vidRushLocalArtifact(candidate, path, contentSHA256), true
	}
	return scriptports.LocalArtifact{}, false
}

func localImageMatchesAddress(path, expected string) bool {
	expected = asset.ResolveContentAddress(expected)
	if expected == "" || strings.TrimSpace(path) == "" {
		return false
	}
	actual, size, err := digest.SHA256File(path)
	return err == nil && size > 0 && strings.EqualFold(actual, expected)
}

// acquireFromDrive rehydrates the archived copy: same content address, bytes
// downloaded from the Drive file id and verified against that address. Any
// failure (no locator, hash mismatch, Drive unreachable) falls through to the
// Internet path instead of failing acquisition.
func (p *vidRushInternetImageProvider) acquireFromDrive(ctx context.Context, candidate scriptpkg.SegmentAssetCandidate) (scriptports.LocalArtifact, bool) {
	if p == nil || p.drive == nil {
		return scriptports.LocalArtifact{}, false
	}
	contentSHA256 := asset.ResolveContentAddress(candidate.ContentSHA256)
	if contentSHA256 == "" {
		return scriptports.LocalArtifact{}, false
	}
	fileID, err := urlutil.FileIDFromDriveLink(strings.TrimSpace(candidate.DriveLink))
	if err != nil || strings.TrimSpace(fileID) == "" {
		return scriptports.LocalArtifact{}, false
	}
	result, err := p.drive.Materialize(ctx, drive.MaterializeRequest{
		AssetID:        strings.TrimSpace(candidate.AssetID),
		DriveFileID:    fileID,
		ExpectedSHA256: contentSHA256,
		Extension:      vidRushImageExtension(candidate),
	})
	if err != nil {
		if p.log != nil {
			p.log.Warn("vidrush image provider: Drive recovery failed; falling back to the provider",
				zap.String("asset_id", candidate.AssetID),
				zap.String("drive_file_id", fileID),
				zap.Error(err))
		}
		return scriptports.LocalArtifact{}, false
	}
	if result == nil || !fileHasBytes(result.LocalPath) {
		return scriptports.LocalArtifact{}, false
	}
	if !strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(result.SHA256), "sha256:"), contentSHA256) {
		if p.log != nil {
			p.log.Warn("vidrush image provider: Drive recovery returned other bytes",
				zap.String("asset_id", candidate.AssetID),
				zap.String("expected", contentSHA256),
				zap.String("actual", result.SHA256))
		}
		return scriptports.LocalArtifact{}, false
	}
	if p.log != nil {
		p.log.Info("vidrush image provider: recovered archived image from Drive",
			zap.String("asset_id", candidate.AssetID),
			zap.String("content_sha256", contentSHA256),
			zap.Bool("from_cache", result.FromCache))
	}
	return vidRushLocalArtifact(candidate, result.LocalPath, contentSHA256), true
}

// vidRushLocalArtifact projects a local file onto the acquisition contract.
// SizeBytes is read here so the finalizer's validation sees the real size.
func vidRushLocalArtifact(candidate scriptpkg.SegmentAssetCandidate, path, contentSHA256 string) scriptports.LocalArtifact {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return scriptports.LocalArtifact{}
	}
	candidate.AcquisitionStatus = scriptpkg.VidRushStatusAcquired
	candidate.LocalPath, candidate.ContentSHA256 = path, contentSHA256
	return scriptports.LocalArtifact{
		Candidate: candidate, LocalPath: path, MIMEType: candidate.MIMEType,
		SizeBytes: info.Size(), ContentSHA256: contentSHA256,
	}
}

// vidRushImageExtension returns the on-disk extension for a recovered image.
// Drive object names are content-derived here, so the extension only has to
// keep the decoder honest; the verified MIME type decides the real format.
func vidRushImageExtension(candidate scriptpkg.SegmentAssetCandidate) string {
	if strings.EqualFold(strings.TrimSpace(candidate.MIMEType), "image/png") {
		return ".png"
	}
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(candidate.SourceURL))) {
	case ".png":
		return ".png"
	case ".webp":
		return ".webp"
	default:
		return ".jpg"
	}
}

// fileHasBytes reports whether path names a non-empty regular file.
func fileHasBytes(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}
