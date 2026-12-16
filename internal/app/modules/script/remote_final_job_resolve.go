package script

import (
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"

	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/stockpool"
)

// Runtime-asset resolution for the remote final job: the identity cache that
// keeps a handoff from re-resolving one source per fragment. Stock resolution
// is metadata-only; the Master owns the bytes.

// resolverClock accumulates the runtime-asset resolution time of one handoff.
// It answers the only question the receipt could not: how much of handoff_ms is
// spent finding and publishing sources rather than encoding fragments.
func (a *RemoteFinalJobAdapter) resolverClock() func() {
	started := time.Now()
	return func() {
		if a != nil {
			a.resolverNS.Add(time.Since(started).Nanoseconds())
		}
	}
}

func (a *RemoteFinalJobAdapter) ResolveFinalJobAsset(ctx context.Context, id string) (scriptgen.FinalJobRuntimeAssetV1, error) {
	ref, err := a.resolveOnce("objectstore:"+strings.TrimSpace(id), func() (map[string]any, error) {
		defer a.resolverClock()()
		started := time.Now()
		ref, err := a.ResolveFinalJobObjectStoreAsset(ctx, id)
		log.Printf("final_job resolve kind=objectstore id=%s bytes=%v ms=%d err=%v",
			id, ref["size_bytes"], time.Since(started).Milliseconds(), err != nil)
		return ref, err
	})
	if err != nil {
		return scriptgen.FinalJobRuntimeAssetV1{}, err
	}
	return finaljob.RuntimeAssetFromMap(ref)
}

// resolveOnce answers a repeated resolution from the handoff's own cache. The
// cached reference is copied on the way out so a caller cannot mutate the entry
// (the payload builder stamps roles and durations onto the map it receives).
//
// Concurrent callers of the SAME identity share one resolution (single flight):
// two windows can ask for the same source, and without this the second call
// would publish the same bytes again. An error is never cached — a failed
// resolution must not poison the retry.
func (a *RemoteFinalJobAdapter) resolveOnce(key string, build func() (map[string]any, error)) (map[string]any, error) {
	if a == nil {
		return nil, fmt.Errorf("final-job adapter is not configured")
	}
	a.resolvedMu.Lock()
	if cached, ok := a.resolved[key]; ok {
		a.hits++
		a.resolvedMu.Unlock()
		return copyFinalJobRef(cached), nil
	}
	a.resolvedMu.Unlock()

	a.inflightMu.Lock()
	if call, ok := a.inflight[key]; ok {
		a.inflightMu.Unlock()
		<-call.done
		if call.err != nil {
			return nil, call.err
		}
		a.resolvedMu.Lock()
		a.hits++
		a.resolvedMu.Unlock()
		return copyFinalJobRef(call.ref), nil
	}
	if a.inflight == nil {
		a.inflight = make(map[string]*finalJobResolveCall, 16)
	}
	call := &finalJobResolveCall{done: make(chan struct{})}
	a.inflight[key] = call
	a.inflightMu.Unlock()

	func() {
		defer close(call.done)
		defer func() {
			a.inflightMu.Lock()
			delete(a.inflight, key)
			a.inflightMu.Unlock()
		}()
		call.ref, call.err = build()
		if call.err != nil {
			return
		}
		a.resolvedMu.Lock()
		if a.resolved == nil {
			a.resolved = make(map[string]map[string]any, 16)
		}
		a.resolved[key] = copyFinalJobRef(call.ref)
		a.resolvedMu.Unlock()
	}()
	if call.err != nil {
		return nil, call.err
	}
	return copyFinalJobRef(call.ref), nil
}

