// Onboarding of a Drive folder (ticket 11, 2026-12-08).
//
// The preflight used to reject every folder whose files were not already in
// media_assets, and the operator had to run index-drive-clip once per file.
// This command lists the folder, indexes each assembly-ready video through the
// SAME path as the single-clip command (so the metadata is identical), skips
// content already present in CAS, and writes one atomic report that separates
// indexed, unchanged, needs_normalization and errors.

package drive

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/doctor"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/toolchain"
)

const (
	defaultOnboardLimit = 500
	maxOnboardFolders   = 200
	maxOnboardDepth     = 8
)

// folderOnboardFile is one row of the onboarding report. The content address
// and the provider location live in separate declarations: one struct must not
// own both facts (percheck_media_identity_no_location_fields, godlike/06).
// MarshalJSON keeps the flat report shape operators already read.
type folderOnboardFile struct {
	Name     string                `json:"name"`
	Status   string                `json:"status"`
	Reason   string                `json:"reason,omitempty"`
	SHA256   string                `json:"sha256,omitempty"`
	Location folderOnboardLocation `json:"-"`
}

// folderOnboardLocation is the provider-location portion of one report row.
type folderOnboardLocation struct {
	DriveFileID string
	LocalPath   string
}

// MarshalJSON flattens Location back into the historical report JSON.
func (f folderOnboardFile) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		DriveFileID string `json:"drive_file_id"`
		Name        string `json:"name"`
		Status      string `json:"status"`
		Reason      string `json:"reason,omitempty"`
		LocalPath   string `json:"local_path,omitempty"`
		SHA256      string `json:"sha256,omitempty"`
	}{
		DriveFileID: f.Location.DriveFileID,
		Name:        f.Name,
		Status:      f.Status,
		Reason:      f.Reason,
		LocalPath:   f.Location.LocalPath,
		SHA256:      f.SHA256,
	})
}

type folderOnboardReport struct {
	FolderID           string              `json:"folder_id"`
	Project            string              `json:"project"`
	Recursive          bool                `json:"recursive"`
	Indexed            int                 `json:"indexed"`
	Unchanged          int                 `json:"unchanged"`
	NeedsNormalization int                 `json:"needs_normalization"`
	Errors             int                 `json:"errors"`
	Files              []folderOnboardFile `json:"files"`
}

func (r *folderOnboardReport) add(file folderOnboardFile) {
	r.Files = append(r.Files, file)
	switch file.Status {
	case "indexed":
		r.Indexed++
	case "unchanged":
		r.Unchanged++
	case "needs_normalization":
		r.NeedsNormalization++
	default:
		r.Errors++
	}
}

