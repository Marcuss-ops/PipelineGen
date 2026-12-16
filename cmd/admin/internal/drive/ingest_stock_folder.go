// cmd/admin/ingest_stock_folder.go — one command for a whole stock library.
//
// Why it exists: a stock pool is only usable when its selectable files are
// VELOX_ASSEMBLY_READY_V1. The library is already organised as a Drive tree,
// so the tree is the input: walk it, audit each clip, re-encode only the ones
// outside the lane, store the normalized copy WITHOUT touching the original
// (default: derived file in a `_normalized/` Drive subfolder) and index the
// served bytes with the measured bitstream facts.
//
//	admin ingest-stock-folder --folder-id <Drive folder>
//	admin ingest-stock-folder --folder-id <Drive folder> --dry-run
//
// Design notes:
//   - Normalization is decided per file by the audit, never by a flag sweep: an
//     already-canonical library costs probe + index only, no re-encode and no
//     upload.
//   - Default --normalize-mode=derived creates a new Drive file in the parent
//     folder's `_normalized/` subfolder, registered with source_asset_id and
//     copy_eligible=true metadata. The original bytes keep their Drive ID.
//   - --normalize-mode=inplace is destructive and requires the explicit
//     --allow-inplace-overwrite flag; --normalize-mode=off audits only.
//   - Indexing re-downloads the served bytes: the catalog hash must describe
//     what the remote worker will fetch, not what was uploaded.
package drive

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	capdelivery "github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
)

// Bounds for the Drive walk, mirroring the recursive lister the stock preflight
// uses so both sides validate the same subtree.
const (
	ingestMaxFolders = 500
	ingestMaxDepth   = 8
)

