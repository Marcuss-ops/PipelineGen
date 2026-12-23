package drive

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/event"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

type externalClipManifest struct {
	VideoID    string                 `json:"video_id"`
	VideoURL   string                 `json:"video_url"`
	VideoTitle string                 `json:"video_title"`
	Channel    string                 `json:"channel"`
	Uploader   string                 `json:"uploader"`
	Clips      []externalManifestClip `json:"clips"`
}

type externalManifestClip struct {
	ClipID         string          `json:"clip_id"`
	Filename       string          `json:"file"`
	Type           string          `json:"type"`
	Topic          string          `json:"topic"`
	Summary        string          `json:"summary"`
	SourceTime     sourceTime      `json:"source_time"`
	Transcription  json.RawMessage `json:"transcription"`
	Speaker        json.RawMessage `json:"speaker"`
	PeopleEntities json.RawMessage `json:"people_entities"`
	FactCheck      json.RawMessage `json:"fact_check"`
	ParentClipID   any             `json:"parent_clip_id"`
	PartIndex      int             `json:"part_index"`
	PartCount      int             `json:"part_count"`
}

type sourceTime struct {
	Start           string `json:"start"`
	End             string `json:"end"`
	DurationSeconds int64  `json:"duration_seconds"`
}

// RunImportClipManifest imports an external clip batch using its editorial
// manifest plus live Drive file metadata. It downloads and hashes each source,
// then commits the asset, Drive location, manifest metadata, and index event
// through the canonical media writer.
func RunImportClipManifest(args []string) error {
	fs := flag.NewFlagSet("import-clip-manifest", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	manifestPath := fs.String("manifest", "", "external clips.json manifest")
	driveFolderID := fs.String("drive-folder-id", "", "Drive folder containing the manifest's mp4 files")
	category := fs.String("category", "general", "asset category")
	limit := fs.Int("limit", 0, "import at most N manifest clips (0 = all)")
	apply := fs.Bool("apply", false, "download, commit and request canonical indexing")
	reindexOnly := fs.Bool("reindex-only", false, "request indexing for already-imported manifest assets without downloading them")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*manifestPath) == "" || strings.TrimSpace(*driveFolderID) == "" {
		return fmt.Errorf("--manifest and --drive-folder-id are required")
	}
	manifest, err := loadExternalClipManifest(*manifestPath)
	if err != nil {
		return err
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
	if root == nil || root.Drive == nil || root.Drive.Reader == nil {
		return fmt.Errorf("drive reader is required")
	}
	if root.CanonicalAssetWriter == nil {
		return fmt.Errorf("canonical media PostgreSQL writer is not wired")
	}
	if *apply && (root.MediaPostgres == nil || root.Outbox == nil || root.Outbox.MediaIndexWorker == nil) {
		return fmt.Errorf("canonical PostgreSQL media index worker is not wired; refusing an import that cannot be indexed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancel()
	files, err := root.Drive.Reader.ListFiles(ctx, strings.TrimSpace(*driveFolderID))
	if err != nil {
		return fmt.Errorf("list all Drive pages in %s: %w", *driveFolderID, err)
	}
	candidates, err := externalManifestCandidates(manifest, files)
	if err != nil {
		return err
	}
	if *limit > 0 && *limit < len(candidates) {
		candidates = candidates[:*limit]
	}

	if !*apply {
		for _, candidate := range candidates {
			fmt.Printf("plan   %s drive=%s size=%d topic=%q\n", candidate.ClipID, candidate.DriveFileID, candidate.SizeBytes, candidate.ExtraMetadata["topic"])
		}
		fmt.Printf("plan: %d manifest clip(s) matched live Drive files; no writes (pass --apply)\n", len(candidates))
		return nil
	}

	workerCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()
	go root.Outbox.MediaIndexWorker.Run(workerCtx, 200*time.Millisecond, 2*time.Minute, nil)

	imported := 0
	if *reindexOnly {
		mutator, ok := root.CanonicalAssetWriter.(persistence.AssetMutator)
		if !ok {
			return fmt.Errorf("canonical media writer does not expose asset mutation")
		}
		for _, candidate := range candidates {
			var contentHash string
			err := root.MediaPostgres.QueryRowContext(ctx, `
				SELECT COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''))
				FROM media_assets WHERE id=$1 AND deleted_at IS NULL
			`, candidate.ClipID).Scan(&contentHash)
			if err != nil {
				return fmt.Errorf("read existing hash for %s: %w", candidate.ClipID, err)
			}
			if len(contentHash) != 64 {
				return fmt.Errorf("asset %s has no SHA-256 content identity", candidate.ClipID)
			}
			eventSuffix, err := externalManifestIndexSuffix(candidate.ExtraMetadata)
			if err != nil {
				return fmt.Errorf("fingerprint manifest metadata for %s: %w", candidate.ClipID, err)
			}
			if err := mutator.PatchAsset(ctx, persistence.AssetPatch{
				AssetID: candidate.ClipID, RequestIndex: true,
				Source: "youtube", MediaType: "video", SourceVersion: contentHash,
				EventKeySuffix: eventSuffix,
			}); err != nil {
				return fmt.Errorf("request re-index for %s: %w", candidate.ClipID, err)
			}
			imported++
		}
	} else {
		for _, candidate := range candidates {
			localDir := cfg.Storage.FullPath(filepath.Join(cfg.Storage.MediaDir, "clips", "external", manifest.VideoID))
			localPath := filepath.Join(localDir, candidate.Filename)
			if err := rehydrateOneClip(ctx, root, log, candidate, localPath, strings.TrimSpace(*category), manifest.VideoID, assemblyready.FFprobePath(cfg.External.FfmpegPath), false, false); err != nil {
				return fmt.Errorf("import %s: %w", candidate.ClipID, err)
			}
			imported++
			fmt.Printf("ok     %s size=%d\n", candidate.ClipID, candidate.SizeBytes)
		}
	}
	if err := waitForExternalClipIndex(ctx, root.MediaPostgres, manifest.VideoID, imported); err != nil {
		return fmt.Errorf("wait for canonical clip indexing: %w", err)
	}
	if *reindexOnly {
		fmt.Printf("import-clip-manifest: reindexed=%d video=%s\n", imported, manifest.VideoID)
	} else {
		fmt.Printf("import-clip-manifest: imported=%d video=%s\n", imported, manifest.VideoID)
	}
	return nil
}

func waitForExternalClipIndex(ctx context.Context, db *sql.DB, videoID string, expected int) error {
	if db == nil || expected <= 0 {
		return fmt.Errorf("media database and expected clip count are required")
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		var total, indexed, deadLetters int
		err := db.QueryRowContext(ctx, `
			SELECT count(*),
			       count(*) FILTER (WHERE NULLIF(metadata_json::jsonb->>'indexed_content_hash', '') =
			                        COALESCE(NULLIF(binary_sha256, ''), NULLIF(content_sha256, ''))),
			       (SELECT count(*) FROM outbox_events
			        WHERE event_type=$3 AND status='dead_letter'
			          AND left(aggregate_id, $1)=$2)
			FROM media_assets
			WHERE left(id, $1)=$2`, len(videoID), videoID, event.AssetIndexRequested).Scan(&total, &indexed, &deadLetters)
		if err != nil {
			return fmt.Errorf("read clip index fence: %w", err)
		}
		if deadLetters > 0 {
			return fmt.Errorf("%d clip indexing event(s) entered dead_letter", deadLetters)
		}
		if total == expected && indexed == expected {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("indexed %d of %d clips before timeout: %w", indexed, expected, ctx.Err())
		case <-ticker.C:
		}
	}
}

func loadExternalClipManifest(path string) (externalClipManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return externalClipManifest{}, fmt.Errorf("read clip manifest: %w", err)
	}
	var manifest externalClipManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return externalClipManifest{}, fmt.Errorf("decode clip manifest: %w", err)
	}
	manifest.VideoID = strings.TrimSpace(manifest.VideoID)
	if manifest.VideoID == "" || len(manifest.Clips) == 0 {
		return externalClipManifest{}, fmt.Errorf("clip manifest must contain video_id and clips")
	}
	return manifest, nil
}

func externalManifestCandidates(manifest externalClipManifest, files []drive.DriveFileInfo) ([]rehydrateCandidate, error) {
	byName := make(map[string]drive.DriveFileInfo, len(files))
	for _, file := range files {
		name := filepath.Base(strings.TrimSpace(file.Name))
		if name == "" {
			continue
		}
		if prior, exists := byName[name]; exists && prior.ID != file.ID {
			return nil, fmt.Errorf("drive folder contains duplicate filenames %q (%s, %s)", name, prior.ID, file.ID)
		}
		byName[name] = file
	}
	seenIDs := make(map[string]struct{}, len(manifest.Clips))
	seenDriveIDs := make(map[string]struct{}, len(manifest.Clips))
	candidates := make([]rehydrateCandidate, 0, len(manifest.Clips))
	var missing []string
	for _, clip := range manifest.Clips {
		clip.ClipID = strings.TrimSpace(clip.ClipID)
		clip.Filename = filepath.Base(strings.TrimSpace(clip.Filename))
		if !externalClipAssetIDPattern.MatchString(clip.ClipID) || !strings.HasPrefix(clip.ClipID, manifest.VideoID+"_") {
			return nil, fmt.Errorf("manifest clip_id %q is not a canonical external clip id for video %q", clip.ClipID, manifest.VideoID)
		}
		if _, duplicate := seenIDs[clip.ClipID]; duplicate {
			return nil, fmt.Errorf("manifest contains duplicate clip_id %q", clip.ClipID)
		}
		seenIDs[clip.ClipID] = struct{}{}
		file, ok := byName[clip.Filename]
		if !ok {
			missing = append(missing, clip.Filename)
			continue
		}
		if file.ID == "" || file.Size <= 0 {
			return nil, fmt.Errorf("drive file %q has no file id or positive size", clip.Filename)
		}
		if _, duplicate := seenDriveIDs[file.ID]; duplicate {
			return nil, fmt.Errorf("drive file %s maps to more than one manifest clip", file.ID)
		}
		seenDriveIDs[file.ID] = struct{}{}
		startMS, err := parseManifestTimestamp(clip.SourceTime.Start)
		if err != nil {
			return nil, fmt.Errorf("clip %s source_time.start: %w", clip.ClipID, err)
		}
		endMS, err := parseManifestTimestamp(clip.SourceTime.End)
		if err != nil || endMS <= startMS {
			return nil, fmt.Errorf("clip %s has invalid source_time end %q", clip.ClipID, clip.SourceTime.End)
		}
		metadata := map[string]any{
			"topic": clip.Topic, "summary": clip.Summary, "source_time": clip.SourceTime,
			"clip_type": clip.Type, "parent_clip_id": clip.ParentClipID,
			"part_index": clip.PartIndex, "part_count": clip.PartCount,
			"video_title": manifest.VideoTitle, "channel": manifest.Channel, "uploader": manifest.Uploader,
			"transcription": rawJSONValue(clip.Transcription), "speaker": rawJSONValue(clip.Speaker),
			"people_entities": rawJSONValue(clip.PeopleEntities), "fact_check": rawJSONValue(clip.FactCheck),
		}
		transcriptText := ""
		var transcript struct {
			Text string `json:"text"`
		}
		if len(clip.Transcription) > 0 {
			_ = json.Unmarshal(clip.Transcription, &transcript)
			transcriptText = transcript.Text
			metadata["transcript_text"] = transcriptText
		}
		name := strings.TrimSpace(clip.Topic)
		if name == "" {
			name = clip.ClipID
		}
		candidates = append(candidates, rehydrateCandidate{
			ClipID: clip.ClipID, VideoID: manifest.VideoID, DriveFileID: file.ID,
			DriveName: file.Name, SizeBytes: file.Size, StartMs: startMS, EndMs: endMS,
			Filename: clip.Filename, Name: name, ExtraMetadata: metadata,
		})
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("%d manifest file(s) are missing from Drive folder: %s", len(missing), strings.Join(missing, ", "))
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ClipID < candidates[j].ClipID })
	return candidates, nil
}

var externalClipAssetIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+_(?:main|hook)_\d+_part\d+$`)

func parseManifestTimestamp(value string) (int64, error) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, fmt.Errorf("invalid timestamp %q", value)
	}
	var hours, minutes, seconds int64
	var err error
	if len(parts) == 3 {
		if hours, err = strconv.ParseInt(parts[0], 10, 64); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
		if minutes, err = strconv.ParseInt(parts[1], 10, 64); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
		if seconds, err = strconv.ParseInt(parts[2], 10, 64); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
	} else {
		if minutes, err = strconv.ParseInt(parts[0], 10, 64); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
		if seconds, err = strconv.ParseInt(parts[1], 10, 64); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
	}
	if hours < 0 || minutes < 0 || seconds < 0 || minutes >= 60 && len(parts) == 3 || seconds >= 60 {
		return 0, fmt.Errorf("invalid timestamp %q", value)
	}
	return ((hours*60+minutes)*60 + seconds) * 1000, nil
}

func rawJSONValue(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	return value
}
