package drive

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	capdelivery "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// Derived stock metadata uses the canonical namespaced provider.* surface
// registered in internal/kernel/asset/detail/metadata_registry.go.
const (
	derivedMetadataSourceAssetID        = "provider.source_asset_id"
	derivedMetadataSourceDriveFileID    = "provider.source_drive_file_id"
	derivedMetadataNormalizationMode    = "provider.normalization_mode"
	derivedMetadataNormalizationProfile = "provider.normalization_profile"
	derivedMetadataCopyEligible         = "provider.copy_eligible"
	derivedMetadataNormalizedSHA256     = "provider.normalized_sha256"
)

// deriveNormalized is the reusable non-destructive normalization path used by
// onboard-folder: download the original to the local mirror, verify the
// bitstream, encode the canonical copy and upload it as a derived Drive file.
// The original Drive file is never modified.
func (ing *stockFolderIngest) deriveNormalized(ctx context.Context, file stockFile) (stockFile, error) {
	localPath := ing.localPath(file)
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return stockFile{}, fmt.Errorf("create local directory: %w", err)
	}
	if err := ing.download(ctx, file.info.ID, localPath); err != nil {
		return stockFile{}, err
	}
	facts, err := assemblyready.ProbeVideo(ctx, ing.opts.ffprobePath, localPath)
	if err != nil {
		return stockFile{}, err
	}
	if len(facts.Deficiencies()) == 0 {
		return stockFile{}, fmt.Errorf("clip is already assembly-ready; no derived copy needed")
	}
	tempPath := localPath + ".normalize.mp4"
	if _, err := assemblyready.NormalizeVerified(ctx, ing.opts.ffmpegPath, ing.opts.ffprobePath, localPath, tempPath); err != nil {
		_ = os.Remove(tempPath)
		return stockFile{}, err
	}
	defer func() { _ = os.Remove(tempPath) }()
	return ing.publishDerived(ctx, file, tempPath)
}

// publishDerived uploads the canonical encode as a NEW Drive file in the
// original parent's `_normalized/` subfolder. It never sets TargetFileID, so
// the original file and its Drive ID stay untouched. The derived filename is
// content-addressed and ConflictSkip makes a retry reuse the same derived file.
func (ing *stockFolderIngest) publishDerived(ctx context.Context, file stockFile, tempPath string) (stockFile, error) {
	if ing.upload == nil {
		return stockFile{}, fmt.Errorf("drive publisher is not wired")
	}
	if ing.folderCreator == nil {
		return stockFile{}, fmt.Errorf("drive uploader is not wired for derived normalization")
	}
	parentID := strings.TrimSpace(file.parentID)
	if parentID == "" {
		parentID = strings.TrimSpace(ing.opts.folderID)
	}
	if parentID == "" {
		return stockFile{}, fmt.Errorf("original Drive folder is unknown; cannot create _normalized subfolder")
	}
	derivedFolderID, err := ing.folderCreator.GetOrCreateFolder(ctx, "_normalized", parentID)
	if err != nil {
		return stockFile{}, fmt.Errorf("ensure _normalized Drive subfolder: %w", err)
	}
	identity, err := identifyLocalFile(tempPath)
	if err != nil {
		return stockFile{}, fmt.Errorf("hash normalized clip: %w", err)
	}
	derivedName := derivedStockFilename(file.info, identity.SHA256)
	result, err := ing.upload.Publish(ctx, delivery.AdminUploadCommand{
		LocalPath:      tempPath,
		FolderID:       derivedFolderID,
		Filename:       derivedName,
		Description:    "Normalized assembly-ready copy of Drive file " + file.info.ID,
		ContentHash:    identity.SHA256,
		IdempotencyKey: capdelivery.DeriveIdempotencyKey(capdelivery.DestinationAdmin, derivedFolderID+"/"+derivedName, identity.SHA256, 1),
		SizeBytes:      identity.Size,
		ConflictPolicy: delivery.ConflictSkip,
	})
	if err != nil {
		return stockFile{}, fmt.Errorf("upload derived normalized clip: %w", err)
	}
	if result == nil || strings.TrimSpace(result.FileID) == "" {
		return stockFile{}, fmt.Errorf("upload derived normalized clip: no Drive file ID returned")
	}
	relPath := path.Join(path.Dir(file.relPath), "_normalized", derivedName)
	if path.Dir(file.relPath) == "." {
		relPath = path.Join("_normalized", derivedName)
	}
	return stockFile{
		info: drive.DriveFileInfo{
			ID:       result.FileID,
			Name:     derivedName,
			MimeType: "video/mp4",
			Size:     identity.Size,
		},
		relPath:       relPath,
		parentID:      derivedFolderID,
		sourceDriveID: strings.TrimSpace(file.info.ID),
		normalizedSHA: identity.SHA256,
	}, nil
}

// derivedStockFilename keeps the original stem and adds short source + content
// tokens so parallel stock folders cannot collide and a changed encode gets a
// new name instead of overwriting a previous derived copy.
func derivedStockFilename(file drive.DriveFileInfo, sha string) string {
	ext := filepath.Ext(file.Name)
	if ext == "" {
		ext = ".mp4"
	}
	stem := safeDerivedToken(strings.TrimSuffix(filepath.Base(file.Name), filepath.Ext(file.Name)))
	if stem == "" {
		stem = "clip"
	}
	idPart := safeDerivedToken(file.ID)
	if len(idPart) > 8 {
		idPart = idPart[:8]
	}
	shaPart := strings.ToLower(strings.TrimSpace(sha))
	if len(shaPart) > 8 {
		shaPart = shaPart[:8]
	}
	return fmt.Sprintf("%s_normalized_%s_%s%s", stem, idPart, shaPart, ext)
}

func safeDerivedToken(value string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(value) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