// beginHandoffCache scopes the per-handoff resolution cache to ONE run without
// throwing away what an earlier attempt of the SAME run already resolved.
// WarmStockDriveReferencesBatch resolves a whole stock selection in ONE
// indexed batch and seeds the handoff cache with the exact reference FINALIZE
// will publish. The prewarm calls it at t=0, so the later handoff answers each
// prewarmed Drive id from memory (zero additional ResolveByDriveFileID calls)
// and cannot disagree with the bytes the worker cached.
//
// Best-effort by contract: a missing, ambiguous or incomplete row is skipped
// with a log line; only a failed batch read is returned to the caller. The
// normal per-asset resolution remains the fallback for anything not seeded.
func (a *RemoteFinalJobAdapter) WarmStockDriveReferencesBatch(ctx context.Context, ids []string) error {
	if a == nil || a.media == nil || a.stock == nil || len(ids) == 0 {
		return nil
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}
	saved, err := a.media.ResolveByDriveFileIDs(ctx, unique)
	if err != nil {
		return fmt.Errorf("batch resolve stock Drive ids: %w", err)
	}
	resolved := stockpool.SelectCanonicalByDriveID(saved)
	for _, id := range unique {
		resolution, ok := resolved[id]
		if !ok || resolution.Conflict || resolution.Asset == nil {
			log.Printf("stock snapshot skipped drive_id=%s: unindexed or ambiguous", id)
			continue
		}
		savedAsset := resolution.Asset
		if reason := stockpool.Verdict(savedAsset); reason != "" {
			log.Printf("stock snapshot skipped drive_id=%s: %s", id, reason)
			continue
		}
		size, sizeErr := resolveStockSize(ctx, savedAsset,
			func(ctx context.Context) (int64, error) {
				return a.media.DriveLocationSize(ctx, savedAsset.ID, id, savedAsset.BinarySHA256())
			},
			driveSizeReader(a.stock, id),
		)
		if sizeErr != nil {
			log.Printf("stock snapshot size failed drive_id=%s: %v", id, sizeErr)
			continue
		}
		if size.Source == stockSizeFromCatalog {
			a.stockSizeCatalog.Add(1)
		} else {
			a.stockSizeFallback.Add(1)
		}
		if size.DriveCalled {
			a.stockSizeDriveCalls.Add(1)
		}
		if size.Size <= 0 {
			log.Printf("stock snapshot skipped drive_id=%s: no size", id)
			continue
		}
		a.rememberStockReference(id, savedAsset, size.Size)
	}
	a.resolvedMu.Lock()
	runID := a.resolvedRunID
	a.resolvedMu.Unlock()
	a.persistStockSnapshot(runID)
	return nil
}

