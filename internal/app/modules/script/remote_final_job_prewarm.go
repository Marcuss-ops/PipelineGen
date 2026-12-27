package script

// remote_final_job_prewarm.go connects the Producer 77 to the Master's
// canonical cache-only prewarm (asset.prewarm.v1). It is NOT a handoff: no
// render plan, audio or overlay is required. It sends only immutable sources
// whose SHA-256 and size are already known, so the pinned worker can verify
// and cache them while the LLM writes the script. PREPARE remains the source
// of truth; every failure here is best-effort.

import (
	"context"
	concurrent "github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/app/knobs"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/stockpool"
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
	// finalJobPrewarmStockChunkMS mirrors finaljob.finalJobPoolChunkMS: the
	// builder spends at most one 4.8s stock window per chunk, so this is the
	// unit that converts the target duration into a plausible clip count.
	finalJobPrewarmStockChunkMS int64 = 4800
	// finalJobPrewarmMinPoolAssets keeps a short video from warming too few
	// clips to cover its opening scenes.
	finalJobPrewarmMinPoolAssets = 8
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

// finalJobPrewarmPoolNeeded reports whether speculative stock-pool expansion
// can ever be consumed by the final builder. clip_only requests place explicit
// clips only (appendExpandedStockPoolScene is unreachable), so warming the
// pool there is 100% waste.
func finalJobPrewarmPoolNeeded(req scriptgen.GenerateRequest) bool {
	return req.MediaMode != scriptpkg.MediaModeClipOnly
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
	concurrent.SafeGo("internal/app/modules/script/remote_final_job_prewarm.go:100", func() {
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
	})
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
			driveID := strings.TrimSpace(asset.DriveFileID)
			if driveID == "" && !strings.HasPrefix(strings.ToLower(source), "https://") {
				continue
			}
			item := remotejob.AssetPrewarmItem{
				SHA256: asset.SHA256, SizeBytes: asset.SizeBytes,
				Kind: "video", MIMEType: "video/mp4", CertifyVideo: true,
			}
			if driveID != "" {
				item.DriveFileID = driveID
			} else {
				item.SourceURI = source
			}
			add(item)
		}
	}

	// 1b. TP-13: explicit media-plan clips are the exact sources the final
	// timeline will copy (intro, post-segments, locked assignments and
	// required sources). They used to be missed by the prewarm, which warmed a
	// speculative pool instead; every plan clip is offered here by identity.
	if a.media != nil {
		for _, clipID := range collectMediaPlanClipIDs(req) {
			asset, err := a.ResolveFinalJobAsset(ctx, clipID)
			if err != nil {
				log.Printf("asset prewarm media-plan clip=%s skipped: %v", clipID, err)
				continue
			}
			source := firstPrewarmValue(asset.SourceURI, asset.URL)
			driveID := strings.TrimSpace(asset.DriveFileID)
			if !strings.HasPrefix(strings.ToLower(source), "https://") && driveID == "" {
				// No locator the Master can fetch: a Drive-only catalog asset used
				// to be skipped here, so clip-only plans offered NOTHING useful and
				// the worker downloaded the same bytes again in PREPARE (v21: 21/21
				// speculative pool assets wasted = 262 MB, 46 real clips warm = 0).
				continue
			}
			item := remotejob.AssetPrewarmItem{
				SHA256: asset.SHA256, SizeBytes: asset.SizeBytes,
				Kind: "video", MIMEType: "video/mp4", CertifyVideo: true,
			}
			// The Drive id is the stronger locator: when the catalog carries one,
			// send it instead of the redundant public source_uri (the Master
			// rejects some source_uri values with HTTP 400 source_uri_rejected).
			if driveID != "" {
				item.DriveFileID = driveID
			} else {
				item.SourceURI = source
			}
			add(item)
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
	if !finalJobPrewarmPoolNeeded(req) {
		// A clip_only plan binds every visual to an explicit clip; the final
		// builder never expands the stock pool there. Offering speculative pool
		// clips was pure transfer waste (v21: prewarm_offered 21 = wasted 21,
		// 262 MB). Explicit plan clips were already offered in step 1b.
		return items
	}
	folderID, err := scriptgen.FinalJobStockPoolFolder(req)
	if err != nil || strings.TrimSpace(folderID) == "" || a.stock == nil || a.media == nil {
		return items
	}
	files, err := a.ListFinalJobStockFolder(ctx, folderID)
	if err != nil {
		log.Printf("asset prewarm stock pool folder=%s listing failed: %v", folderID, err)
		return items
	}
	// The pool can hold hundreds of clips, but one job consumes at most one
	// 4.8s window per chunk. Select the same scene offsets the final builder
	// uses and bound the set to the target duration BEFORE resolving metadata:
	// warming 200 clips for a 3-minute video writes ~2 GiB the worker never
	// opens. The builder's start is (scene.Index*7)%len(files); selecting the
	// first N files of the listing (the old behaviour) could miss every offset
	// beyond N entirely.
	wanted := estimatedStockPoolClipsNeeded(req)
	files = selectPrewarmPoolFiles(files, wanted, estimatedStockPoolScenes(req))
	if len(files) == 0 {
		return items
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
	// ONE batch resolution seeds both the prewarm items and the handoff cache.
	// The handoff later finds these exact (sha256, size) values in memory, so
	// the speculative download and the FINALIZE payload cannot disagree and the
	// handoff pays zero additional catalog reads for this pool.
	if err := a.WarmStockDriveReferencesBatch(ctx, ids); err != nil {
		log.Printf("asset prewarm stock pool folder=%s metadata lookup failed: %v", folderID, err)
		return items
	}
	maxBytes := finalJobPrewarmMaxBytes()
	var poolBytes int64
	for _, file := range files {
		id := strings.TrimSpace(file.ID)
		ref, ok := a.cachedStockReference(id)
		if !ok {
			log.Printf("asset prewarm skipped unindexed or ambiguous drive_id=%s", id)
			continue
		}
		sha, _ := ref["sha256"].(string)
		size, _ := ref["size_bytes"].(int64)
		if len(strings.TrimSpace(sha)) != 64 || size <= 0 {
			continue
		}
		if maxBytes > 0 && poolBytes+size > maxBytes {
			log.Printf("asset prewarm stock pool folder=%s stopped at byte budget %d", folderID, maxBytes)
			break
		}
		before := len(items)
		add(remotejob.AssetPrewarmItem{
			SHA256: sha, DriveFileID: id, SizeBytes: size,
			Kind: "video", MIMEType: "video/mp4",
		})
		if len(items) > before {
			poolBytes += size
		}
	}
	return items
}

// estimatedStockPoolClipsNeeded converts the request's target duration into a
// plausible number of stock chunks. A 3-minute video needs ~38 chunks, so it
// warms ~48 clips (with a 25% margin) instead of the 200-file hard cap. The
// normal PREPARE download covers any miss: the prewarm is only an accelerator.
func estimatedStockPoolClipsNeeded(req scriptgen.GenerateRequest) int {
	durationMS := req.ScriptParams.MaxDurationMS
	if durationMS <= 0 {
		durationMS = req.ScriptParams.MinDurationMS
	}
	if durationMS <= 0 {
		for _, segment := range req.ScriptParams.Segments {
			if segment.DurationMS > 0 {
				durationMS += segment.DurationMS
			}
		}
	}
	if durationMS <= 0 {
		words := req.ScriptParams.TargetWords
		if words <= 0 {
			words = 700
		}
		// 150 words per minute is the speech planning rate used elsewhere.
		durationMS = int64(words) * 400
	}
	clips := (durationMS + finalJobPrewarmStockChunkMS - 1) / finalJobPrewarmStockChunkMS
	clips += clips / 4
	if clips < finalJobPrewarmMinPoolAssets {
		clips = finalJobPrewarmMinPoolAssets
	}
	if clips > finalJobPrewarmMaxPoolAssets {
		clips = finalJobPrewarmMaxPoolAssets
	}
	return int(clips)
}

// estimatedStockPoolScenes returns the number of authored scene offsets the
// pool expansion can start from. One scene is the safe fallback when the
// request carries no segment contract.
func estimatedStockPoolScenes(req scriptgen.GenerateRequest) int {
	if n := len(req.ScriptParams.Segments); n > 0 {
		return n
	}
	return 1
}

// selectPrewarmPoolFiles mirrors appendExpandedStockPoolScene's deterministic
// order: scene s starts at (s*7)%len(files) and consumes consecutive files.
// The result is deduplicated by Drive id and bounded to wanted.
func selectPrewarmPoolFiles(files []scriptgen.FinalJobStockFile, wanted, scenes int) []scriptgen.FinalJobStockFile {
	if wanted <= 0 || scenes <= 0 || len(files) == 0 {
		return nil
	}
	if wanted > len(files) {
		wanted = len(files)
	}
	perScene := (wanted + scenes - 1) / scenes
	if perScene < 1 {
		perScene = 1
	}
	selected := make([]scriptgen.FinalJobStockFile, 0, wanted)
	seen := make(map[string]bool, wanted)
	appendFile := func(file scriptgen.FinalJobStockFile) bool {
		id := strings.TrimSpace(file.ID)
		if id == "" || seen[id] || len(selected) >= wanted {
			return false
		}
		seen[id] = true
		selected = append(selected, file)
		return true
	}
	for scene := 0; scene < scenes && len(selected) < wanted; scene++ {
		start := (scene * 7) % len(files)
		for offset := 0; offset < perScene && len(selected) < wanted; offset++ {
			appendFile(files[(start+offset)%len(files)])
		}
	}
	// A short folder can exhaust the per-scene windows before the budget; fill
	// the remainder in listing order so the byte budget stays predictable.
	for _, file := range files {
		if len(selected) >= wanted {
			break
		}
		appendFile(file)
	}
	return selected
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
	resolved := stockpool.SelectCanonicalByDriveID(saved)
	refreshed := make(map[string]remotejob.AssetPrewarmItem, len(sent))
	for _, item := range sent {
		driveID := strings.TrimSpace(item.DriveFileID)
		if driveID == "" {
			continue
		}
		resolution, ok := resolved[driveID]
		if !ok || resolution.Conflict || stockpool.Verdict(resolution.Asset) != "" {
			continue
		}
		freshSHA := strings.ToLower(strings.TrimSpace(resolution.Asset.ContentHash()))
		freshSize := resolution.Asset.SizeBytes()
		if len(freshSHA) != 64 || freshSize <= 0 {
			continue
		}
		staleSHA := strings.ToLower(strings.TrimSpace(item.SHA256))
		if freshSHA == staleSHA && freshSize == item.SizeBytes {
			continue
		}
		item.SHA256 = freshSHA
		item.SizeBytes = freshSize
		item.DriveFileID = driveID
		item.SourceURI = ""
		refreshed[staleSHA] = item
	}
	return refreshed
}

// attachPrewarmMetrics compares what this run offered to the worker with the
// runtime assets FINALIZE actually names. used is an intersection by SHA;
// mismatch is the dangerous case: the same Drive id was warmed with a different
// content identity than the plan selected, so the worker will re-download it.
func (a *RemoteFinalJobAdapter) attachPrewarmMetrics(runID string, runtimeAssets []kerneljob.RuntimeAssetV1, timing *scriptgen.RemoteFinalJobTiming) {
	if a == nil || timing == nil {
		return
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return
	}
	a.prewarmMu.Lock()
	batcher := a.prewarmRuns[runID]
	a.prewarmMu.Unlock()
	if batcher == nil {
		return
	}
	offered, offeredBytes, shas, drives := batcher.offeredSnapshot()
	if offered == 0 {
		return
	}
	var used int64
	var usedBytes int64
	var mismatches int64
	for _, asset := range runtimeAssets {
		sha := strings.ToLower(strings.TrimSpace(asset.SHA256))
		if size, ok := shas[sha]; ok {
			used++
			usedBytes += size
		}
		drive := strings.TrimSpace(asset.DriveFileID)
		if drive == "" || sha == "" {
			continue
		}
		if offeredSHA, ok := drives[drive]; ok && offeredSHA != sha {
			mismatches++
		}
	}
	timing.PrewarmOfferedAssets = int64(offered)
	timing.PrewarmOfferedBytes = offeredBytes
	timing.PrewarmUsedAssets = used
	timing.PrewarmWastedAssets = int64(offered) - used
	timing.PrewarmWastedBytes = offeredBytes - usedBytes
	timing.PrewarmSHAMismatchCount = mismatches
}

func firstPrewarmValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// clearPrewarmPolicySuppressions re-opens batchers whose only failure was a
// missing Master source policy. It is called after a positive capability
// probe, so a still-broken Master keeps the fail-closed suppression.
func (a *RemoteFinalJobAdapter) clearPrewarmPolicySuppressions() {
	if a == nil {
		return
	}
	a.prewarmMu.Lock()
	batchers := make([]*finalJobPrewarmBatcher, 0, len(a.prewarmRuns))
	for _, batcher := range a.prewarmRuns {
		batchers = append(batchers, batcher)
	}
	a.prewarmMu.Unlock()
	for _, batcher := range batchers {
		batchers := batcher
		batchers.ClearPolicySuppression()
	}
}