func RunIngestStockFolder(args []string) error {
	fs := flag.NewFlagSet("ingest-stock-folder", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	folderID := fs.String("folder-id", "", "Google Drive folder ID of the stock library (required)")
	localSubdir := fs.String("local-subdir", "stock", "Local directory under the media dir that mirrors the Drive tree")
	category := fs.String("category", "stock", "Asset category written to the catalog")
	group := fs.String("group", "", "Asset group written to the catalog (default: the folder ID)")
	source := fs.String("source", "clip_drive", "Asset source written to the catalog")
	tags := fs.String("tags", "", "Extra tags (comma-separated); path segments are added automatically")
	parallel := fs.Int("parallel", 2, "Concurrent download/encode/upload workers (1..8)")
	limit := fs.Int("limit", 0, "Process at most N files (0 = all); useful for a smoke test")
	normalizeModeFlag := fs.String("normalize-mode", "derived", "Normalization mode: derived (default; never overwrites originals), inplace (requires --allow-inplace-overwrite), off")
	allowInplaceOverwrite := fs.Bool("allow-inplace-overwrite", false, "Explicitly allow --normalize-mode=inplace to overwrite original Drive files")
	normalize := fs.Bool("normalize", true, "Deprecated alias: --normalize=false equals --normalize-mode=off")
	dryRun := fs.Bool("dry-run", false, "Audit and report only: no encode, no upload, no catalog write")
	reuseYTIdentity := fs.Bool("reuse-yt-identity", true, "Reuse the yt_<video>_<start>_<end>_vN identity carried by the file name instead of writing a Drive-ID row")
	timeout := fs.Duration("timeout", 2*time.Hour, "Overall command timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	rootID := strings.TrimSpace(*folderID)
	if rootID == "" {
		return fmt.Errorf("--folder-id is required")
	}
	if *parallel < 1 || *parallel > 8 {
		return fmt.Errorf("--parallel must be between 1 and 8")
	}
	if *limit < 0 {
		return fmt.Errorf("--limit must be >= 0")
	}
	normalizeMode, err := parseStockNormalizeMode(*normalizeModeFlag, flagWasSet(fs, "normalize"), *normalize, *allowInplaceOverwrite)
	if err != nil {
		return err
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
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
	if !*dryRun && root.Drive.Publisher == nil {
		return fmt.Errorf("drive publisher is required to upload normalized clips")
	}
	if !*dryRun && normalizeMode == "derived" && root.Drive.DriveUploader == nil {
		return fmt.Errorf("drive uploader is required for --normalize-mode=derived (folder creation)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	ing := &stockFolderIngest{
		cfg:  cfg,
		log:  log,
		root: root,
		opts: stockFolderOptions{
			folderID:        rootID,
			localSubdir:     strings.TrimSpace(*localSubdir),
			category:        strings.TrimSpace(*category),
			group:           strings.TrimSpace(*group),
			source:          strings.TrimSpace(*source),
			tags:            cli.SplitCSV(*tags),
			normalizeMode:   normalizeMode,
			dryRun:          *dryRun,
			reuseYTIdentity: *reuseYTIdentity,
			ffmpegPath:      cfg.External.FfmpegPath,
			ffprobePath:     assemblyready.FFprobePath(cfg.External.FfmpegPath),
		},
	}
	if ing.opts.localSubdir == "" {
		return fmt.Errorf("--local-subdir must not be empty")
	}
	if ing.opts.group == "" {
		ing.opts.group = rootID
	}
	if !*dryRun {
		upload, err := delivery.NewAdminUploadService(root.Drive.Publisher)
		if err != nil {
			return err
		}
		ing.upload = upload
		ing.folderCreator = root.Drive.DriveUploader
	}

	files, err := ing.walk(ctx, rootID)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("the stock folder %s contains no video files", rootID)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].relPath < files[j].relPath })
	if *limit > 0 && len(files) > *limit {
		files = files[:*limit]
	}

	if !*dryRun {
		deadLettersBefore, err := root.Outbox.EventsRepo.CountByEventTypeAndStatus(ctx, outboxevents.EventAssetIndexRequested, "dead_letter")
		if err != nil {
			return fmt.Errorf("read outbox baseline: %w", err)
		}
		ing.deadLettersBefore = deadLettersBefore
		go root.Outbox.EventsPool.Start(ctx, 1)
		defer func() { _ = root.Outbox.EventsPool.Stop(15 * time.Second) }()
	}

	fmt.Printf("Stock folder %s: %d video files, normalize=%s dry_run=%v parallel=%d local=%s\n",
		rootID, len(files), ing.opts.normalizeMode, ing.opts.dryRun, *parallel, ing.opts.localSubdir)

	if err := ing.run(ctx, files, *parallel); err != nil {
		return err
	}
	// The server memoizes the recursive listing in memory; this process cannot
	// drop it. A marker newer than its snapshot makes the next preflight walk
	// Drive again, so a new clip is visible to the next run instead of after the
	// 10-minute TTL. Best effort: a marker failure only delays by that TTL.
	if !ing.opts.dryRun && ing.indexedFiles.Load() > 0 {
		markerDir := drive.StockListingRefreshDir(cfg.Storage.TempPath())
		if err := drive.WriteStockListingRefreshMarker(markerDir, rootID); err != nil {
			log.Warn("stock folder ingest: refresh marker not written; the server will see the change at the listing TTL",
				zap.String("folder_id", rootID), zap.Error(err))
		}
	}

	fmt.Printf("Done: %d files, %d already assembly-ready, %d normalized, %d indexed, %d failed\n",
		ing.total.Load(), ing.readyFiles.Load(), ing.normalizedFiles.Load(), ing.indexedFiles.Load(), ing.failedFiles.Load())
	if failures := ing.failureLog(); len(failures) > 0 {
		return fmt.Errorf("%d file(s) failed: %s", len(failures), strings.Join(failures, " | "))
	}
	return nil
}

type stockFolderOptions struct {
	folderID        string
	localSubdir     string
	category        string
	group           string
	source          string
	tags            []string
	normalizeMode   string
	dryRun          bool
	reuseYTIdentity bool
	ffmpegPath      string
	ffprobePath     string
}

// stockFile is one video file found in the Drive subtree, with the path
// relative to the root folder so the local mirror and the assets keep the
// library's organisation instead of flattening every clip into one directory.
// sourceDriveID is set only on a derived normalization copy and points at the
// original Drive file whose bytes were normalized.
type stockFile struct {
	info          drive.DriveFileInfo
	relPath       string
	parentID      string
	sourceDriveID string
	normalizedSHA string
}

type stockUploadPublisher interface {
	Publish(ctx context.Context, cmd delivery.AdminUploadCommand) (*delivery.PublishResult, error)
}

type stockFolderCreator interface {
	GetOrCreateFolder(ctx context.Context, name, parentID string) (string, error)
}

// parseStockNormalizeMode resolves the normalization contract. Derived is the
// non-destructive default; inplace is refused unless explicitly acknowledged.
func parseStockNormalizeMode(raw string, legacySet, legacyNormalize, allowInplace bool) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		mode = "derived"
	}
	if legacySet && !legacyNormalize {
		mode = "off"
	}
	switch mode {
	case "derived", "off":
		return mode, nil
	case "inplace":
		if !allowInplace {
			return "", fmt.Errorf("--normalize-mode=inplace requires --allow-inplace-overwrite; use the default --normalize-mode=derived to keep originals untouched")
		}
		return mode, nil
	default:
		return "", fmt.Errorf("--normalize-mode must be derived, inplace or off (got %q)", raw)
	}
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

