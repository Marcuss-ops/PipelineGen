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
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/toolchain"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outbox"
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
	defer os.Remove(name)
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
	if root == nil {
		return nil, fmt.Errorf("canonical media AssetCommitter is unavailable: composition root is nil; enable PIPELINEGEN_MEDIA_POSTGRES_ENABLED and configure PIPELINEGEN_MEDIA_POSTGRES_DSN before onboarding")
	}
	committer, ok := root.CanonicalAssetWriter.(persistence.AssetCommitter)
	if !ok || committer == nil || root.DB == nil || root.DB.DB == nil {
		return nil, fmt.Errorf("canonical media AssetCommitter is unavailable; enable PIPELINEGEN_MEDIA_POSTGRES_ENABLED and configure PIPELINEGEN_MEDIA_POSTGRES_DSN before onboarding")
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
	normalize := fs.Bool("normalize", false, "reserved: normalization is a separate job")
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
		return fmt.Errorf("--normalize is not supported in onboarding: run the separate normalization job, then repeat onboarding")
	}
	if *limit <= 0 || *limit > defaultOnboardLimit {
		return fmt.Errorf("--limit must be between 1 and %d", defaultOnboardLimit)
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("initialize composition: %w", err)
	}
	defer rootCleanup()
	if root == nil || root.Drive == nil || root.Drive.Reader == nil || root.Repos == nil || root.Repos.ClipsRepo == nil || root.Outbox == nil || root.Outbox.Dispatcher == nil || root.Outbox.EventsPool == nil || root.Outbox.EventsRepo == nil {
		return fmt.Errorf("drive reader, clips repository and outbox dispatcher are required")
	}
	committer, err := resolveOnboardCanonicalCommitter(root)
	if err != nil {
		return err
	}
	// Admin composition creates its dispatcher before attaching the canonical
	// media writer. Rebind the dispatcher just like ingest-stock-folder and
	// index-drive-clip so indexing uses the same PostgreSQL AssetCommitter as
	// the running server, instead of dead-lettering every asset.
	root.Outbox.Dispatcher = outbox.NewDispatcher(
		root.Outbox.EventsRepo,
		outbox.NewManager(root.DB.DB, log),
		log,
		committer,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	if _, err := toolchain.Verify(ctx, cfg.External.FfmpegPath, cfg.External.ResolvedFFprobePath()); err != nil {
		return fmt.Errorf("media toolchain check: %w", err)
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
			entry.Reason = indexErr.Error()
			if strings.Contains(indexErr.Error(), "audit clip bitstream") {
				entry.Status = "needs_normalization"
			} else {
				entry.Status = "error"
			}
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
