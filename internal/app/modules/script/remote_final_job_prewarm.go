package script

// remote_final_job_prewarm.go connects the Producer 77 to the Master's
// canonical cache-only prewarm (asset.prewarm.v1). It is NOT a handoff: no
// render plan, audio or overlay is required. It sends only immutable sources
// whose SHA-256 and size are already known, so the pinned worker can verify
// and cache them while the LLM writes the script. PREPARE remains the source
// of truth; every failure here is best-effort.

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

const (
	finalJobPrewarmBuildTimeout = 10 * time.Minute
	// finalJobPrewarmMaxPoolAssets bounds the speculative stock selection. The
	// final builder may need fewer or more clips; the normal PREPARE download
	// covers anything this set misses.
	finalJobPrewarmMaxPoolAssets = 200
	// finalJobPrewarmDefaultMaxBytes is the stock-pool byte budget. Mandatory
	// intro/outro and explicit stock bindings are always offered.
	finalJobPrewarmDefaultMaxBytes int64 = 2 << 30
)

// finalJobAssetPrewarmEnabled is the deployment gate. It defaults ON because
// the endpoint is cache-only and additive; an operator can disable speculative
// downloads with VELOX_ASSET_PREWARM=off.
func finalJobAssetPrewarmEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(knobs.String("VELOX_ASSET_PREWARM"))) {
	case "off", "false", "0", "disabled":
		return false
	default:
		return true
	}
}

func finalJobPrewarmMaxBytes() int64 {
	raw := strings.TrimSpace(knobs.String("VELOX_ASSET_PREWARM_MAX_BYTES"))
	if raw == "" {
		return finalJobPrewarmDefaultMaxBytes
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return finalJobPrewarmDefaultMaxBytes
	}
	return value
}

// WarmFinalJobAssets starts the t=0 prewarm. The runner calls it after a
// successful MEDIA_PREFLIGHT; it returns immediately and does all I/O on a
// detached goroutine, so generation never waits for a speculative download.
func (a *RemoteFinalJobAdapter) WarmFinalJobAssets(ctx context.Context, runID string, req scriptgen.GenerateRequest) {
	if a == nil || a.client == nil || !req.FinalJob || !finalJobAssetPrewarmEnabled() {
		return
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return
	}
	workerID, err := finalJobWorkerPin()
	if err != nil {
		log.Printf("asset prewarm skipped run_id=%s: %v", runID, err)
		return
	}
	if workerID == "" {
		// The canonical endpoint requires one explicit worker. Without a pin
		// there is no reliable recipient: the Master may place the later job
		// anywhere, and warming the wrong host would waste the download budget.
		log.Printf("asset prewarm skipped run_id=%s: VELOX_FINAL_JOB_WORKER_ID is unset", runID)
		return
	}
	batcher := a.prewarmBatcher(runID, workerID)
	go func() {
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalJobPrewarmBuildTimeout)
		defer cancel()
		a.beginHandoffCache(runID)
		items := a.buildFinalJobPrewarmItems(buildCtx, req)
		if len(items) == 0 {
			log.Printf("asset prewarm has no eligible sources run_id=%s worker=%s", runID, workerID)
			return
		}
		log.Printf("asset prewarm starting run_id=%s worker=%s assets=%d", runID, workerID, len(items))
		for _, item := range items {
			batcher.offer(buildCtx, item)
		}
		// The initial set must not wait for the 200 ms coalescing window: it is
		// the work that should overlap the LLM/TTS phases.
		batcher.flush(buildCtx)
	}()
}

// PrewarmOverlayArtifact streams one certified overlay MP4 into the same run
// batcher. It is called only after the canonical publisher has made the
// artifact durable, so the Master never receives a locator that does not
// resolve. The call itself is non-blocking.
func (a *RemoteFinalJobAdapter) PrewarmOverlayArtifact(ctx context.Context, runID string, artifact scriptgen.RenderArtifact) {
	if a == nil || a.client == nil || !finalJobAssetPrewarmEnabled() {
		return
	}
	source := strings.TrimSpace(artifact.URL)
	sha := strings.ToLower(strings.TrimSpace(artifact.SHA256))
	if sha == "" || artifact.SizeBytes <= 0 || !strings.HasPrefix(strings.ToLower(source), "https://") {
		return
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		runID = "overlay"
	}
	workerID, err := finalJobWorkerPin()
	if err != nil || workerID == "" {
		return
	}
	a.prewarmBatcher(runID, workerID).offer(ctx, remotejob.AssetPrewarmItem{
		SHA256: sha, SourceURI: source, SizeBytes: artifact.SizeBytes,
		Kind: "video", MIMEType: firstPrewarmValue(artifact.MimeType, "video/mp4"),
	})
}

