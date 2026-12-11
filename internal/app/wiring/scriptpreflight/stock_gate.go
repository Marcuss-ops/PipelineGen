package scriptpreflight

// stock_gate.go adapts the media registry (the same rows the remote final-job
// handoff resolves in internal/app/modules/script/remote_final_job_resolve.go)
// and the Drive folder metadata to the two narrow ports POST
// /api/script/preflight consumes (CS27-06).
//
// Why an adapter instead of passing the searcher through: the script capability
// must not import the postgres media plane, and the gate must read the SAME
// registry the handoff reads. If the preflight resolved stock through a
// different projection, it could answer ok=true for a source the handoff then
// refuses — which is exactly the r14 failure this port exists to prevent.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/stockpool"
)

// StockRegistryReader is the narrow read surface of the media registry: the
// same two lookups the remote handoff performs.
type StockRegistryReader interface {
	ResolveByDriveFileID(ctx context.Context, fileID string) ([]*asset.Asset, error)
	ResolveByMediaAssetID(ctx context.Context, id string) (*asset.Asset, error)
}

// StockFolderNamer is the one Drive admin method the folder check needs.
type StockFolderNamer interface {
	GetFolderName(ctx context.Context, folderID string) (string, error)
}

// StockPoolFolderLister is the Drive read surface the pool check needs: the
// files actually present in the folder, so the gate can join them against the
// catalog instead of trusting the folder name.
type StockPoolFolderLister interface {
	ListFiles(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)
}

// stockPoolRecursiveLister is the subtree half of the Drive read surface. The
// remote Master can expand a pool into subfolders, so validating only the
// direct children left part of the selectable set unverified (ticket 03). The
// production Uploader implements it; a one-level-only lister still works, but
// only covers the root folder.
type stockPoolRecursiveLister interface {
	ListFilesRecursive(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)
}

// stockRegistryBatchReader is the optional batch half of the registry. The
// gate degrades to "not verified" when the reader cannot resolve a whole
// folder in batched indexed reads.
type stockRegistryBatchReader interface {
	ResolveByDriveFileIDs(ctx context.Context, fileIDs []string) ([]*asset.Asset, error)
}

type scriptStockPreflightGate struct {
	registry StockRegistryReader
	folders  StockFolderNamer
}

type scriptStockFoldersGate struct {
	folders  StockFolderNamer
	lister   StockPoolFolderLister
	registry StockRegistryReader
}

// NewScriptStockPreflightGate returns nil when the registry is unavailable, so
// the caller leaves the port unwired and the route reports unverified=true
// instead of pretending the stock inventory is clean.
func NewScriptStockPreflightGate(registry StockRegistryReader, folders StockFolderNamer) scriptapi.StockPreflightReader {
	if registry == nil {
		return nil
	}
	return scriptStockPreflightGate{registry: registry, folders: folders}
}

// NewScriptStockFoldersGate exposes only the Drive folder reader. It is a
// separate constructor so a deployment without a registry can still name a
// wrong folder, and so neither port is ever satisfied by a typed nil.
func NewScriptStockFoldersGate(folders StockFolderNamer, lister StockPoolFolderLister, registry StockRegistryReader) scriptapi.StockFolderPreflightReader {
	if folders == nil && lister == nil {
		return nil
	}
	return scriptStockFoldersGate{folders: folders, lister: lister, registry: registry}
}

func (g scriptStockPreflightGate) PreflightStockFacts(ctx context.Context, ref scriptapi.StockPreflightRef) (scriptapi.StockPreflightFact, bool, error) {
	saved, err := g.resolve(ctx, ref)
	if err != nil {
		return scriptapi.StockPreflightFact{}, false, err
	}
	if saved == nil {
		return scriptapi.StockPreflightFact{}, false, nil
	}
	assemblyReady, assemblyProblems := stockAssemblyReadiness(saved)
	return scriptapi.StockPreflightFact{
		DriveFileID:        saved.DriveFileID(),
		Name:               saved.Name,
		DurationUS:         saved.Duration.Microseconds(),
		SizeBytes:          saved.SizeBytes(),
		ContentSHA256Len:   len(strings.ToLower(saved.ContentHash())),
		ExtradataSHA256:    firstNonempty(saved.GetMetadataString("video_extradata_sha256"), saved.GetMetadataString("extradata_sha256")),
		VideoAssemblyReady: assemblyReady,
		VideoProblems:      assemblyProblems,
	}, true, nil
}