type stockFolderIngest struct {
	cfg           *config.Config
	log           *zap.Logger
	root          *wiring.ComposeRoot
	upload        stockUploadPublisher
	folderCreator stockFolderCreator
	opts          stockFolderOptions

	deadLettersBefore int64
	// indexMu serialises catalog writes: EnqueueAndIndex + WaitForAssetIndexOutbox
	// share one process-wide outbox queue, so two concurrent index steps would
	// each observe the other's pending event as their own.
	indexMu sync.Mutex
	mu      sync.Mutex
	failed  []string

	total           atomic.Int64
	readyFiles      atomic.Int64
	normalizedFiles atomic.Int64
	indexedFiles    atomic.Int64
	failedFiles     atomic.Int64
}

// stockFolderLister is the one Drive read the walk needs. It is a function so
// the recursion can be exercised without a live Drive.
type stockFolderLister func(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)

func (ing *stockFolderIngest) walk(ctx context.Context, rootID string) ([]stockFile, error) {
	return walkStockFolder(ctx, rootID, ing.root.Drive.Reader.ListFiles)
}

// walkStockFolder lists the subtree and returns the video files. It recurses
// itself (instead of calling ListFilesRecursive) because the local mirror and
// the asset path need the RELATIVE path, which the flat listing discards.
func walkStockFolder(ctx context.Context, rootID string, list stockFolderLister) ([]stockFile, error) {
	type pending struct {
		id    string
		rel   string
		depth int
	}
	queue := []pending{{id: rootID}}
	visited := make(map[string]struct{})
	seen := make(map[string]struct{})
	var files []stockFile
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if _, ok := visited[current.id]; ok {
			continue
		}
		visited[current.id] = struct{}{}
		if len(visited) > ingestMaxFolders {
			return nil, fmt.Errorf("list stock folder %s: more than %d folders", rootID, ingestMaxFolders)
		}
		children, err := list(ctx, current.id)
		if err != nil {
			return nil, fmt.Errorf("list Drive folder %s: %w", current.id, err)
		}
		for _, child := range children {
			if containsPathSeparator(child.Name) {
				return nil, fmt.Errorf("drive file %q (%s) contains a path separator", child.Name, child.ID)
			}
			rel := child.Name
			if current.rel != "" {
				rel = current.rel + "/" + child.Name
			}
			if isDriveFolderInfo(child) {
				if current.depth+1 >= ingestMaxDepth {
					return nil, fmt.Errorf("list stock folder %s: nesting exceeds %d levels at %s", rootID, ingestMaxDepth, rel)
				}
				queue = append(queue, pending{id: child.ID, rel: rel, depth: current.depth + 1})
				continue
			}
			if !isStockVideoInfo(child) {
				continue
			}
			if _, ok := seen[child.ID]; ok {
				continue
			}
			seen[child.ID] = struct{}{}
			files = append(files, stockFile{info: child, relPath: rel, parentID: current.id})
		}
	}
	return files, nil
}