// rememberStockReference seeds the per-run handoff cache with the same map the
// per-asset resolver would build, so a later call is an identity-stable cache
// hit rather than a second catalog read.
func (a *RemoteFinalJobAdapter) rememberStockReference(id string, saved *asset.Asset, size int64) {
	if a == nil || saved == nil {
		return
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	ref := finalJobStockDriveReference(id, saved, size)
	a.resolvedMu.Lock()
	defer a.resolvedMu.Unlock()
	if a.resolved == nil {
		a.resolved = make(map[string]map[string]any, 16)
	}
	a.resolved["drive:"+id] = copyFinalJobRef(ref)
}

// cachedStockReference returns a copy of one seeded stock reference.
func (a *RemoteFinalJobAdapter) cachedStockReference(id string) (map[string]any, bool) {
	if a == nil {
		return nil, false
	}
	a.resolvedMu.Lock()
	defer a.resolvedMu.Unlock()
	ref, ok := a.resolved["drive:"+strings.TrimSpace(id)]
	if !ok {
		return nil, false
	}
	return copyFinalJobRef(ref), true
}

func (a *RemoteFinalJobAdapter) beginHandoffCache(runID string) {
	if a == nil {
		return
	}
	runID = strings.TrimSpace(runID)
	a.resolvedMu.Lock()
	if a.resolvedRunID == runID && a.resolved != nil {
		a.resolvedMu.Unlock()
		return
	}
	a.resolvedRunID = runID
	a.resolved = nil
	a.hits = 0
	a.resolvedMu.Unlock()
	// A previous process may already have resolved this run's stock. Restore
	// the snapshot instead of paying one catalog read per source again; a miss
	// is harmless and the per-asset resolver remains authoritative.
	a.loadStockSnapshot(runID)
}

func copyFinalJobRef(ref map[string]any) map[string]any {
	if ref == nil {
		return nil
	}
	out := make(map[string]any, len(ref))
	for key, value := range ref {
		out[key] = value
	}
	return out
}

// ResolveFinalJobStockAsset returns a metadata-only Drive reference. That exact
// reference becomes the FINALIZE stock entry, and the remote Master downloads
// and processes it. The Producer never fetches the stock bytes or turns them
// into a local fragment.
func (a *RemoteFinalJobAdapter) ResolveFinalJobStockAsset(ctx context.Context, id string) (scriptgen.FinalJobRuntimeAssetV1, error) {
	ref, err := a.resolveOnce("drive:"+strings.TrimSpace(id), func() (map[string]any, error) {
		return a.stockDriveReference(ctx, id)
	})
	if err != nil {
		return scriptgen.FinalJobRuntimeAssetV1{}, err
	}
	return finaljob.RuntimeAssetFromMap(ref)
}

func (a *RemoteFinalJobAdapter) stockDriveReference(ctx context.Context, id string) (map[string]any, error) {
	defer a.resolverClock()()
	if a == nil || a.stock == nil || a.media == nil {
		return nil, fmt.Errorf("final-job stock metadata readers are not configured")
	}
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, "/\\\x00\r\n") {
		return nil, fmt.Errorf("final-job stock Drive id is invalid")
	}
	assets, err := a.media.ResolveByDriveFileID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read saved stock metadata for Drive file %q: %w", id, err)
	}
	// One fail-closed rule: the canonical row wins, an ambiguous non-canonical
	// catalog is an error, never the first row SQL happened to return.
	saved, err := stockpool.SelectCanonical(id, assets)
	if err != nil {
		return nil, fmt.Errorf("resolve stock Drive file %q: %w", id, err)
	}
	if saved == nil {
		if byID, idErr := a.media.ResolveByMediaAssetID(ctx, id); idErr == nil && byID != nil && strings.TrimSpace(byID.DriveFileID()) != "" {
			saved = byID
			id = strings.TrimSpace(byID.DriveFileID())
		}
	}
	if saved == nil {
		return nil, fmt.Errorf("stock Drive file %q has no saved media registry entry; run the stockpipeline first", id)
	}
	if saved.Duration <= 0 || len(saved.ContentHash()) != 64 {
		return nil, fmt.Errorf("stock Drive file %q lacks saved duration or SHA-256 metadata", id)
	}
	// Runtime selection must obey the same assembly-ready verdict as preflight
	// and the warm batch: a mixed pool can contain indexed-but-non-ready rows,
	// and the Master must never receive one of them in the FINALIZE list.
	if reason := stockpool.Verdict(saved); reason != "" {
		return nil, fmt.Errorf("stock Drive file %q is not assembly-ready: %s", id, reason)
	}
	// Catalogue first (ticket belen-stefano-postmortem/12): ingest writes size
	// and SHA together, so asking Drive for every asset added 113 serial
	// round-trips (~40 s) without answering a question the catalogue cannot.
	// asset_locations is the local second opinion; Drive is the last resort and
	// is counted so a regression is visible in handoff_metrics.
	resolution, err := resolveStockSize(ctx, saved,
		func(ctx context.Context) (int64, error) {
			return a.media.DriveLocationSize(ctx, saved.ID, id, saved.BinarySHA256())
		},
		driveSizeReader(a.stock, id),
	)
	if err != nil {
		return nil, fmt.Errorf("resolve stock Drive size %q: %w", id, err)
	}
	if resolution.Source == stockSizeFromCatalog {
		a.stockSizeCatalog.Add(1)
	} else {
		a.stockSizeFallback.Add(1)
	}
	if resolution.DriveCalled {
		a.stockSizeDriveCalls.Add(1)
	}
	return finalJobStockDriveReference(id, saved, resolution.Size), nil
}

