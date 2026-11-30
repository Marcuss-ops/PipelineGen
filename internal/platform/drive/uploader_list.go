package drive

import (
	"context"
	"fmt"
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