// run processes the files with a small worker pool. The per-file work
// (download, probe, optional encode, upload) is independent and runs in
// parallel; the catalog write is serialised inside indexOne.
func (ing *stockFolderIngest) run(ctx context.Context, files []stockFile, parallel int) error {
	work := make(chan stockFile)
	var wg sync.WaitGroup
	for worker := 0; worker < parallel; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range work {
				if ctx.Err() != nil {
					return
				}
				ing.total.Add(1)
				position := ing.total.Load()
				if err := ing.processOne(ctx, file, position, int64(len(files))); err != nil {
					ing.failedFiles.Add(1)
					ing.mu.Lock()
					ing.failed = append(ing.failed, file.relPath+": "+err.Error())
					ing.mu.Unlock()
					fmt.Printf("FAIL [%d/%d] %s: %v\n", position, len(files), file.relPath, err)
					continue
				}
			}
		}()
	}
	for _, file := range files {
		if ctx.Err() != nil {
			break
		}
		work <- file
	}
	close(work)
	wg.Wait()
	return ctx.Err()
}

func (ing *stockFolderIngest) processOne(ctx context.Context, file stockFile, position, total int64) error {
	localPath := ing.localPath(file)
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return fmt.Errorf("create local directory: %w", err)
	}
	if err := ing.download(ctx, file.info.ID, localPath); err != nil {
		return err
	}
	facts, err := assemblyready.ProbeVideo(ctx, ing.opts.ffprobePath, localPath)
	if err != nil {
		return err
	}
	problems := facts.Deficiencies()
	if ing.opts.dryRun {
		state := "assembly-ready"
		if len(problems) > 0 {
			state = "NON assembly-ready"
		}
		fmt.Printf("AUDIT [%d/%d] %s: %s (%s)\n", position, total, file.relPath, state, strings.Join(problems, "; "))
		if len(problems) == 0 {
			ing.readyFiles.Add(1)
		}
		return nil
	}
	normalized := false
	indexFile := file
	if len(problems) > 0 {
		switch ing.opts.normalizeMode {
		case "off":
			return fmt.Errorf("non assembly-ready (%s); --normalize-mode=off disables re-encode", strings.Join(problems, "; "))
		case "derived", "inplace":
		default:
			return fmt.Errorf("unsupported --normalize-mode %q", ing.opts.normalizeMode)
		}
		tempPath := localPath + ".normalize.mp4"
		normalizedFacts, err := assemblyready.NormalizeVerified(ctx, ing.opts.ffmpegPath, ing.opts.ffprobePath, localPath, tempPath)
		if err != nil {
			_ = os.Remove(tempPath)
			return err
		}
		if ing.opts.normalizeMode == "derived" {
			derivedFile, err := ing.publishDerived(ctx, file, tempPath)
			_ = os.Remove(tempPath)
			if err != nil {
				return err
			}
			indexFile = derivedFile
		} else {
			if err := ing.replaceInPlace(ctx, file, tempPath); err != nil {
				_ = os.Remove(tempPath)
				return err
			}
			if err := os.Rename(tempPath, localPath); err != nil {
				return fmt.Errorf("replace local copy: %w", err)
			}
		}
		facts = normalizedFacts
		ing.normalizedFiles.Add(1)
		normalized = true
	} else {
		ing.readyFiles.Add(1)
	}
	identity, err := ing.indexOne(ctx, indexFile)
	if err != nil {
		return err
	}
	ing.indexedFiles.Add(1)
	if identity == "" {
		identity = indexFile.info.ID
	}
	fmt.Printf("OK [%d/%d] %s: id=%s normalized=%v mode=%s level=%s b_frames=%d avcC=%s gop=%d gop_aligned=%v first_keyframe=%v closed_gop=%v\n",
		position, total, file.relPath, identity, normalized, ing.opts.normalizeMode,
		facts.LevelLabel(), facts.HasBFrames, shortSHA(facts.ExtradataSHA256),
		facts.GOPFrames, facts.GOPAligned, facts.FirstFrameKeyframe, facts.ClosedGOP)
	return nil
}

// publishDerived uploads the canonical encode as a NEW Drive file in the
// original parent's `_normalized/` subfolder. It never sets TargetFileID, so
// the original file and its Drive ID stay untouched. The derived filename is
// content-addressed and ConflictSkip makes a retry reuse the same derived file.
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
	defer os.Remove(tempPath)
	return ing.publishDerived(ctx, file, tempPath)
}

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

