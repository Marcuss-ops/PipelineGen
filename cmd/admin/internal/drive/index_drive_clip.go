// cmd/admin/index_drive_clip.go — Sprint 2.2
//
// Replaces the per-animal hardcoded indexers retired in this sprint:
//   - cmd/admin/index_beluga_clip.go     (runIndexBelugaClip)
//   - cmd/admin/index_drive_fish_clip.go (runIndexDriveFishClip)
//
// Operational data (Drive ID, name, tags, description, timeline,
// fallback policy) is now supplied by a JSON manifest under
// cmd/admin/manifests/*.json. The CLI surface is intentionally narrow:
//
//	admin index-drive-clip --manifest <path.json>
//	admin index-drive-clip --manifest <path.json> --drive-file-id <override>
//	admin index-drive-clip --asset-id <asset-id> [--drive-file-id <override>]
//
// The --asset-id form re-indexes an EXISTING row in place: it refreshes the
// measured bitstream facts, duration and CAS location while preserving the
// asset ID and editorial identity. It is the fix for a row indexed before the
// bitstream audit (extradata_sha256 empty) — creating a second row with the
// Drive file ID as its asset ID would split the identity the payloads and the
// pool already reference.
//
// Behaviour preserved from the retired commands:
//   - Drive metadata fetch + non-trashed guard
//   - Local download under cfg.Storage.MediaDir/<local_subdir|category>
//   - ffprobe duration + per-manifest fallback policy
//   - sha256 of the downloaded file
//   - video bitstream audit (codec/profile/level/B-frame/geometry/extradata)
//   - Asset population: Name, Filename, Source, MediaType, Category,
//     Group, Duration, Tags, SearchTerms, SearchText, LifecycleState,
//     DriveFileID, DriveLink, DownloadLink, LocalPath, ContentSHA256,
//     MetadataString (mime_type + video facts + free-form manifest.Metadata)
//   - Dispatcher.EnqueueAndIndex(ctx, clip, hash) + waitForAssetIndexOutbox
//
// The bitstream facts are the difference between a preflight that means
// something and one that only means "a row exists": the stock pool gate
// refuses a pool whose rows are not VELOX_ASSEMBLY_READY_V1, and it can only do
// that by reading them from the catalog (ticket 20, 2026-12-06).
//
// Sprint 1.2 (per-event wait + IndexAssetAndWait application service)
// is intentionally out of scope here: the goal of Sprint 2.2 is to
// retire the hardcoded files; the global-count wait and the
// per-command EventsPool.Start remain in place until Sprint 1.2 lands.

package drive

import (
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"

	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/rustexec"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/toolchain"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outbox"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outboxevents"
)

