package script

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	drivepkg "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
	"go.uber.org/zap"
)

// ErrFinalJobLocalAssetMismatch marks a registered local copy whose bytes do
// not match the certified SHA-256/size and cannot be restored. The code is
// stable so operators and tests can distinguish it from a transient I/O error.
var ErrFinalJobLocalAssetMismatch = errors.New("LOCAL_ASSET_MISMATCH")

// selectDriveAssetIdentity resolves one Drive locator to one content identity.
// A canonical catalog row (asset id == Drive file id) is the ingest identity
// and wins. Without one, rows that agree on SHA-256 and size describe the same
// bytes and any of them is safe; differing identities are an ambiguous catalog
// and must be reported, never resolved by slice order. The previous
// `assets[0]` selection could publish SHA A for a Drive file whose current
// bytes are SHA B, leaving the Master to reject the render with HTTP 409 after
// the Producer had already spent it.
func selectDriveAssetIdentity(driveFileID string, assets []*asset.Asset) (*asset.Asset, error) {
	driveFileID = strings.TrimSpace(driveFileID)
	candidates := make([]*asset.Asset, 0, len(assets))
	var canonical *asset.Asset
	for _, candidate := range assets {
		if candidate == nil {
			continue
		}
		if canonical == nil && strings.TrimSpace(candidate.ID) == driveFileID {
			canonical = candidate
		}
		candidates = append(candidates, candidate)
	}
	if canonical != nil {
		return canonical, nil
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	// A row without a canonical SHA cannot outrank a certified identity; when
	// at least one row has bytes, ignore the incomplete legacy rows.
	certified := make([]*asset.Asset, 0, len(candidates))
	for _, candidate := range candidates {
		if len(strings.TrimSpace(candidate.BinarySHA256())) == 64 {
			certified = append(certified, candidate)
		}
	}
	if len(certified) > 0 {
		candidates = certified
	}
	first := candidates[0]
	firstSHA := strings.ToLower(strings.TrimSpace(first.BinarySHA256()))
	firstSize := first.SizeBytes()
	for _, other := range candidates[1:] {
		otherSHA := strings.ToLower(strings.TrimSpace(other.BinarySHA256()))
		otherSize := other.SizeBytes()
		if otherSHA == firstSHA && otherSize == firstSize {
			continue
		}
		return nil, fmt.Errorf(
			"Drive file %q resolves to conflicting catalog identities (%s size %d and %s size %d); reconcile the drive_file_id rows before publishing",
			driveFileID, firstSHA, firstSize, otherSHA, otherSize)
	}
	return first, nil
}

// verifyFinalJobLocalSource hashes the file and compares it with the certified
// identity. A missing/non-regular file and any mismatch are the same
// actionable condition: these are not the certified bytes. expectedSize <= 0
// means the size is unknown and only the hash is checked.
func verifyFinalJobLocalSource(path, expectedSHA string, expectedSize int64) error {
	expectedSHA = strings.ToLower(strings.TrimSpace(expectedSHA))
	if len(expectedSHA) != 64 {
		return fmt.Errorf("certified SHA-256 is not canonical: %q", expectedSHA)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFinalJobLocalAssetMismatch, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %q is not a regular file", ErrFinalJobLocalAssetMismatch, path)
	}
	if expectedSize > 0 && info.Size() != expectedSize {
		return fmt.Errorf("%w: size %d, certified %d", ErrFinalJobLocalAssetMismatch, info.Size(), expectedSize)
	}
	computed, size, err := digest.SHA256File(path)
	if err != nil {
		return fmt.Errorf("hash Creator-local source %q: %w", path, err)
	}
	if !strings.EqualFold(computed, expectedSHA) {
		return fmt.Errorf("%w: sha256 %s, certified %s", ErrFinalJobLocalAssetMismatch, computed, expectedSHA)
	}
	if size <= 0 {
		return fmt.Errorf("%w: zero-length source", ErrFinalJobLocalAssetMismatch)
	}
	return nil
}

// ResolveFinalJobObjectStoreAsset publishes Creator-local media bytes into the
// shared Objectstore and returns a signed worker source. If the registered
// local copy is missing, it restores the content-verified bytes from the
// asset's canonical Drive identity first.
func (a *RemoteFinalJobAdapter) ResolveFinalJobObjectStoreAsset(ctx context.Context, id string) (map[string]any, error) {
	for _, editorial := range mediaregistry.EditorialAudioAssets() {
		if editorial.Alias != strings.TrimSpace(id) || editorial.Family != "music" {
			continue
		}
		path := filepath.Join("data", "media", "sound_effects", editorial.Filename)
		sha, size, err := digest.SHA256File(path)
		if err != nil {
			return nil, fmt.Errorf("read Creator-local BGM %s: %w", editorial.Alias, err)
		}
		return scriptgen.PublishFinalJobLocalObject(ctx, editorial.Alias, path, sha, size)
	}
	if a == nil || a.media == nil {
		return nil, fmt.Errorf("direct Objectstore source requires the Creator media registry")
	}
	mediaAsset, err := a.media.ResolveByMediaAssetID(ctx, id)
	if err != nil {
		return nil, err
	}
	if mediaAsset == nil {
		assets, resolveErr := a.media.ResolveByDriveFileID(ctx, id)
		if resolveErr != nil {
			return nil, resolveErr
		}
		mediaAsset, resolveErr = selectDriveAssetIdentity(id, assets)
		if resolveErr != nil {
			return nil, resolveErr
		}
	}
	if mediaAsset == nil {
		return nil, fmt.Errorf("asset %q is absent from the Creator media registry", id)
	}
	sha := strings.TrimSpace(mediaAsset.BinarySHA256())
	if len(sha) != 64 {
		return nil, fmt.Errorf("asset %q has no canonical SHA-256", id)
	}
	path := strings.TrimSpace(mediaAsset.LocalPath())
	// A registered local_path can outlive its file, and a filename can be
	// overwritten by a different clip. Existence is not integrity: verify the
	// bytes against the certified address before they can become an
	// Objectstore source. A mismatch is treated like a missing file so the
	// canonical Drive identity can restore it below (r4z).
	if path != "" {
		if verifyErr := verifyFinalJobLocalSource(path, sha, mediaAsset.SizeBytes()); verifyErr != nil {
			if !errors.Is(verifyErr, ErrFinalJobLocalAssetMismatch) {
				return nil, fmt.Errorf("asset %q Creator-local source %q: %w", id, path, verifyErr)
			}
			path = ""
		}
	}
	driveID := strings.TrimSpace(mediaAsset.DriveFileID())
	if driveID == "" {
		driveID, _ = urlutil.FileIDFromDriveLink(mediaAsset.DriveLink())
	}
	if path == "" && a.stock != nil && driveID != "" {
		ext := filepath.Ext(mediaAsset.Filename)
		if ext == "" {
			ext = ".mp4"
		}
		mat, matErr := drivepkg.NewCanonicalAssetMaterializer(a.stock, "scratch", zap.NewNop())
		if matErr != nil {
			return nil, fmt.Errorf("asset %q materializer init: %w", id, matErr)
		}
		res, matErr := mat.Materialize(ctx, drivepkg.MaterializeRequest{
			AssetID:        mediaAsset.ID,
			DriveFileID:    driveID,
			ExpectedSHA256: sha,
			Extension:      ext,
			RegisteredPath: strings.TrimSpace(mediaAsset.LocalPath()),
		})
		if matErr != nil {
			return nil, fmt.Errorf("asset %q materialize from Drive: %w", id, matErr)
		}
		if verifyErr := verifyFinalJobLocalSource(res.LocalPath, sha, mediaAsset.SizeBytes()); verifyErr != nil {
			return nil, fmt.Errorf("asset %q materialized bytes: %w", id, verifyErr)
		}
		path = res.LocalPath
	}
	if path == "" {
		// ClipRender may publish a complete, certified rendition directly into
		// Objectstore without creating a Producer-local or Drive copy. Trust only
		// assets carrying the explicit contract marker written by the publisher,
		// then physically HEAD the exact content address before signing it.
		if driveID == "" && strings.EqualFold(strings.TrimSpace(mediaAsset.Origin()), "clip.render") &&
			strings.TrimSpace(mediaAsset.VideoContractID()) != "" &&
			strings.TrimSpace(mediaAsset.VideoProbe()) == "clip.render.output_contract" {
			size := mediaAsset.SizeBytes()
			ref, publishErr := scriptgen.PublishFinalJobExistingObject(ctx, mediaAsset.ID, sha, size)
			if publishErr != nil {
				return nil, fmt.Errorf("verify ClipRender object %q in Objectstore: %w", id, publishErr)
			}
			durationMS := mediaAsset.Duration.Milliseconds()
			if durationMS <= 0 {
				durationMS = int64(mediaAsset.LegacyDurationMSMirror())
			}
			if durationMS > 0 {
				ref["duration_ms"] = durationMS
			}
			return ref, nil
		}
		// No valid local bytes and no Drive identity to restore them. Retrying
		// the same corrupted path would only burn attempts: fail with a stable,
		// actionable code.
		return nil, fmt.Errorf("%w: asset %q has no verified Creator-local bytes and no Drive identity; direct Objectstore mode does not pass Drive references to Velox", ErrFinalJobLocalAssetMismatch, id)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("asset %q Creator-local source %q: %w", id, path, err)
	}
	ref, err := scriptgen.PublishFinalJobLocalObject(ctx, mediaAsset.ID, path, sha, info.Size())
	if err != nil {
		return nil, fmt.Errorf("publish asset %q to Objectstore: %w", id, err)
	}
	durationMS := mediaAsset.Duration.Milliseconds()
	if durationMS <= 0 {
		durationMS = int64(mediaAsset.LegacyDurationMSMirror())
	}
	if durationMS > 0 {
		ref["duration_ms"] = durationMS
	}
	return ref, nil
}
