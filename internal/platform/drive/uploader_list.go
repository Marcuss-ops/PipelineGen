package drive

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/api/googleapi"
)

// DriveFileInfo holds summary info for a file in a Drive listing.
type DriveFileInfo struct {
	ID             string
	Name           string
	MimeType       string
	Size           int64
	MD5Checksum    string
	WebViewLink    string
	WebContentLink string
	Parents        []string
	// AppProperties carries the file's Drive appProperties when the listing
	// requested them (ListFilesWithAppProperties). It is the ownership evidence
	// the Stock destination reconciler needs: pipeline publications stamp
	// pipelinegen_idempotency_key (P0.6), operator uploads do not.
	AppProperties map[string]string
}

// ListFiles lists all non-trashed files in a Drive folder.
func (u *Uploader) ListFiles(ctx context.Context, parentID string) ([]DriveFileInfo, error) {
	return u.listAllFiles(ctx, parentID, false)
}

// ListFilesRecursive lists every non-trashed file below a folder, including
// the contents of its subfolders. The stock-pool preflight must validate the
// SAME set the remote expansion can select: a single-level listing left whole
// subfolders unverified (2026-12-06, ticket 03).
//
// The walk is bounded: at most maxRecursiveFolders folders and
// maxRecursiveDepth levels. A folder is visited once by id, so a Drive cycle
// cannot loop, and a repeated folder id is listed only once. Files are
// de-duplicated by id.
const (
	maxRecursiveFolders = 500
	maxRecursiveDepth   = 8
)

// stockListingTTL bounds how long one recursive stock-pool snapshot is reused.
// The stock preflight and the PUBLISHING_DOCUMENTS expansion of the same run
// walk the same folder minutes apart, and the library changes only when an
// ingest writes to it; a 10-minute snapshot removes a repeated full-subtree
// listing without hiding a new clip for long. InvalidateStockListing forces an
// immediate refresh in-process.
const stockListingTTL = 10 * time.Minute

// stockListingEntry is one memoized recursive listing.
type stockListingEntry struct {
	fetchedAt time.Time
	files     []DriveFileInfo
}

// stockListingRefreshSubdir is where StockListingRefreshDir puts the markers,
// relative to storage.temp_dir. Both the server and `admin ingest-stock-folder`
// resolve it from the same configured temp root, so the CLI can signal the
// server through the filesystem without sharing memory.
const stockListingRefreshSubdir = "drive/stock-listing-refresh"

// StockListingRefreshDir returns the on-disk marker directory for an ingest to
// signal an in-memory snapshot invalidation to the server process. Empty
// tempRoot returns empty, which disables the cross-process signal.
func StockListingRefreshDir(tempRoot string) string {
	tempRoot = strings.TrimSpace(tempRoot)
	if tempRoot == "" {
		return ""
	}
	return filepath.Join(tempRoot, filepath.FromSlash(stockListingRefreshSubdir))
}

// WriteStockListingRefreshMarker records that folderID changed at now. The
// marker carries no data beyond its mtime: the server compares it with the
// snapshot fetch time. parentID empty marks every memoized folder stale.
// An empty dir is a no-op, so a caller without a configured temp root degrades
// to the TTL instead of failing the ingest.
func WriteStockListingRefreshMarker(dir, parentID string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create stock listing refresh dir %s: %w", dir, err)
	}
	path := filepath.Join(dir, stockListingRefreshMarkerName(parentID))
	if err := os.WriteFile(path, []byte(time.Now().UTC().Format(time.RFC3339Nano)), 0o644); err != nil {
		return fmt.Errorf("write stock listing refresh marker %s: %w", path, err)
	}
	return nil
}

// SetStockListingRefreshDir enables the cross-process invalidation check. The
// composition root passes StockListingRefreshDir(cfg.Storage.TempPath()); tests
// pass a temp dir, and an empty value (the zero state) disables it.
func (u *Uploader) SetStockListingRefreshDir(dir string) {
	if u == nil {
		return
	}
	u.stockListingMu.Lock()
	defer u.stockListingMu.Unlock()
	u.stockListingRefreshDir = strings.TrimSpace(dir)
}

// stockListingRefreshMarkerName keeps a folder id from becoming a path and
// keeps one file per folder, plus one for "all folders".
func stockListingRefreshMarkerName(parentID string) string {
	if parentID == "" {
		return "all.refresh"
	}
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, parentID)
	return safe + ".refresh"
}