func RunIndexDriveClip(args []string) error {
	fs := flag.NewFlagSet("index-drive-clip", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	manifestPath := fs.String("manifest", "", "Path to the index-clip JSON manifest (required unless --asset-id is set)")
	driveIDOverride := fs.String("drive-file-id", "", "Override the manifest's drive_file_id (optional)")
	assetID := fs.String("asset-id", "", "Re-index this existing asset in place, preserving its ID and editorial fields (optional)")
	allowDeclared := fs.Bool("allow-declared-duration", false, "Permit using the manifest's duration_fallback_seconds when ffprobe fails. The asset is then tagged metadata.duration_source=declared_fallback. Without this flag, probe failure fails closed.")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reindexAssetID := strings.TrimSpace(*assetID)
	if strings.TrimSpace(*manifestPath) == "" && reindexAssetID == "" {
		return fmt.Errorf("--manifest is required unless --asset-id is set")
	}

	var manifest *indexClipManifest
	if strings.TrimSpace(*manifestPath) != "" {
		loaded, err := loadIndexClipManifest(*manifestPath)
		if err != nil {
			return fmt.Errorf("load manifest %s: %w", *manifestPath, err)
		}
		manifest = loaded
	}

	driveID := strings.TrimSpace(*driveIDOverride)
	if driveID == "" && manifest != nil {
		driveID = strings.TrimSpace(manifest.DriveFileID)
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
	// The admin composition builds the dispatcher before the canonical media
	// writer is attached, so its media path is closed. Rebind it to the
	// canonical committer exactly like the server's process bundle does;
	// otherwise every index fails with "canonical AssetCommitter is required"
	// before the file reaches the catalog.
	if committer, ok := root.CanonicalAssetWriter.(persistence.AssetCommitter); ok && committer != nil && root.DB != nil && root.DB.DB != nil {
		root.Outbox.Dispatcher = outbox.NewDispatcher(
			root.Outbox.EventsRepo,
			outbox.NewManager(root.DB.DB, log),
			log,
			committer,
		)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	var target *asset.Asset
	if reindexAssetID != "" {
		existing, err := root.GetMediaClip(ctx, reindexAssetID)
		if err != nil {
			return fmt.Errorf("read asset %s: %w", reindexAssetID, err)
		}
		if existing == nil {
			return fmt.Errorf("asset %s not found in the media catalog", reindexAssetID)
		}
		if driveID == "" {
			driveID = strings.TrimSpace(existing.DriveFileID())
		}
		if err := validateReindexBinding(existing, driveID); err != nil {
			return err
		}
		if manifest == nil {
			manifest = reindexManifest(existing, driveID)
		}
		target = existing
	}
	if driveID == "" {
		return fmt.Errorf("drive_file_id is required (set in manifest, pass --drive-file-id, or use --asset-id on a row with a Drive file)")
	}
	// The clip index is the authoritative source of assembly metadata; a stale
	// ffprobe would certify field_order=unknown. Refuse before touching Drive.
	if _, err := toolchain.Verify(ctx, cfg.External.FfmpegPath, cfg.External.ResolvedFFprobePath()); err != nil {
		return fmt.Errorf("media toolchain check: %w", err)
	}
	deadLettersBefore, err := root.Outbox.EventsRepo.CountByEventTypeAndStatus(ctx, outboxevents.EventAssetIndexRequested, "dead_letter")
	if err != nil {
		return fmt.Errorf("read outbox baseline: %w", err)
	}
	go root.Outbox.EventsPool.Start(ctx, 1)
	defer func() { _ = root.Outbox.EventsPool.Stop(15 * time.Second) }()

	indexed, err := indexDriveClip(ctx, root, cfg, log, manifest, driveID, *allowDeclared, deadLettersBefore, target)
	if err != nil {
		return err
	}
	// The commit's asset.index.requested key is deterministic, so re-indexing a
	// row whose event already reached a terminal status inserts NOTHING: the
	// row stays DISCOVERED with no embedding and the command still exits 0
	// (ticket rossella-izzo-clips-20261212/07). RequestIndex owns exactly that
	// decision — coalesce into a pending event, or mint a fresh key when the
	// existing one is terminal — so the explicit in-place reindex (--asset-id)
	// asks it instead of guessing. A fresh batch does not: its event is already
	// the one the commit emitted, and asking again would double-index it.
	if target != nil {
		if err := requestIndexAfterCommit(ctx, root, indexed.ID); err != nil {
			return err
		}
	}
	fmt.Printf("Drive clip indexed: id=%s name=%s duration=%.3fs duration_source=%s level=%s b_frames=%d extradata=%s gop=%d gop_aligned=%v first_keyframe=%v closed_gop=%v local=%s manifest=%s\n",
		indexed.ID, indexed.Name, indexed.Duration.Seconds(), indexed.DurationSource,
		indexed.Facts.LevelLabel(), indexed.Facts.HasBFrames, indexed.Facts.ExtradataSHA256,
		indexed.Facts.GOPFrames, indexed.Facts.GOPAligned,
		indexed.Facts.FirstFrameKeyframe, indexed.Facts.ClosedGOP,
		indexed.LocalPath, *manifestPath)
	return nil
}

// guardCASPath refuses a content-address store that is not absolute or that
// lands inside ops/jobs.
//
// storage.data_dir is resolved against the process working directory, so an
// index run started from ops/jobs/<job> silently created a second CAS there
// and wrote that path into the catalog (ticket
// rossella-izzo-clips-20261212/05). Fail closed instead of duplicating bytes
// in a directory that is not durable.
func guardCASPath(casDir string) error {
	slash := filepath.ToSlash(casDir)
	if strings.Contains(slash, "/ops/jobs") {
		return fmt.Errorf("refusing to write the CAS inside ops/jobs (%s): storage.data_dir resolved against the working directory; run admin from the repository root or with an absolute data dir", casDir)
	}
	if !filepath.IsAbs(casDir) {
		return fmt.Errorf("refusing to write the CAS to a relative path (%s): the content store must be absolute so two working directories cannot disagree", casDir)
	}
	return nil
}

// requestIndexAfterCommit re-emits asset.index.requested through the canonical
// requester. The requester coalesces into an in-flight event and mints a fresh
// idempotency key (":reindex:<uuid>") when the deterministic one is already
// terminal, which is the only way a re-created row gets an embedding.
func requestIndexAfterCommit(ctx context.Context, root *wiring.ComposeRoot, assetID string) error {
	if root == nil || root.MediaPostgres == nil {
		return fmt.Errorf("request reindex for asset %s: PostgreSQL media handle is not wired, the row would stay unindexed", assetID)
	}
	requester := pgmedia.NewReindexRequester(root.MediaPostgres)
	if requester == nil {
		return fmt.Errorf("request reindex for asset %s: reindex requester is unavailable", assetID)
	}
	if err := requester.RequestIndex(ctx, assetID); err != nil {
		return fmt.Errorf("request reindex for asset %s: %w", assetID, err)
	}
	return nil
}

// reindexManifest derives the minimum manifest for an in-place reindex from the
// row being refreshed. It intentionally invents no description and no search
// text: those are editorial fields the operator owns, and indexDriveClip keeps
// them untouched when a target asset is supplied.
func reindexManifest(existing *asset.Asset, driveID string) *indexClipManifest {
	category := strings.TrimSpace(existing.Category)
	if category == "" {
		category = "stock"
	}
	source := strings.TrimSpace(string(existing.Source))
	if source == "" {
		source = "clip_drive"
	}
	return &indexClipManifest{
		DriveFileID:     strings.TrimSpace(driveID),
		Name:            existing.Name,
		Tags:            append([]string{}, existing.Tags...),
		Source:          source,
		Category:        category,
		Group:           existing.Group,
		LocalSubdir:     category,
		DefaultFilename: existing.Filename,
	}
}

// validateReindexBinding refuses to rebind an existing asset to a different
// Drive file. A reindex measures the bytes of the row's own source; silently
// pointing the row at another file would rewrite the identity every payload
// and pool reference already uses.
func validateReindexBinding(existing *asset.Asset, driveID string) error {
	if existing == nil {
		return fmt.Errorf("reindex target is required")
	}
	bound := strings.TrimSpace(existing.DriveFileID())
	requested := strings.TrimSpace(driveID)
	if bound == "" || requested == "" || strings.EqualFold(bound, requested) {
		return nil
	}
	return fmt.Errorf("asset %s is bound to Drive file %s, not %s: reindex refuses to silently rebind a different file", existing.ID, bound, requested)
}

// indexedClip is the outcome of one catalog write, so callers (the single-clip
// command and the bulk folder ingest) can report the same facts.
type indexedClip struct {
	ID             string
	Name           string
	Duration       time.Duration
	DurationSource string
	LocalPath      string
	Facts          assemblyready.VideoFacts
}

// indexDriveClip downloads ONE Drive file, audits its video bitstream, hashes
// the served bytes and writes the catalog row. It is the single indexing path:
// `index-drive-clip` and `ingest-stock-folder` both call it, so the metadata a
// pool preflight reads is produced by exactly one implementation.
//
// target, when non-nil, is an existing row to refresh in place: the caller has
// already validated its ID and Drive binding (see validateReindexBinding), so
// editorial fields stay as they are and only the measured facts are rewritten.
//
// The caller owns the composition, the outbox pool and the context.
func indexDriveClip(
	ctx context.Context,
	root *wiring.ComposeRoot,
	cfg *config.Config,
	log *zap.Logger,
	manifest *indexClipManifest,
	driveID string,
	allowDeclared bool,
	deadLettersBefore int64,
	target *asset.Asset,
) (*indexedClip, error) {
	driveID = strings.TrimSpace(driveID)
	if driveID == "" {
		return nil, fmt.Errorf("drive_file_id is required")
	}
	if manifest == nil {
		return nil, fmt.Errorf("manifest is required")
	}

	meta, err := root.Drive.Reader.GetFileMeta(ctx, driveID)
	if err != nil {
		return nil, fmt.Errorf("read Drive metadata: %w", err)
	}
	if meta == nil || meta.Trashed {
		return nil, fmt.Errorf("drive file is missing or trashed")
	}

	filename := strings.TrimSpace(meta.Name)
	if filename == "" {
		filename = strings.TrimSpace(manifest.DefaultFilename)
	}
	if filename == "" {
		return nil, fmt.Errorf("drive file name is empty and manifest does not provide default_filename")
	}

	localSubdir := strings.TrimSpace(manifest.LocalSubdir)
	if localSubdir == "" {
		localSubdir = strings.TrimSpace(manifest.Category)
	}
	if localSubdir == "" {
		return nil, fmt.Errorf("manifest must declare local_subdir or category")
	}
	// localSubdir remains an editorial recommendation, not a storage key.
	// The bytes live under their content address so two Drive files with the
	// same name can never overwrite each other (r4z).
	casDir := cfg.Storage.FullPath(filepath.Join("cas", "sha256"))
	if err := guardCASPath(casDir); err != nil {
		return nil, err
	}

	reader, _, err := root.Drive.Reader.DownloadFile(ctx, driveID)
	if err != nil {
		return nil, fmt.Errorf("download Drive clip: %w", err)
	}
	defer func() { _ = reader.Close() }()
	localPath, hash, size, err := downloadDriveClipToCAS(casDir, reader, filepath.Ext(filename), meta.Size)
	if err != nil {
		return nil, fmt.Errorf("store Drive clip in CAS: %w", err)
	}

	// Bitstream audit. Fail closed: a video the probe cannot describe is a video
	// whose assembly-readiness is unknown, and an unknown file must never enter
	// a pool the preflight declares clean.
	facts, err := assemblyready.ProbeVideo(ctx, assemblyready.FFprobePath(cfg.External.FfmpegPath), localPath)
	if err != nil {
		return nil, fmt.Errorf("audit clip bitstream: %w", err)
	}

	duration, durationSource, err := resolveClipDuration(facts.StreamDuration, nil, manifest.DurationFallbackSeconds, allowDeclared)
	if err != nil {
		return nil, fmt.Errorf("measure video stream duration: %w", err)
	}
	prober := rustexec.NewVideoProcessor(cfg.External.RustMusclesPath, cfg.External.FfmpegPath, log)
	containerDuration, containerErr := cli.ProbeSoundEffectDuration(ctx, prober, localPath)
	durationMismatch := containerErr == nil && absDuration(containerDuration-duration) > 250*time.Millisecond
	if durationMismatch {
		log.Warn("container and video stream durations differ; indexing by video stream duration",
			zap.String("file", filename),
			zap.Int64("container_duration_ms", containerDuration.Milliseconds()),
			zap.Int64("video_duration_ms", duration.Milliseconds()),
		)
	}

	clip := target
	if clip == nil {
		clip, err = root.GetMediaClip(ctx, driveID)
		if err != nil {
			return nil, fmt.Errorf("look up existing clip: %w", err)
		}
	}
	now := time.Now().UTC()
	if clip == nil {
		clip = &asset.Asset{ID: driveID, CreatedAt: now}
	}
	if target == nil {
		// New row: the manifest is the editorial source.
		clip.Name = manifest.Name
		clip.Source = asset.Source(manifest.Source)
		clip.Category = manifest.Category
		clip.Group = manifest.Group
		clip.Tags = append([]string{}, manifest.Tags...)
		clip.SearchTerms = append([]string{}, clip.Tags...)

		searchTextParts := []string{clip.Name, manifest.Description}
		if alt := strings.TrimSpace(manifest.DescriptionAlt); alt != "" {
			searchTextParts = append(searchTextParts, alt)
		}
		searchTextParts = append(searchTextParts, strings.Join(clip.Tags, " "))
		clip.SearchText = strings.Join(searchTextParts, " ")
	}
	clip.Filename = filename
	clip.MediaType = asset.MediaType("video")
	clip.Duration = duration
	clip.LifecycleState = asset.StateActive
	clip.UpdatedAt = now
	clip.SetDriveFileID(driveID)
	clip.SetDriveLink("https://drive.google.com/file/d/" + driveID + "/view")
	clip.SetDownloadLink("https://drive.google.com/uc?export=download&id=" + driveID)
	clip.SetLocalPath(localPath)
	if folderID := strings.TrimSpace(manifest.FolderID); folderID != "" {
		clip.SetFolderID(folderID)
	}
	if folderPath := strings.TrimSpace(manifest.FolderPath); folderPath != "" {
		clip.SetFolderPath(folderPath)
	}
	clip.SetContentHash(hash)
	// Physical facts are written as numbers, through the canonical setters.
	// A string here was readable only by MetadataInt (not GetMetadataInt), so
	// the same row reported 763877 to one consumer and 0 to another
	// (ticket asset-semantic-hardening/02).
	clip.SetSizeBytes(size)
	// drive_bytes is the size Drive declares for the file we just downloaded.
	// It is rewritten here so a re-encode that replaces the bytes in place
	// cannot leave a size that describes a file which no longer exists.
	clip.SetMetadataInt64("drive_bytes", meta.Size)
	clip.SetMetadataString("mime_type", meta.MimeType)
	// duration_source tags how the duration above was obtained:
	//   "measured"           — ffprobe succeeded
	//   "declared_fallback"  — probe failed and the manifest's
	//                          duration_fallback_seconds was honoured
	//                          via --allow-declared-duration
	// The key is set unconditionally so downstream consumers can
	// filter on it without inspecting the asset's history.
	clip.SetMetadataString("duration_source", durationSource)
	clip.SetMetadataString("container_duration_ms", durationOrZero(containerDuration, containerErr))
	clip.SetMetadataString("video_duration_mismatch", fmt.Sprintf("%t", durationMismatch))
	// The bitstream facts the stock preflight gates on. Written in the same
	// row update as the hash, so a visible row always has a measured profile.
	for key, value := range facts.Metadata() {
		clip.SetMetadataString(key, value)
	}
	// Editorial metadata is applied last, but it must never overwrite a fact
	// the ingest just measured: the manifest is an editorial surface, not an
	// authority for byte identity, size, duration or video facts. A reserved
	// key is logged and skipped rather than silently replacing the certified
	// value (ticket asset-semantic-hardening/02).
	for k, v := range manifest.Metadata {
		if isReservedAssetMetadata(k) {
			log.Warn("manifest metadata key is reserved by the ingest; keeping the measured value",
				zap.String("file", filename), zap.String("key", k))
			continue
		}
		clip.SetMetadataString(k, v)
	}

	if err := root.Outbox.Dispatcher.EnqueueAndIndex(ctx, clip, hash); err != nil {
		return nil, fmt.Errorf("save and index drive clip: %w", err)
	}
	// Only THIS clip's outbox events decide whether the index succeeded. The
	// global counter turned another job's dead letter into a failure here
	// (ticket rossella-izzo-clips-20261212/09).
	if err := cli.WaitForAssetIndexOutboxAsset(ctx, root, clip.ID); err != nil {
		return nil, fmt.Errorf("wait for asset index (asset=%s drive=%s): %w", clip.ID, driveID, err)
	}
	return &indexedClip{
		ID:             clip.ID,
		Name:           clip.Name,
		Duration:       duration,
		DurationSource: durationSource,
		LocalPath:      localPath,
		Facts:          facts,
	}, nil
}

// reservedAssetMetadataKeys are the asset facts the ingest measures. The
// manifest may describe a clip editorially (title, tags, description, subject,
// timeline), but it cannot redefine what bytes the asset is or how they were
// probed. Keeping this list next to the writer is the point of enforcement:
// a future manifest key cannot reopen the stale-size bug by accident.
var reservedAssetMetadataKeys = map[string]struct{}{
	"sha256": {}, "content_hash": {}, "content_sha256": {}, "binary_sha256": {},
	"legacy_file_md5": {}, "google_drive_md5": {},
	"size_bytes": {}, "drive_bytes": {}, "size_source": {}, "size_verified_at": {},
	"duration": {}, "duration_ms": {}, "duration_us": {}, "duration_source": {},
	"container_duration_ms": {}, "video_duration_mismatch": {},
	"mime_type": {}, "drive_file_id": {}, "drive_link": {},
	"download_link": {}, "local_path": {},
	"folder_id": {}, "folder_path": {}, "parent_folder_id": {},
	"origin": {}, "video_contract_id": {}, "video_probe": {},
	"delivery_status": {}, "index_state": {},
	"is_folder": {}, "depth": {}, "child_count": {},
}

// isReservedAssetMetadata reports whether `key` is owned by the measured
// ingest. The video_ prefix covers every assemblyready.VideoFacts key without
// copying that list here and drifting from it.
func isReservedAssetMetadata(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	if normalized == "" {
		return true
	}
	if strings.HasPrefix(normalized, "video_") {
		return true
	}
	_, reserved := reservedAssetMetadataKeys[normalized]
	return reserved
}

func absDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}

func durationOrZero(value time.Duration, err error) string {
	if err != nil || value <= 0 {
		return "0"
	}
	return fmt.Sprintf("%d", value.Milliseconds())
}

// resolveClipDuration decides which duration to use for the indexed clip
// without ever producing a silent false success on probe failure.
//
// Behaviour:
//   - probeErr == nil and probeDur > 0:
//     return (probeDur, "measured", nil)
//   - probeErr == nil and probeDur <= 0:
//     return error (degenerate probe result, e.g. empty path)
//   - probeErr != nil, fallbackSeconds <= 0:
//     return error (no declared fallback to honour)
//   - probeErr != nil, fallbackSeconds > 0, !allowDeclared:
//     return error mentioning --allow-declared-duration
//   - probeErr != nil, fallbackSeconds > 0, allowDeclared:
//     return (fallbackSeconds * time.Second, "declared_fallback", nil)
//
// The caller MUST fail closed on any error returned here; never swallow
// it and substitute a hardcoded value.
func resolveClipDuration(probeDur time.Duration, probeErr error, fallbackSeconds int, allowDeclared bool) (time.Duration, string, error) {
	if probeErr == nil {
		if probeDur <= 0 {
			return 0, "", fmt.Errorf("probe returned non-positive duration %s (degenerate result; refusing to index)", probeDur)
		}
		return probeDur, "measured", nil
	}
	if fallbackSeconds <= 0 {
		return 0, "", fmt.Errorf("probe clip duration: %w", probeErr)
	}
	if !allowDeclared {
		return 0, "", fmt.Errorf("probe clip duration failed and manifest declares fallback (%ds); pass --allow-declared-duration to honour it: %w", fallbackSeconds, probeErr)
	}
	return time.Duration(fallbackSeconds) * time.Second, "declared_fallback", nil
}