func (a *RemoteFinalJobAdapter) prewarmBatcher(runID, workerID string) *finalJobPrewarmBatcher {
	a.prewarmMu.Lock()
	defer a.prewarmMu.Unlock()
	if a.prewarmRuns == nil {
		a.prewarmRuns = make(map[string]*finalJobPrewarmBatcher)
	}
	now := time.Now()
	for id, existing := range a.prewarmRuns {
		if now.Sub(existing.idleSince()) > finalJobPrewarmRunTTL {
			delete(a.prewarmRuns, id)
		}
	}
	if existing := a.prewarmRuns[runID]; existing != nil && existing.workerID == workerID {
		existing.touch()
		return existing
	}
	batcher := newFinalJobPrewarmBatcher(a.client, runID, workerID, finalJobPrewarmMaxBytes(), a.refreshFinalJobPrewarmItems)
	a.prewarmRuns[runID] = batcher
	return batcher
}

// buildFinalJobPrewarmItems projects only sources the remote worker will
// consume. Overlay images and backgrounds are rendered locally by Chronon, so
// they are deliberately absent: prewarming them would transfer bytes the
// worker never opens. BGM/SFX are already mixed into final_audio locally.
func (a *RemoteFinalJobAdapter) buildFinalJobPrewarmItems(ctx context.Context, req scriptgen.GenerateRequest) []remotejob.AssetPrewarmItem {
	items := make([]remotejob.AssetPrewarmItem, 0, 24)
	seen := make(map[string]bool, 24)
	add := func(item remotejob.AssetPrewarmItem) {
		item.SHA256 = strings.ToLower(strings.TrimSpace(item.SHA256))
		if len(item.SHA256) != 64 || item.SizeBytes <= 0 {
			return
		}
		if seen[item.SHA256] {
			return
		}
		seen[item.SHA256] = true
		items = append(items, item)
	}

	// 1. Fixed sections are published now through the SAME resolver the final
	// handoff uses, so PREPARE later finds the same ObjectStore identity.
	for _, section := range []*scriptpkg.FixedSection{req.Intro, req.Outro} {
		if section == nil {
			continue
		}
		for _, clipID := range section.ClipIDs {
			clipID = strings.TrimSpace(clipID)
			if clipID == "" {
				continue
			}
			asset, err := a.ResolveFinalJobAsset(ctx, clipID)
			if err != nil {
				log.Printf("asset prewarm fixed clip=%s skipped: %v", clipID, err)
				continue
			}
			source := firstPrewarmValue(asset.SourceURI, asset.URL)
			if !strings.HasPrefix(strings.ToLower(source), "https://") {
				continue
			}
			add(remotejob.AssetPrewarmItem{
				SHA256: asset.SHA256, SourceURI: source, SizeBytes: asset.SizeBytes,
				Kind: "video", MIMEType: "video/mp4", CertifyVideo: true,
			})
		}
	}

	// 2. Explicit stock bindings are metadata-only in the final handoff. The
	// canonical builder treats AssetID as the Drive identity when no link is
	// present; mirror that rule instead of inventing a second mapping.
	for _, binding := range req.StockBindings {
		if binding.IsPool() {
			continue
		}
		driveID := ""
		if link := strings.TrimSpace(binding.DriveLink); link != "" {
			if id, err := urlutil.FileIDFromDriveLink(link); err == nil {
				driveID = strings.TrimSpace(id)
			}
		}
		if driveID == "" {
			driveID = strings.TrimSpace(binding.AssetID)
		}
		if driveID == "" {
			continue
		}
		asset, err := a.ResolveFinalJobStockAsset(ctx, driveID)
		if err != nil {
			log.Printf("asset prewarm stock binding=%s skipped: %v", driveID, err)
			continue
		}
		// One locator only. The Drive id is the stronger identity and the
		// worker resolves it directly; the public source_uri is redundant.
		add(remotejob.AssetPrewarmItem{
			SHA256: asset.SHA256, DriveFileID: firstPrewarmValue(asset.DriveFileID, driveID),
			SizeBytes: asset.SizeBytes, Kind: "video", MIMEType: "video/mp4", CertifyVideo: true,
		})
	}

	// 3. The shared stock pool is expanded from the same folder listing the
	// final builder uses. Metadata comes from one batched indexed lookup, not
	// one query per file. Pool items are cache-only: certifying hundreds of
	// speculative candidates would spend more worker time than it saves; the
	// final job certifies the clips it actually places.
	folderID, err := scriptgen.FinalJobStockPoolFolder(req)
	if err != nil || strings.TrimSpace(folderID) == "" || a.stock == nil || a.media == nil {
		return items
	}
	files, err := a.ListFinalJobStockFolder(ctx, folderID)
	if err != nil {
		log.Printf("asset prewarm stock pool folder=%s listing failed: %v", folderID, err)
		return items
	}
	if len(files) > finalJobPrewarmMaxPoolAssets {
		log.Printf("asset prewarm stock pool folder=%s truncating %d files to %d", folderID, len(files), finalJobPrewarmMaxPoolAssets)
		files = files[:finalJobPrewarmMaxPoolAssets]
	}
	ids := make([]string, 0, len(files))
	for _, file := range files {
		if id := strings.TrimSpace(file.ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return items
	}
	saved, err := a.media.ResolveByDriveFileIDs(ctx, ids)
	if err != nil {
		log.Printf("asset prewarm stock pool folder=%s metadata lookup failed: %v", folderID, err)
		return items
	}
	type stockFact struct {
		sha  string
		size int64
	}
	byDrive := make(map[string]stockFact, len(saved))
	for _, candidate := range saved {
		if candidate == nil {
			continue
		}
		driveID := strings.TrimSpace(candidate.DriveFileID())
		sha := strings.ToLower(strings.TrimSpace(candidate.ContentHash()))
		if driveID == "" || len(sha) != 64 || candidate.SizeBytes() <= 0 {
			continue
		}
		byDrive[driveID] = stockFact{sha: sha, size: candidate.SizeBytes()}
	}
	maxBytes := finalJobPrewarmMaxBytes()
	var poolBytes int64
	for _, file := range files {
		fact, ok := byDrive[strings.TrimSpace(file.ID)]
		if !ok {
			continue
		}
		if maxBytes > 0 && poolBytes+fact.size > maxBytes {
			log.Printf("asset prewarm stock pool folder=%s stopped at byte budget %d", folderID, maxBytes)
			break
		}
		before := len(items)
		add(remotejob.AssetPrewarmItem{
			SHA256: fact.sha, DriveFileID: file.ID, SizeBytes: fact.size,
			Kind: "video", MIMEType: "video/mp4",
		})
		if len(items) > before {
			poolBytes += fact.size
		}
	}
	return items
}

// refreshFinalJobPrewarmItems is the 409 recovery path. The Master rejects a
// prewarm when the Drive bytes no longer match the submitted identity; the only
// valid response is to re-read the source identity and resend the new
// SHA-256/size. The returned map is keyed by the identity that was rejected and
// contains only items whose content identity actually changed. A source
// addressed only by HTTPS URI cannot be re-derived without downloading it, so
// it is never replayed.
func (a *RemoteFinalJobAdapter) refreshFinalJobPrewarmItems(ctx context.Context, sent []remotejob.AssetPrewarmItem) map[string]remotejob.AssetPrewarmItem {
	if a == nil || a.media == nil || len(sent) == 0 {
		return nil
	}
	ids := make([]string, 0, len(sent))
	for _, item := range sent {
		if id := strings.TrimSpace(item.DriveFileID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	saved, err := a.media.ResolveByDriveFileIDs(ctx, ids)
	if err != nil {
		log.Printf("asset prewarm conflict refresh failed: %v", err)
		return nil
	}
	type identity struct {
		sha  string
		size int64
	}
	byDrive := make(map[string]identity, len(saved))
	for _, candidate := range saved {
		if candidate == nil {
			continue
		}
		driveID := strings.TrimSpace(candidate.DriveFileID())
		sha := strings.ToLower(strings.TrimSpace(candidate.ContentHash()))
		if driveID == "" || len(sha) != 64 || candidate.SizeBytes() <= 0 {
			continue
		}
		byDrive[driveID] = identity{sha: sha, size: candidate.SizeBytes()}
	}
	refreshed := make(map[string]remotejob.AssetPrewarmItem, len(sent))
	for _, item := range sent {
		driveID := strings.TrimSpace(item.DriveFileID)
		if driveID == "" {
			continue
		}
		fresh, ok := byDrive[driveID]
		if !ok {
			continue
		}
		staleSHA := strings.ToLower(strings.TrimSpace(item.SHA256))
		if fresh.sha == staleSHA && fresh.size == item.SizeBytes {
			continue
		}
		item.SHA256 = fresh.sha
		item.SizeBytes = fresh.size
		item.DriveFileID = driveID
		item.SourceURI = ""
		refreshed[staleSHA] = item
	}
	return refreshed
}

func firstPrewarmValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
