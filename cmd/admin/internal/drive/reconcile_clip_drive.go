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
	AssetID     string `json:"asset_id"`
	DriveFileID string `json:"drive_file_id"`
	DriveLink   string `json:"drive_link,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
	MimeType    string `json:"mime_type,omitempty"`
	Language    string `json:"language,omitempty"`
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
	defer db.Close()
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
		a.DriveFileID = strings.TrimSpace(a.DriveFileID)
		if !clipDriveAssetIDPattern.MatchString(a.AssetID) {
			return nil, nil, fmt.Errorf("invalid canonical YouTube clip asset_id %q", a.AssetID)
		}
		if a.DriveFileID == "" {
			return nil, nil, fmt.Errorf("drive_file_id is required for %s", a.AssetID)
		}
		if assetsSeen[a.AssetID] || driveSeen[a.DriveFileID] {
			return nil, nil, fmt.Errorf("duplicate asset or Drive file identity: %s / %s", a.AssetID, a.DriveFileID)
		}
		assetsSeen[a.AssetID], driveSeen[a.DriveFileID] = true, true
		driveLink := strings.TrimSpace(a.DriveLink)
		if driveLink == "" {
			driveLink = "https://drive.google.com/file/d/" + a.DriveFileID + "/view"
		}
		downloadURL := strings.TrimSpace(a.DownloadURL)
		if downloadURL == "" {
			downloadURL = "https://drive.google.com/uc?export=download&id=" + a.DriveFileID
		}
		mimeType := strings.TrimSpace(a.MimeType)
		if mimeType == "" {
			mimeType = "video/mp4"
		}
		patches = append(patches, persistence.DriveLocationPatch{AssetID: a.AssetID, DriveFileID: a.DriveFileID, DriveLink: driveLink, DownloadURL: downloadURL, MimeType: mimeType})
		if language := strings.TrimSpace(a.Language); language != "" {
			if language != "it" {
				return nil, nil, fmt.Errorf("unsupported source language %q for %s (expected it)", language, a.AssetID)
			}
			languages = append(languages, languagePatch{assetID: a.AssetID, patch: `{"language":"it","original_language":"it"}`})
		}
	}
	return patches, languages, nil
}