// write is atomic: a reader never sees a half-written report.
func (r *folderOnboardReport) write(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".onboard-*.json")
	if err != nil {
		return fmt.Errorf("create report temp: %w", err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("encode report: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("fsync report: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close report: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("publish report: %w", err)
	}
	return nil
}

// resolveOnboardCanonicalCommitter validates the canonical media backend
// before any Drive listing or report is written. Without the PostgreSQL
// committer every queued indexing event would dead-letter, so the command must
// fail fast with an actionable configuration error.
func resolveOnboardCanonicalCommitter(root *wiring.ComposeRoot) (persistence.AssetCommitter, error) {
	committer, err := wiring.RequireCanonicalMediaCommitter(root)
	if err != nil {
		return nil, fmt.Errorf("%w: %v before onboarding", doctor.ErrPrerequisites, err)
	}
	return committer, nil
}

// RunOnboardFolder is the `admin onboard-folder` command.
func RunOnboardFolder(args []string) error {
	fs := flag.NewFlagSet("onboard-folder", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	folderID := fs.String("folder-id", "", "Drive folder id (required)")
	project := fs.String("project", "", "artifact routing project (required)")
	recursive := fs.Bool("recursive", false, "walk subfolders")
	normalizeModeFlag := fs.String("normalize-mode", "derived", "Normalization mode for non-ready files: derived (default; creates _normalized copies), off")
	allowInplace := fs.Bool("allow-inplace-overwrite", false, "Reserved for ingest-stock-folder; onboarding never overwrites originals")
	normalize := fs.Bool("normalize", false, "Deprecated: use --normalize-mode=derived (default non-destructive)")
	limit := fs.Int("limit", defaultOnboardLimit, "maximum files per run")
	reportPath := fs.String("report", "", "report JSON path (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*folderID) == "" {
		return fmt.Errorf("--folder-id is required")
	}
	if strings.TrimSpace(*project) == "" {
		return fmt.Errorf("--project is required")
	}
	if strings.TrimSpace(*reportPath) == "" {
		return fmt.Errorf("--report is required")
	}
	if *normalize {
		return fmt.Errorf("--normalize is deprecated: onboarding uses --normalize-mode=derived by default (non-destructive); use ingest-stock-folder for bulk in-place rewrites")
	}
	normalizeMode, err := parseStockNormalizeMode(*normalizeModeFlag, false, true, false)
	if err != nil {
		return err
	}
	if normalizeMode == "inplace" || *allowInplace {
		return fmt.Errorf("onboard-folder never overwrites originals: use --normalize-mode=derived (default) or ingest-stock-folder --normalize-mode=inplace --allow-inplace-overwrite")
	}
	if *limit <= 0 || *limit > defaultOnboardLimit {
		return fmt.Errorf("--limit must be between 1 and %d", defaultOnboardLimit)
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	// Fail fast before composition and before any Drive listing: onboarding
	// requires the PostgreSQL media SSOT, and an unconfigured plane must exit
	// with the prerequisites code instead of scanning Drive and dead-lettering.
	if err := requireCanonicalMediaDB(cfg); err != nil {
		return err
	}
	root, rootCleanup, err := wiring.ComposeAdmin(cfg, log)
	if err != nil {
		return fmt.Errorf("initialize composition: %w", err)
	}
	defer rootCleanup()
	if root == nil || root.Drive == nil || root.Drive.Reader == nil || root.Repos == nil || root.Repos.ClipsRepo == nil || root.Outbox == nil || root.Outbox.Dispatcher == nil || root.Outbox.EventsPool == nil || root.Outbox.EventsRepo == nil {
		return fmt.Errorf("drive reader, clips repository and outbox dispatcher are required")
	}
	if _, err := resolveOnboardCanonicalCommitter(root); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	if _, err := toolchain.Verify(ctx, cfg.External.FfmpegPath, cfg.External.ResolvedFFprobePath()); err != nil {
		return fmt.Errorf("media toolchain check: %w", err)
	}
	var derivedIngest *stockFolderIngest
	if normalizeMode == "derived" {
		upload, uploadErr := delivery.NewAdminUploadService(root.Drive.Publisher)
		if uploadErr != nil {
			return fmt.Errorf("--normalize-mode=derived requires the Drive publisher: %w", uploadErr)
		}
		derivedIngest = &stockFolderIngest{
			cfg: cfg, log: log, root: root, upload: upload, folderCreator: root.Drive.DriveUploader,
			opts: stockFolderOptions{
				folderID: *folderID, localSubdir: "drive-onboard", category: "drive-onboard", group: *project, source: "clip_drive",
				normalizeMode: "derived", ffmpegPath: cfg.External.FfmpegPath, ffprobePath: assemblyready.FFprobePath(cfg.External.FfmpegPath),
			},
		}
		if derivedIngest.folderCreator == nil {
			return fmt.Errorf("--normalize-mode=derived requires the Drive uploader for _normalized folder creation")
		}
	}
	deadLettersBefore, err := root.Outbox.EventsRepo.CountByEventTypeAndStatus(ctx, event.AssetIndexRequested, "dead_letter")
	if err != nil {
		return fmt.Errorf("read outbox baseline: %w", err)
	}
	go root.Outbox.EventsPool.Start(ctx, 1)
	defer func() { _ = root.Outbox.EventsPool.Stop(15 * time.Second) }()

	files, err := listFolderVideos(ctx, root.Drive.Reader, *folderID, *recursive, *limit)
	if err != nil {
		return err
	}
	report := &folderOnboardReport{FolderID: *folderID, Project: *project, Recursive: *recursive}
	for _, file := range files {
		entry := folderOnboardFile{Name: file.Name, Location: folderOnboardLocation{DriveFileID: file.ID}}
		if unchanged, reason := onboardingContentAlreadyPresent(cfg, root, file); unchanged {
			entry.Status = "unchanged"
			report.add(entry)
			log.Info("folder onboarding: content already in CAS", zap.String("drive_file_id", file.ID), zap.String("reason", reason))
			continue
		}
		manifest := syntheticOnboardManifest(file, *project)
		indexed, indexErr := indexDriveClip(ctx, root, cfg, log, manifest, file.ID, false, deadLettersBefore, nil)
		if indexErr != nil {
			if strings.Contains(indexErr.Error(), "audit clip bitstream") && derivedIngest != nil {
				derived, deriveErr := derivedIngest.deriveNormalized(ctx, stockFile{info: file, relPath: file.Name, parentID: *folderID})
				if deriveErr == nil {
					derivedManifest := syntheticOnboardManifest(derived.info, *project)
					applyDerivedOnboardMetadata(derivedManifest, derived)
					derivedIndexed, derivedIndexErr := indexDriveClip(ctx, root, cfg, log, derivedManifest, derived.info.ID, false, deadLettersBefore, nil)
					if derivedIndexErr == nil {
						entry.Status = "indexed"
						entry.Reason = "normalized_derived_from=" + file.ID
						entry.Location.DriveFileID = derived.info.ID
						entry.Location.LocalPath = derivedIndexed.LocalPath
						entry.SHA256 = derivedIndexed.Facts.ExtradataSHA256
						report.add(entry)
						continue
					}
					entry.Status = "error"
					entry.Reason = derivedIndexErr.Error()
					report.add(entry)
					continue
				}
				entry.Reason = indexErr.Error() + "; derived normalization: " + deriveErr.Error()
			} else {
				entry.Reason = indexErr.Error()
				if strings.Contains(indexErr.Error(), "audit clip bitstream") {
					entry.Status = "needs_normalization"
				} else {
					entry.Status = "error"
				}
				report.add(entry)
				continue
			}
			entry.Status = "needs_normalization"
			report.add(entry)
			continue
		}
		entry.Status = "indexed"
		entry.Location.LocalPath = indexed.LocalPath
		entry.SHA256 = indexed.Facts.ExtradataSHA256
		report.add(entry)
	}
	if err := report.write(*reportPath); err != nil {
		return err
	}
	fmt.Printf("Folder onboarding complete: indexed=%d unchanged=%d needs_normalization=%d errors=%d report=%s\n",
		report.Indexed, report.Unchanged, report.NeedsNormalization, report.Errors, *reportPath)
	if report.Errors > 0 {
		return fmt.Errorf("folder onboarding completed with %d error(s); see %s", report.Errors, *reportPath)
	}
	return nil
}

func syntheticOnboardManifest(file drive.DriveFileInfo, project string) *indexClipManifest {
	name := strings.TrimSuffix(strings.TrimSpace(file.Name), filepath.Ext(file.Name))
	if name == "" {
		name = strings.TrimSpace(file.Name)
	}
	return &indexClipManifest{
		DriveFileID:     file.ID,
		Name:            name,
		Description:     "Drive folder onboarding: " + file.Name,
		Tags:            []string{"drive-onboard", project},
		Source:          "clip_drive",
		Category:        "drive-onboard",
		LocalSubdir:     "drive-onboard",
		Group:           project,
		DefaultFilename: file.Name,
	}
}

// applyDerivedOnboardMetadata records that the indexed row is a derived copy so
// the original Drive file stays untouched and the selector can treat the row as
// copy-eligible assembly material.
func applyDerivedOnboardMetadata(manifest *indexClipManifest, derived stockFile) {
	if manifest == nil {
		return
	}
	if manifest.Metadata == nil {
		manifest.Metadata = map[string]string{}
	}
	sourceID := strings.TrimSpace(derived.sourceDriveID)
	manifest.Metadata[derivedMetadataSourceAssetID] = sourceID
	manifest.Metadata[derivedMetadataSourceDriveFileID] = sourceID
	manifest.Metadata[derivedMetadataNormalizationMode] = "derived"
	manifest.Metadata[derivedMetadataNormalizationProfile] = "assembly_ready_v1"
	manifest.Metadata[derivedMetadataCopyEligible] = "true"
	if sha := strings.TrimSpace(derived.normalizedSHA); sha != "" {
		manifest.Metadata[derivedMetadataNormalizedSHA256] = sha
	}
	manifest.Tags = append(manifest.Tags, "normalized")
}

// listFolderVideos returns video files only. Folders are walked only when
// recursive is true, with bounded depth/count so a Drive cycle cannot hang the
// job.
type folderLister interface {
	ListFiles(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)
}

func listFolderVideos(ctx context.Context, reader folderLister, folderID string, recursive bool, limit int) ([]drive.DriveFileInfo, error) {
	visited := make(map[string]struct{})
	var out []drive.DriveFileInfo
	var walk func(id string, depth int) error
	walk = func(id string, depth int) error {
		if _, seen := visited[id]; seen {
			return nil
		}
		if len(visited) >= maxOnboardFolders {
			return fmt.Errorf("folder onboarding exceeded %d folders", maxOnboardFolders)
		}
		visited[id] = struct{}{}
		files, err := reader.ListFiles(ctx, id)
		if err != nil {
			return fmt.Errorf("list Drive folder %s: %w", id, err)
		}
		for _, file := range files {
			if len(out) >= limit {
				return nil
			}
			if file.MimeType == "application/vnd.google-apps.folder" {
				if recursive && depth < maxOnboardDepth {
					if err := walk(file.ID, depth+1); err != nil {
						return err
					}
				}
				continue
			}
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(file.MimeType)), "video/") {
				out = append(out, file)
			}
		}
		return nil
	}
	if err := walk(folderID, 0); err != nil {
		return nil, err
	}
	return out, nil
}

// onboardingContentAlreadyPresent is the idempotency fast path: a row whose
// content address is already a verified CAS file is not downloaded again.
func onboardingContentAlreadyPresent(cfg *config.Config, root *wiring.ComposeRoot, file drive.DriveFileInfo) (bool, string) {
	existing, err := root.GetMediaClip(context.Background(), file.ID)
	if err != nil || existing == nil {
		return false, ""
	}
	hash := strings.ToLower(strings.TrimSpace(existing.ContentHash()))
	if len(hash) != 64 || !digest.IsSHA256(hash) {
		return false, ""
	}
	path := filepath.Join(cfg.Storage.FullPath("cas/sha256"), hash[:2], hash+".mp4")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, ""
	}
	if file.Size > 0 && info.Size() != file.Size {
		return false, ""
	}
	return true, "sha256=" + hash
}