// replaceInPlace uploads the canonical encode over the existing Drive file.
// This path is destructive and is reachable only with the explicit
// --allow-inplace-overwrite acknowledgement; derived mode never calls it.
func (ing *stockFolderIngest) replaceInPlace(ctx context.Context, file stockFile, localPath string) error {
	if ing.upload == nil {
		return fmt.Errorf("drive publisher is not wired")
	}
	result, err := ing.upload.Publish(ctx, delivery.AdminUploadCommand{
		LocalPath:    localPath,
		FolderID:     file.parentID,
		Filename:     file.info.Name,
		TargetFileID: file.info.ID,
	})
	if err != nil {
		return fmt.Errorf("upload normalized clip: %w", err)
	}
	if result == nil || strings.TrimSpace(result.FileID) == "" {
		return fmt.Errorf("upload normalized clip: no Drive file ID returned")
	}
	if id := strings.TrimSpace(result.FileID); id != strings.TrimSpace(file.info.ID) {
		return fmt.Errorf("upload normalized clip: Drive returned id %s instead of %s (a new file was created, not an in-place replace)", id, file.info.ID)
	}
	return nil
}

// indexOne writes the catalog row through the same core index-drive-clip uses,
// so the facts a pool preflight reads have one producer.
func (ing *stockFolderIngest) indexOne(ctx context.Context, file stockFile) (string, error) {
	manifest := ing.manifestFor(file)
	if err := manifest.Validate(); err != nil {
		return "", fmt.Errorf("build manifest: %w", err)
	}
	target := ing.identityTarget(ctx, file)
	identity := ""
	if target != nil {
		identity = target.ID
	}
	ing.indexMu.Lock()
	defer ing.indexMu.Unlock()
	_, err := indexDriveClip(ctx, ing.root, ing.cfg, ing.log, manifest, file.info.ID, false, ing.deadLettersBefore, target)
	return identity, err
}

// ytClipIdentityPattern isolates the asset identity a downloaded YouTube clip
// carries in its own file name (BuildClipFilename):
//
//	yt_<11-char video ID>_<start>_<end>_<policy>_<slug>.mp4
//
// The suffix after the policy is editorial and not part of the identity.
var ytClipIdentityPattern = regexp.MustCompile(`^(yt_[A-Za-z0-9_-]{11}_\d+_\d+_v\d+)_`)