// stockListingRefreshRequested reports whether a marker written after the
// snapshot was fetched asks for a refetch. Must be called with stockListingMu
// held (cachedStockListing does).
func (u *Uploader) stockListingRefreshRequested(parentID string, fetchedAt time.Time) bool {
	if u.stockListingRefreshDir == "" {
		return false
	}
	names := []string{stockListingRefreshMarkerName(parentID)}
	if parentID != "" {
		names = append(names, stockListingRefreshMarkerName(""))
	}
	for _, name := range names {
		info, err := os.Stat(filepath.Join(u.stockListingRefreshDir, name))
		if err == nil && info.ModTime().After(fetchedAt) {
			return true
		}
	}
	return false
}

func (u *Uploader) ListFilesRecursive(ctx context.Context, parentID string) ([]DriveFileInfo, error) {
	if files, ok := u.cachedStockListing(parentID); ok {
		return files, nil
	}
	files, err := u.listFilesRecursive(ctx, parentID)
	if err != nil {
		return nil, err
	}
	u.storeStockListing(parentID, files)
	return cloneDriveFileInfos(files), nil
}

// InvalidateStockListing drops the memoized snapshot of one folder (or every
// folder when parentID is empty). The next listing walks Drive again, so an
// ingest that runs in this process can make a new clip visible immediately
// instead of waiting for the TTL.
func (u *Uploader) InvalidateStockListing(parentID string) {
	if u == nil {
		return
	}
	u.stockListingMu.Lock()
	defer u.stockListingMu.Unlock()
	if parentID == "" {
		u.stockListingCache = nil
		return
	}
	delete(u.stockListingCache, parentID)
}

func (u *Uploader) cachedStockListing(parentID string) ([]DriveFileInfo, bool) {
	if u == nil {
		return nil, false
	}
	u.stockListingMu.Lock()
	defer u.stockListingMu.Unlock()
	entry, ok := u.stockListingCache[parentID]
	if !ok || time.Since(entry.fetchedAt) >= stockListingTTL {
		return nil, false
	}
	if u.stockListingRefreshRequested(parentID, entry.fetchedAt) {
		return nil, false
	}
	return cloneDriveFileInfos(entry.files), true
}

func (u *Uploader) storeStockListing(parentID string, files []DriveFileInfo) {
	if u == nil || parentID == "" {
		return
	}
	u.stockListingMu.Lock()
	defer u.stockListingMu.Unlock()
	if u.stockListingCache == nil {
		u.stockListingCache = make(map[string]stockListingEntry)
	}
	// Drop expired folders on write so a long-lived server does not accumulate
	// one entry per library ever listed.
	now := time.Now()
	for id, entry := range u.stockListingCache {
		if now.Sub(entry.fetchedAt) >= stockListingTTL {
			delete(u.stockListingCache, id)
		}
	}
	u.stockListingCache[parentID] = stockListingEntry{fetchedAt: now, files: cloneDriveFileInfos(files)}
}

// cloneDriveFileInfos keeps a caller from mutating the memoized snapshot.
func cloneDriveFileInfos(files []DriveFileInfo) []DriveFileInfo {
	if files == nil {
		return nil
	}
	out := make([]DriveFileInfo, len(files))
	for i, file := range files {
		out[i] = file
		if file.Parents != nil {
			out[i].Parents = append([]string(nil), file.Parents...)
		}
	}
	return out
}

func (u *Uploader) listFilesRecursive(ctx context.Context, parentID string) ([]DriveFileInfo, error) {
	type pending struct {
		id    string
		depth int
	}
	queue := []pending{{id: parentID}}
	visited := make(map[string]struct{})
	seenFiles := make(map[string]struct{})
	files := make([]DriveFileInfo, 0, 64)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current.id == "" {
			continue
		}
		if _, seen := visited[current.id]; seen {
			continue
		}
		visited[current.id] = struct{}{}
		if len(visited) > maxRecursiveFolders {
			return nil, fmt.Errorf("list Drive subtree for %s: more than %d folders", parentID, maxRecursiveFolders)
		}
		children, err := u.listAllFiles(ctx, current.id, false)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if isDriveFolder(child) {
				if current.depth+1 >= maxRecursiveDepth {
					return nil, fmt.Errorf("list Drive subtree for %s: folder nesting exceeds %d levels at %s", parentID, maxRecursiveDepth, child.ID)
				}
				queue = append(queue, pending{id: child.ID, depth: current.depth + 1})
				continue
			}
			if child.ID == "" {
				continue
			}
			if _, seen := seenFiles[child.ID]; seen {
				continue
			}
			seenFiles[child.ID] = struct{}{}
			files = append(files, child)
		}
	}
	return files, nil
}

