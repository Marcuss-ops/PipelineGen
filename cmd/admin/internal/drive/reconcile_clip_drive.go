package drive

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	mediasub "github.com/Marcuss-ops/PipelineGen/internal/app/modules/media"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
)

type clipDriveManifest struct {
	Assets []clipDriveManifestAsset `json:"assets"`
}

type clipDriveManifestAsset struct {
	AssetID     string                    `json:"asset_id"`
	Location    clipDriveManifestLocation `json:"-"`
	DownloadURL string                    `json:"download_url,omitempty"`
	MimeType    string                    `json:"mime_type,omitempty"`
	Language    string                    `json:"language,omitempty"`
}

// clipDriveManifestLocation is the provider-location portion of one manifest
// row. Keeping it separate from AssetID preserves the one-owner-per-fact
// boundary while the custom decoder below accepts the existing flat JSON.
type clipDriveManifestLocation struct {
	DriveFileID string
	DriveLink   string
}

func (a *clipDriveManifestAsset) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	decode := func(name string, target any) error {
		raw, ok := fields[name]
		if !ok {
			return nil
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return fmt.Errorf("decode %s: %w", name, err)
		}
		return nil
	}
	if err := decode("asset_id", &a.AssetID); err != nil {
		return err
	}
	if err := decode("drive_file_id", &a.Location.DriveFileID); err != nil {
		return err
	}
	if err := decode("drive_link", &a.Location.DriveLink); err != nil {
		return err
	}
	if err := decode("download_url", &a.DownloadURL); err != nil {
		return err
	}
	if err := decode("mime_type", &a.MimeType); err != nil {
		return err
	}
	return decode("language", &a.Language)
}

var clipDriveAssetIDPattern = regexp.MustCompile(`^(?:yt_.+_\d+_\d+_v\d+|[A-Za-z0-9_-]+_(?:main|hook)_\d+_part\d+)$`)

// RunReconcileClipDrive applies Drive locations to existing canonical yt_*
// assets. The canonical writer updates media_assets, asset_locations and the
// indexing outbox in one PostgreSQL transaction; it never creates asset rows.
func RunReconcileClipDrive(args []string) error {
	fs := flag.NewFlagSet("reconcile-clip-drive", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	manifestPath := fs.String("manifest", "", "JSON manifest containing existing yt_* asset IDs and Drive file IDs")
	apply := fs.Bool("apply", false, "apply the atomic canonical PostgreSQL reconciliation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*manifestPath) == "" {
		return fmt.Errorf("--manifest is required")
	}
	raw, err := os.ReadFile(*manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var manifest clipDriveManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("decode manifest: %w", err)
	}
	patches, languages, err := clipDrivePatches(manifest)
	if err != nil {
		return err
	}
	if !*apply {
		fmt.Printf("plan: %d existing clip location(s), %d language patch(es); no writes (pass --apply)\n", len(patches), len(languages))
		return nil
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	db, err := cli.OpenMediaPostgres(ctx, cfg)
	if err != nil {
		return err
	}
	if db == nil {
		return fmt.Errorf("media PostgreSQL is disabled; refusing to reconcile against a secondary catalog")
	}
	defer func() { _ = db.Close() }()
	writer, err := mediasub.NewPostgresMediaCommitter(mediasub.CommitterDeps{DB: db, Log: log})
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin canonical clip Drive reconciliation: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	for _, p := range languages {
		if err := writer.PatchAssetTx(ctx, tx, persistence.AssetPatch{AssetID: p.assetID, MetadataPatchJSON: &p.patch}); err != nil {
			return fmt.Errorf("patch language for %s: %w", p.assetID, err)
		}
	}
	if err := writer.ReconcileDriveLocationsTx(ctx, tx, patches); err != nil {
		return fmt.Errorf("reconcile canonical Drive locations: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit canonical clip Drive reconciliation: %w", err)
	}
	committed = true
	fmt.Printf("reconcile-clip-drive: reconciled %d existing clip(s); language patched on %d\n", len(patches), len(languages))
	return nil
}

type languagePatch struct {
	assetID string
	patch   string
}

func clipDrivePatches(manifest clipDriveManifest) ([]persistence.DriveLocationPatch, []languagePatch, error) {
	if len(manifest.Assets) == 0 {
		return nil, nil, fmt.Errorf("manifest assets must be non-empty")
	}
	assetsSeen := make(map[string]bool, len(manifest.Assets))
	driveSeen := make(map[string]bool, len(manifest.Assets))
	patches := make([]persistence.DriveLocationPatch, 0, len(manifest.Assets))
	var languages []languagePatch
	for _, a := range manifest.Assets {
		a.AssetID = strings.TrimSpace(a.AssetID)
		a.Location.DriveFileID = strings.TrimSpace(a.Location.DriveFileID)
		if !clipDriveAssetIDPattern.MatchString(a.AssetID) {
			return nil, nil, fmt.Errorf("invalid canonical YouTube clip asset_id %q", a.AssetID)
		}
		if a.Location.DriveFileID == "" {
			return nil, nil, fmt.Errorf("drive_file_id is required for %s", a.AssetID)
		}
		if assetsSeen[a.AssetID] || driveSeen[a.Location.DriveFileID] {
			return nil, nil, fmt.Errorf("duplicate asset or Drive file identity: %s / %s", a.AssetID, a.Location.DriveFileID)
		}
		assetsSeen[a.AssetID], driveSeen[a.Location.DriveFileID] = true, true
		driveLink := strings.TrimSpace(a.Location.DriveLink)
		if driveLink == "" {
			driveLink = "https://drive.google.com/file/d/" + a.Location.DriveFileID + "/view"
		}
		downloadURL := strings.TrimSpace(a.DownloadURL)
		if downloadURL == "" {
			downloadURL = "https://drive.google.com/uc?export=download&id=" + a.Location.DriveFileID
		}
		mimeType := strings.TrimSpace(a.MimeType)
		if mimeType == "" {
			mimeType = "video/mp4"
		}
		patches = append(patches, persistence.DriveLocationPatch{AssetID: a.AssetID, DriveFileID: a.Location.DriveFileID, DriveLink: driveLink, DownloadURL: downloadURL, MimeType: mimeType})
		if language := strings.TrimSpace(a.Language); language != "" {
			if language != "it" {
				return nil, nil, fmt.Errorf("unsupported source language %q for %s (expected it)", language, a.AssetID)
			}
			languages = append(languages, languagePatch{assetID: a.AssetID, patch: `{"language":"it","original_language":"it"}`})
		}
	}
	return patches, languages, nil
}
