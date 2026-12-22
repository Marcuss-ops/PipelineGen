package usecase

import (
	"context"
	"fmt"

	ytjobs "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/jobs"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// assetCertificationReader adapts the existing media-SSOT read port to the
// narrow certification surface consumed by the job verifier. No new store is
// introduced: the catalog is the same one the delivery barrier already uses.
type assetCertificationReader struct {
	reader AssetDetailsReader
}

var _ ytjobs.CertificationReader = (*assetCertificationReader)(nil)

func newAssetCertificationReader(reader AssetDetailsReader) ytjobs.CertificationReader {
	if reader == nil {
		return nil
	}
	return &assetCertificationReader{reader: reader}
}

func (r *assetCertificationReader) Load(ctx context.Context, assetIDs []string) (map[string]ytjobs.AssetCertification, error) {
	out := make(map[string]ytjobs.AssetCertification, len(assetIDs))
	for _, id := range assetIDs {
		if id == "" {
			continue
		}
		details, err := r.reader.Get(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("read certification for %s: %w", id, err)
		}
		if details == nil || details.Asset == nil {
			continue
		}
		meta := map[string]any(details.Asset.Metadata)
		cert := ytjobs.AssetCertification{
			AssetID:     id,
			SHA256:      details.Asset.ContentAddress(),
			FolderID:    stringField(meta, "folder_id"),
			FolderPath:  stringField(meta, "folder_path"),
			IndexState:  stringField(meta, "index_state"),
			DriveFileID: stringField(meta, "drive_file_id"),
			Metadata:    meta,
		}
		if cert.DriveFileID == "" {
			cert.DriveFileID = driveFileIDFromLocations(details)
		}
		out[id] = cert
	}
	return out, nil
}

func stringField(meta map[string]any, key string) string {
	if value, ok := meta[key].(string); ok {
		return value
	}
	return ""
}

func driveFileIDFromLocations(details *asset.Details) string {
	if details == nil {
		return ""
	}
	for _, location := range details.Locations {
		if location != nil && location.ExternalID != "" {
			return location.ExternalID
		}
	}
	return ""
}