func isDriveFolder(file DriveFileInfo) bool {
	return file.MimeType == "application/vnd.google-apps.folder"
}

// ListFilesWithAppProperties lists a folder's non-trashed files INCLUDING their
// appProperties. Kept separate from ListFiles (which has a long-standing field
// projection) so the extra Drive payload is only paid by callers that need the
// ownership marker — today the Stock destination reconciler.
func (u *Uploader) ListFilesWithAppProperties(ctx context.Context, parentID string) ([]DriveFileInfo, error) {
	return u.listAllFiles(ctx, parentID, true)
}

func (u *Uploader) listAllFiles(ctx context.Context, parentID string, includeAppProperties bool) ([]DriveFileInfo, error) {
	if u.Service == nil {
		return nil, fmt.Errorf("drive service not configured")
	}
	query := fmt.Sprintf("'%s' in parents and trashed=false", parentID)
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	fields := googleapi.Field("nextPageToken, files(id, name, mimeType, size, md5Checksum, webViewLink, webContentLink, parents)")
	if includeAppProperties {
		fields = "nextPageToken, files(id, name, mimeType, size, md5Checksum, webViewLink, webContentLink, parents, appProperties)"
	}
	result := make([]DriveFileInfo, 0, 64)
	pageToken := ""
	seenTokens := make(map[string]struct{})
	for {
		call := u.Service.Files.List().
			Q(query).
			Fields(fields).
			PageSize(1000).
			Context(requestCtx)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		list, err := call.Do()
		if err != nil {
			return nil, fmt.Errorf("list Drive children for %s: %w", parentID, err)
		}
		if list == nil {
			return nil, fmt.Errorf("list Drive children for %s: %w", parentID, ErrDriveListNil)
		}
		for _, f := range list.Files {
			info := DriveFileInfo{
				ID:             f.Id,
				Name:           f.Name,
				MimeType:       f.MimeType,
				Size:           f.Size,
				MD5Checksum:    f.Md5Checksum,
				WebViewLink:    f.WebViewLink,
				WebContentLink: f.WebContentLink,
				Parents:        f.Parents,
			}
			if includeAppProperties {
				info.AppProperties = f.AppProperties
			}
			result = append(result, info)
		}
		pageToken = list.NextPageToken
		if pageToken == "" {
			return result, nil
		}
		if _, repeated := seenTokens[pageToken]; repeated {
			return nil, fmt.Errorf("list Drive children for %s: repeated nextPageToken", parentID)
		}
		seenTokens[pageToken] = struct{}{}
	}
}

// SearchFiles lists files matching an arbitrary Drive query string.
// Unlike ListFiles (which filters by parent folder), SearchFiles
// passes the raw query directly to Files.List().Q().
func (u *Uploader) SearchFiles(ctx context.Context, query string) ([]DriveFileInfo, error) {
	if u.Service == nil {
		return nil, fmt.Errorf("drive service not configured")
	}
	list, err := u.Service.Files.List().Q(query).
		Fields("files(id, name, mimeType, size, md5Checksum, webViewLink, webContentLink, parents)").
		Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	// PR-DRIVE-LIST-NIL-GUARD (July 2026): guard against the same
	// (nil, nil) edge case Files.List can return as ListFiles
	// above. Without this guard `len(list.Files)` below panics
	// with nil deref — the panic stack frame that triggered this
	// fix path was this exact SearchFiles function (called from
	// the async clip-enqueue adapter during POST
	// /api/media/register-batch on the wire-shape only flow
	// shipped in commit 4fda04e7).
	if list == nil {
		return nil, fmt.Errorf("SearchFiles: %w", ErrDriveListNil)
	}
	result := make([]DriveFileInfo, 0, len(list.Files))
	for _, f := range list.Files {
		result = append(result, DriveFileInfo{
			ID:             f.Id,
			Name:           f.Name,
			MimeType:       f.MimeType,
			Size:           f.Size,
			MD5Checksum:    f.Md5Checksum,
			WebViewLink:    f.WebViewLink,
			WebContentLink: f.WebContentLink,
			Parents:        f.Parents,
		})
	}
	return result, nil
}
