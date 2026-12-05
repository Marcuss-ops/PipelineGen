// Package driveurl owns the pure Google Drive URL helpers shared by the
// capability layer and the platform adapter.
//
// These helpers were the last reason assets/{assetop,assettree} imported
// internal/platform/drive: a three-line string builder is not infrastructure,
// and making a capability depend on the Drive adapter to spell a URL kept the
// adapter in its compile graph and its test plan. The helpers have no I/O, no
// config and no SDK dependency, so they live in the kernel and platform/drive
// re-exports them for its existing callers.
package driveurl

import (
	"errors"
	"fmt"
	"strings"

	urlutil "github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// FileIDFromLink extracts a Google Drive file or folder ID from a URL.
func FileIDFromLink(link string) string {
	id, _ := urlutil.FileIDFromDriveLink(link)
	return id
}

// ErrDriveLinkUnparseable reports a link that IS a drive.google.com URL but
// carries no extractable file ID (folder link, unknown path, empty id).
var ErrDriveLinkUnparseable = errors.New("drive link has no file ID")

// FileIDFromAssetLinks resolves the Drive file ID of an asset from its
// explicit identifier and then from its Drive-facing links. It is the ONE
// resolver for that fact: destructive paths (drive delete, complete-asset
// recheck) must not re-implement Drive URL parsing.
//
// Semantics are deliberate, because this decides WHAT gets deleted:
//   - an explicit ID wins and is returned as-is;
//   - a link that is not a Drive URL is skipped (a YouTube asset's download
//     link is often a plain media URL, not a parse failure);
//   - a Drive URL that cannot yield an ID is a TYPED ERROR, never "" — "" is
//     reserved for "the asset has no Drive presence", so a malformed link can
//     no longer masquerade as "nothing to delete".
func FileIDFromAssetLinks(explicitID string, links ...string) (string, error) {
	if id := strings.TrimSpace(explicitID); id != "" {
		return id, nil
	}
	for _, link := range links {
		link = strings.TrimSpace(link)
		if link == "" {
			continue
		}
		id, err := urlutil.FileIDFromDriveLink(link)
		if err == nil {
			if id == "" {
				continue
			}
			return id, nil
		}
		if errors.Is(err, urlutil.ErrNotDriveURL) {
			continue
		}
		return "", fmt.Errorf("%w: %v", ErrDriveLinkUnparseable, err)
	}
	return "", nil
}

// FileURLFromID builds a canonical Drive file URL for an ID.
func FileURLFromID(id string) string {
	return "https://drive.google.com/file/d/" + id
}

// FolderURLFromID builds a canonical Drive folder URL for an ID.
func FolderURLFromID(id string) string {
	return "https://drive.google.com/drive/folders/" + id
}