// clipIdentityFromName returns the catalog asset ID encoded in a clip file
// name, or "" when the file is not a named YouTube clip.
func clipIdentityFromName(name string) string {
	m := ytClipIdentityPattern.FindStringSubmatch(strings.TrimSpace(name))
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

// identityTarget resolves the catalog row a file name already owns, so a
// re-encode refreshes that row instead of creating a second asset for the same
// bytes. It refuses to reuse an identity whose stored Drive file is another
// file: rebinding an existing clip to different bytes is a data change, not an
// ingest side effect.
func (ing *stockFolderIngest) identityTarget(ctx context.Context, file stockFile) *asset.Asset {
	if !ing.opts.reuseYTIdentity || strings.TrimSpace(file.sourceDriveID) != "" {
		return nil
	}
	id := clipIdentityFromName(file.info.Name)
	if id == "" {
		return nil
	}
	existing, err := ing.root.GetMediaClip(ctx, id)
	if err != nil {
		ing.log.Warn("stock folder ingest: identity lookup failed; falling back to the Drive ID",
			zap.String("asset_id", id), zap.String("drive_file_id", file.info.ID), zap.Error(err))
		return nil
	}
	if existing == nil {
		return nil
	}
	if stored := strings.TrimSpace(existing.DriveFileID()); stored != "" && stored != strings.TrimSpace(file.info.ID) {
		ing.log.Warn("stock folder ingest: clip name identity points at another Drive file; falling back to the Drive ID",
			zap.String("asset_id", id), zap.String("stored_drive_file_id", stored), zap.String("drive_file_id", file.info.ID))
		return nil
	}
	return existing
}

// manifestFor synthesises the catalog row for a stock clip from its location in
// the library. Nothing is invented about the content: the name is the file
// stem, the description names the Drive path, the tags are the path segments.
// Editorial metadata (people, places, transcript) stays whatever the operator
// adds later; the bitstream facts are measured, not declared.
func (ing *stockFolderIngest) manifestFor(file stockFile) *indexClipManifest {
	parentFolderID := strings.TrimSpace(file.parentID)
	if parentFolderID == "" {
		parentFolderID = strings.TrimSpace(ing.opts.folderID)
	}
	stem := strings.TrimSuffix(file.info.Name, filepath.Ext(file.info.Name))
	name := strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(stem))
	if name == "" {
		name = file.info.Name
	}
	relDir := path.Dir(file.relPath)
	description := fmt.Sprintf("Stock clip %s della cartella Drive %s", file.relPath, ing.opts.folderID)
	tagSet := map[string]struct{}{}
	var tagList []string
	addTag := func(tag string) {
		tag = strings.TrimSpace(strings.ToLower(tag))
		if tag == "" {
			return
		}
		if _, ok := tagSet[tag]; ok {
			return
		}
		tagSet[tag] = struct{}{}
		tagList = append(tagList, tag)
	}
	addTag("stock")
	if relDir != "." && relDir != "" {
		for _, segment := range strings.Split(relDir, "/") {
			addTag(strings.NewReplacer("_", " ", "-", " ").Replace(segment))
		}
	}
	for _, tag := range ing.opts.tags {
		addTag(tag)
	}
	metadata := map[string]string{}
	if sourceID := strings.TrimSpace(file.sourceDriveID); sourceID != "" {
		addTag("normalized")
		metadata["source_asset_id"] = sourceID
		metadata["source_drive_file_id"] = sourceID
		metadata["normalization_mode"] = "derived"
		metadata["normalization_profile"] = "assembly_ready_v1"
		metadata["copy_eligible"] = "true"
		if sha := strings.TrimSpace(file.normalizedSHA); sha != "" {
			metadata["normalized_sha256"] = sha
		}
	}
	localSubdir := ing.opts.localSubdir
	if relDir != "." && relDir != "" {
		localSubdir = filepath.Join(localSubdir, filepath.FromSlash(relDir))
	}
	return &indexClipManifest{
		DriveFileID: file.info.ID,
		FolderID:    parentFolderID,
		FolderPath:  strings.Trim(filepath.ToSlash(relDir), ". /"),
		Name:        name,
		Description: description,
		Tags:        tagList,
		Source:      ing.opts.source,
		Category:    ing.opts.category,
		Group:       ing.opts.group,
		LocalSubdir: localSubdir,
		Metadata:    metadata,
	}
}

func (ing *stockFolderIngest) localPath(file stockFile) string {
	// Drive pools may contain duplicate basenames. Keep each download and its
	// .normalize.mp4 sibling isolated by immutable Drive ID so parallel workers
	// never overwrite or rename one another's temporary files.
	return ing.cfg.Storage.FullPath(filepath.Join(ing.cfg.Storage.MediaDir, ing.opts.localSubdir, file.info.ID, filepath.FromSlash(file.relPath)))
}

func (ing *stockFolderIngest) download(ctx context.Context, fileID, localPath string) error {
	reader, _, err := ing.root.Drive.Reader.DownloadFile(ctx, fileID)
	if err != nil {
		return fmt.Errorf("download drive clip %s: %w", fileID, err)
	}
	defer func() { _ = reader.Close() }()
	out, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("create local clip: %w", err)
	}
	if _, err := io.Copy(out, reader); err != nil {
		_ = out.Close()
		return fmt.Errorf("save local clip: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close local clip: %w", err)
	}
	return nil
}

func (ing *stockFolderIngest) failureLog() []string {
	ing.mu.Lock()
	defer ing.mu.Unlock()
	return append([]string{}, ing.failed...)
}

func isDriveFolderInfo(file drive.DriveFileInfo) bool {
	return strings.EqualFold(strings.TrimSpace(file.MimeType), "application/vnd.google-apps.folder")
}

// isStockVideoInfo keeps the walk on the files the remote Master can select:
// video MIME types and the container extensions the catalog ingests. It mirrors
// the stock pool gate so both sides see the same candidate set.
func isStockVideoInfo(file drive.DriveFileInfo) bool {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(file.MimeType)), "video/") {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(file.Name))
	for _, ext := range []string{".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

func containsPathSeparator(name string) bool {
	return strings.ContainsAny(name, `/\`)
}

// shortSHA renders the avcC identity for a log line without pretending to be
// the full digest.
func shortSHA(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "assente"
	}
	if len(value) <= 12 {
		return value
	}
	return value[:12] + "…"
}