// stockAssemblyReadiness rebuilds the same facts the operator inventory uses.
// nil means "never measured" and stays a warning for the caller; a non-nil
// false is a measured deficiency and a hard refusal.
func stockAssemblyReadiness(saved *asset.Asset) (*bool, []string) {
	if saved == nil {
		return nil, nil
	}
	facts, ok := assemblyready.FromMetadata(saved.GetMetadataString)
	if !ok {
		return nil, nil
	}
	ready := facts.AssemblyReady()
	if ready {
		return &ready, nil
	}
	return &ready, facts.Deficiencies()
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// resolve reads the same row the handoff reads, by the ONE identity the payload
// declared. A registry row without a Drive identity is still a hit: the verdict
// reports the missing file id instead of pretending the source is absent.
func (g scriptStockPreflightGate) resolve(ctx context.Context, ref scriptapi.StockPreflightRef) (*asset.Asset, error) {
	id := strings.TrimSpace(ref.ID)
	if id == "" {
		return nil, nil
	}
	switch ref.Kind {
	case scriptapi.StockReferenceKindAsset:
		return g.registry.ResolveByMediaAssetID(ctx, id)
	case scriptapi.StockReferenceKindDriveFile:
		assets, err := g.registry.ResolveByDriveFileID(ctx, id)
		if err != nil {
			return nil, err
		}
		// The single-reference gate answers with the same fail-closed rule as
		// the pool, the prewarm and the handoff. Selecting the first row the
		// database returned let a stale duplicate pass preflight here and then
		// lose to the canonical row at FINALIZE.
		return stockpool.SelectCanonical(id, assets)
	default:
		return nil, nil
	}
}

// PreflightStockFolderName is best-effort by contract: a Drive that does not
// answer must degrade to "not verified" in the report, never to a false red.
func (g scriptStockFoldersGate) PreflightStockFolderName(ctx context.Context, folderID string) (string, bool, error) {
	if g.folders == nil {
		return "", false, nil
	}
	name, err := g.folders.GetFolderName(ctx, strings.TrimSpace(folderID))
	if err != nil {
		return "", false, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false, nil
	}
	return name, true, nil
}

// PreflightStockPool resolves the whole pool folder against the catalog before
// a job is submitted (tickets 50/54). The remote Master expands
// `stock_pool_slot` with `selection: shuffle` over the raw Drive folder, so any
// video file without a certified catalog row can be selected and make the
// final job fail in PUBLISHING_DOCUMENTS after ~85% of the render. The
// Producer cannot filter that shuffle (it does not own stock planning), so the
// only safe producer-side verdict is: every video file in the folder must be
// resolvable by the same registry the handoff reads. One unindexed file is a
// pool that can fail, and the preflight reports it as a problem before any
// spend.
//
// A missing Drive reader or a registry without the batch lookup degrades to
// found=false ("not verified"), never to a false red.
func (g scriptStockFoldersGate) PreflightStockPool(ctx context.Context, folderID string) (scriptapi.StockPoolPreflightFact, bool, error) {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" || g.lister == nil || g.registry == nil {
		return scriptapi.StockPoolPreflightFact{}, false, nil
	}
	batch, ok := g.registry.(stockRegistryBatchReader)
	if !ok {
		return scriptapi.StockPoolPreflightFact{}, false, nil
	}
	listed, err := g.listPoolFolder(ctx, folderID)
	if err != nil {
		return scriptapi.StockPoolPreflightFact{}, false, fmt.Errorf("list stock folder %q: %w", folderID, err)
	}
	video := make([]drive.DriveFileInfo, 0, len(listed))
	ids := make([]string, 0, len(listed))
	for _, file := range listed {
		if !stockPoolVideoFile(file) {
			continue
		}
		video = append(video, file)
		if id := strings.TrimSpace(file.ID); id != "" {
			ids = append(ids, id)
		}
	}
	fact := scriptapi.StockPoolPreflightFact{DriveFiles: len(video)}
	if len(video) == 0 {
		return fact, true, nil
	}
	assets, err := batch.ResolveByDriveFileIDs(ctx, ids)
	if err != nil {
		return scriptapi.StockPoolPreflightFact{}, false, fmt.Errorf("resolve stock pool %q: %w", folderID, err)
	}
	// One shared selector decides both the canonical row and the ambiguity
	// verdict. A conflict is reported as an actionable preflight problem: it
	// is never resolved by slice order.
	byDrive := stockpool.SelectCanonicalByDriveID(assets)
	for _, file := range video {
		name := strings.TrimSpace(file.Name)
		switch {
		case name == "":
			name = file.ID
		case file.ID != "":
			name = name + " (" + file.ID + ")"
		}
		resolution, indexed := byDrive[strings.TrimSpace(file.ID)]
		if !indexed || (resolution.Asset == nil && !resolution.Conflict) {
			fact.Unindexed = append(fact.Unindexed, name)
			continue
		}
		if resolution.Conflict {
			fact.NotAssemblyReady = append(fact.NotAssemblyReady, name+": identità Drive ambigua (righe non canoniche con sha256/size diversi); riconcilia le righe in media_assets")
			continue
		}
		reason := stockPoolAssetVerdict(resolution.Asset)
		if reason == "" {
			fact.Certified++
			continue
		}
		fact.NotAssemblyReady = append(fact.NotAssemblyReady, name+": "+reason)
	}
	sort.Strings(fact.Unindexed)
	sort.Strings(fact.NotAssemblyReady)
	return fact, true, nil
}