// finalJobStockDriveReference is the metadata-only contract for a Drive stock
// source: the Master can fetch source_uri directly, while asset_id is the bare
// content SHA so the source identity is stable. This exact reference is sent in
// the FINALIZE asset list; no Producer-owned stock fragment exists.
func finalJobStockDriveReference(id string, saved *asset.Asset, size int64) map[string]any {
	sha := strings.ToLower(saved.ContentHash())
	return map[string]any{
		"asset_id": sha, "drive_file_id": id,
		"url":        "velox-drive://" + id,
		"source_uri": driveStockDownloadURL(id),
		"sha256":     sha, "kind": "video", "mime": "video/mp4",
		"size_bytes": size, "duration_ms": saved.Duration.Milliseconds(),
		"duration_us": saved.Duration.Microseconds(),
	}
}

// driveStockDownloadURL is the public HTTPS fetch of the exact Drive bytes.
// The remote Master uses it to download and process the stock window itself.
func driveStockDownloadURL(id string) string {
	return "https://drive.usercontent.google.com/download?id=" + id + "&export=download&confirm=t"
}

// FinalJobPublishedFileSize is retained for the capability port's legacy
// shape, but direct HTTPS delivery never resolves sizes through Drive.
func (a *RemoteFinalJobAdapter) FinalJobPublishedFileSize(context.Context, string) (int64, error) {
	return 0, fmt.Errorf("drive file metadata is disabled for final-job delivery; use Objectstore HTTPS references")
}

// driveStockFolderRecursiveLister is the recursive half of the Drive reader.
// A stock library is organised in one folder per source video, so a top-level
// listing of `Stock/<topic>/<library>` returns no clips at all and the Producer
// would expand nothing (2026-12-06, Albano/Romina: 11 subfolders, 0 files at the
// root). The pool gate already validates the recursive set (ticket 03), so the
// expansion must read the same set or it would pick from a subset the Master
// never sees.
type driveStockFolderRecursiveLister interface {
	ListFilesRecursive(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)
}

func (a *RemoteFinalJobAdapter) ListFinalJobStockFolder(ctx context.Context, folderID string) ([]scriptgen.FinalJobStockFile, error) {
	defer a.resolverClock()()
	if a == nil || a.stock == nil {
		return nil, fmt.Errorf("remote final-job stock Drive reader is not configured")
	}
	listed, err := a.listStockFolderFiles(ctx, folderID)
	if err != nil {
		return nil, err
	}
	files := make([]scriptgen.FinalJobStockFile, 0, len(listed))
	for _, f := range listed {
		if strings.HasPrefix(strings.ToLower(f.MimeType), "video/") || strings.HasSuffix(strings.ToLower(f.Name), ".mp4") {
			files = append(files, scriptgen.FinalJobStockFile{ID: f.ID, Name: f.Name})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

// listStockFolderFiles prefers the recursive listing so a library organised in
// per-source subfolders is expanded completely; readers without it keep the
// historical single-level behaviour.
func (a *RemoteFinalJobAdapter) listStockFolderFiles(ctx context.Context, folderID string) ([]drive.DriveFileInfo, error) {
	if recursive, ok := a.stock.(driveStockFolderRecursiveLister); ok {
		return recursive.ListFilesRecursive(ctx, folderID)
	}
	return a.stock.ListFiles(ctx, folderID)
}

var (
	_ scriptgen.FinalJobSubmitter = (*RemoteFinalJobAdapter)(nil)
	_ scriptgen.FinalJobAttacher  = (*RemoteFinalJobAdapter)(nil)
)