// preferStockPoolAsset delegates to the shared selector: the prewarm uses the
// same rule, so the preflight and the speculative download cannot choose two
// different rows for one Drive id.
func preferStockPoolAsset(candidate, prior *asset.Asset) bool {
	return stockpool.Prefer(candidate, prior)
}

// listPoolFolder prefers the recursive listing so the validated set matches
// what the Master can expand, including subfolders.
func (g scriptStockFoldersGate) listPoolFolder(ctx context.Context, folderID string) ([]drive.DriveFileInfo, error) {
	if recursive, ok := g.lister.(stockPoolRecursiveLister); ok {
		return recursive.ListFilesRecursive(ctx, folderID)
	}
	return g.lister.ListFiles(ctx, folderID)
}

// stockPoolVideoFile keeps the pool check on the files the Master can select:
// video MIME types and the container extensions the catalog ingests. Folders,
// documents and images are not stock candidates.
func stockPoolVideoFile(file drive.DriveFileInfo) bool {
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

// stockPoolAssetVerdict returns "" when the row can be packet-copied by the
// remote assembler, or the reason it cannot. One string per source of refusal:
// the operator sees it in the 422 and needs to know whether the file is
// unindexed, half-indexed or simply encoded in a different lane.
//
// Ticket 20 (2026-12-06): the remote worker refuses a source whose level,
// B-frame count or avcC differ from VELOX_ASSEMBLY_READY_V1
// (SOURCE_CERTIFICATION_INCOMPATIBLE) after voice, overlays and the render have
// been spent. The facts now come from the catalog: index-drive-clip measures
// them at write time, so the preflight can refuse the pool up front. A row
// without the measurement is UNKNOWN, which is not the same as canonical and is
// therefore refused — with a reason that tells the operator to re-index.
func stockPoolAssetVerdict(saved *asset.Asset) string {
	return stockpool.Verdict(saved)
}
