package catalogsync

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

const folderMimeType = "application/vnd.google-apps.folder"

var canonicalYouTubeClipFilename = regexp.MustCompile(`^(yt_.+_\d+_\d+_v\d+)_.*\.mp4$`)
var externalYouTubeClipFilename = regexp.MustCompile(`^(.+_(?:main|hook)_\d+_part\d+)_\d{2}m\d{2}-\d{2}m\d{2}\.mp4$`)

func canonicalYouTubeClipAssetID(filename string) string {
	base := path.Base(strings.TrimSpace(filename))
	match := canonicalYouTubeClipFilename.FindStringSubmatch(base)
	if len(match) == 2 {
		return match[1]
	}
	match = externalYouTubeClipFilename.FindStringSubmatch(base)
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

func isTemporalMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "audio", "video", "clip", "stock":
		return true
	default:
		return false
	}
}

func isVideoMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "video", "clip", "stock":
		return true
	default:
		return false
	}
}

func validateTarget(target Target) error {
	if strings.TrimSpace(target.RootFolderID) == "" {
		return fmt.Errorf("%w: source=%q has no root folder", ErrCatalogSyncInvalidTarget, target.Source)
	}
	if target.Repo == nil || target.Indexer == nil {
		return fmt.Errorf("%w: source=%q", ErrCatalogSyncInvalidTarget, target.Source)
	}
	return nil
}

func (s *Service) syncTarget(ctx context.Context, target Target) (RootSummary, error) {
	if err := validateTarget(target); err != nil {
		return RootSummary{
			Name:         target.Name,
			RootFolderID: target.RootFolderID,
			Source:       target.Source,
			MediaType:    target.MediaType,
			Failed:       1,
			Error:        err.Error(),
		}, err
	}

	rootSummary := RootSummary{
		Name:         target.Name,
		RootFolderID: target.RootFolderID,
		Source:       target.Source,
		MediaType:    target.MediaType,
	}

	seenFolderIDs := make(map[string]struct{})
	markFolderSeen(seenFolderIDs, target.RootFolderID)

	rootMeta, err := s.reader.GetFileMeta(ctx, target.RootFolderID)
	if err != nil {
		rootSummary.Failed++
		return rootSummary, err
	}

	rootName := strings.TrimSpace(target.Name)
	if rootName == "" && rootMeta != nil {
		rootName = strings.TrimSpace(rootMeta.Name)
	}
	if rootName == "" {
		rootName = target.RootFolderID
	}

	rootLink := ""
	if rootMeta != nil {
		rootLink = strings.TrimSpace(rootMeta.WebViewLink)
	}
	if rootLink == "" {
		rootLink = "https://drive.google.com/drive/folders/" + target.RootFolderID
	}

	now := time.Now().UTC()
	rootClip := &asset.Asset{
		ID:        target.RootFolderID,
		Name:      rootName,
		Filename:  rootName,
		Group:     target.Source,
		MediaType: asset.MediaType("folder"),
		Source:    asset.Source(target.Source),
		Category:  "folder",
		Tags:      []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	// Folder metadata is persisted in media_assets as a non-vector asset.
	// It still needs a valid lifecycle state; leaving this empty makes the
	// canonical SQLite state trigger reject the whole recursive sync.
	rootClip.LifecycleState = asset.StateActive
	rootClip.SetFolderID(target.RootFolderID)
	rootClip.SetParentFolderID("")
	rootClip.SetDepth(0)
	rootClip.SetIsFolder(true)
	rootClip.SetFolderPath(rootName)
	rootClip.SetDriveLink(rootLink)
	rootClip.SetDownloadLink(rootLink)
	rootClip.SetExternalURL(rootLink)
	rootClip.SetDriveFileID(target.RootFolderID)
	if err := s.upsertPreservingExisting(ctx, target.Repo, target.Indexer, rootClip); err != nil {
		rootSummary.Failed++
		return rootSummary, err
	}

	// Save to common AssetTree
	if s.assetTree != nil {
		node := s.assetTree.NormalizeDriveNode(
			target.RootFolderID, rootName, folderMimeType, rootLink, rootLink, "", target.RootFolderID, "", target.Source, target.RootFolderID,
		)
		if err := s.assetTree.UpsertNode(ctx, node); err != nil {
			s.log.Warn("failed to save root to asset tree", zap.Error(err), zap.String("id", target.RootFolderID))
		}
	}

	rootSummary.Synced++

	requested, synced, failed, err := s.syncFolderRecursive(ctx, target.Repo, target.Indexer, target.RootFolderID, target.RootFolderID, rootName, target, seenFolderIDs)
	rootSummary.Requested = requested
	rootSummary.Synced += synced
	rootSummary.Failed += failed

	if err == nil {
		if pruneErr := s.pruneMissingFolders(ctx, target.Repo, target.Source, seenFolderIDs); pruneErr != nil {
			rootSummary.Failed++
			err = pruneErr
		}
	} else {
		s.log.Warn("skipping folder prune because sync failed",
			zap.String("source", target.Source),
			zap.Error(err),
		)
	}

	return rootSummary, err
}

func (s *Service) syncFolderRecursive(ctx context.Context, repo CatalogRepository, indexer AssetIndexer, folderID, rootID, folderPath string, target Target, seenFolderIDs map[string]struct{}) (int, int, int, error) {
	children, err := s.listChildren(ctx, folderID)
	if err != nil {
		return 0, 0, 1, err
	}

	requested := len(children)
	synced := 0
	failed := 0

	for _, child := range children {
		childName := strings.TrimSpace(child.Name)
		if childName == "" {
			childName = child.ID
		}
		assetID := child.ID
		if canonicalID := canonicalYouTubeClipAssetID(childName); canonicalID != "" {
			// Canonical YouTube filenames already carry the media_assets identity.
			// Reuse it so a Drive folder sync attaches the Drive location to the
			// existing yt_* asset instead of creating a second Drive-ID asset.
			assetID = canonicalID
		}

		childPath := path.Join(folderPath, childName)
		link := strings.TrimSpace(child.WebViewLink)
		if link == "" {
			link = strings.TrimSpace(child.WebContentLink)
		}
		if link == "" {
			if child.MimeType == folderMimeType {
				link = "https://drive.google.com/drive/folders/" + child.ID
			} else {
				link = "https://drive.google.com/file/d/" + child.ID
			}
		}

		category := "file"
		if child.MimeType == folderMimeType {
			category = "folder"
			markFolderSeen(seenFolderIDs, child.ID)
		}

		now := time.Now().UTC()
		childMediaType := target.MediaType
		if child.MimeType == folderMimeType {
			// A Drive folder is catalog metadata, never a media clip. Keeping
			// it as media_type=clip makes enrichment attempt downloads of
			// Google Workspace folders and pollutes the clip candidate set.
			childMediaType = "folder"
		}
		clip := &asset.Asset{
			ID:        assetID,
			Name:      childName,
			Filename:  childName,
			Group:     target.Source,
			MediaType: asset.MediaType(childMediaType),
			Source:    asset.Source(target.Source),
			Category:  category,
			Tags:      []string{},
			SearchText: strings.TrimSpace(strings.Join([]string{
				childName, target.Source, target.MediaType, childPath,
			}, " ")),
			CreatedAt: now,
			UpdatedAt: now,
		}
		// A Drive catalog sync discovers already-published remote files. The
		// file is therefore online immediately; indexing is tracked separately
		// by index_state and the transactional outbox. Folders remain metadata
		// nodes and are never made indexable below.
		// Both files and folder metadata are live Drive discoveries. Folders
		// remain non-indexable via IsFolder, but must still carry a valid
		// lifecycle state for the SQLite state trigger.
		clip.LifecycleState = asset.StateActive
		// For a file, folder_id is the containing Drive folder. A file ID is
		// not a valid Drive parent and must never be used as the destination
		// for sidecar artifacts. Folder nodes keep their own ID so recursive
		// traversal and reconciliation can address them directly.
		if child.MimeType == folderMimeType {
			clip.SetFolderID(child.ID)
		} else {
			clip.SetFolderID(folderID)
		}
		clip.SetParentFolderID(folderID)
		clip.SetDepth(0)
		clip.SetIsFolder(child.MimeType == folderMimeType)
		clip.SetFolderPath(childPath)
		clip.SetDriveLink(link)
		clip.SetDownloadLink(link)
		clip.SetExternalURL(link)
		// Keep the canonical Drive identity separate from the generated
		// web/download links. Resolution, deduplication and future Drive
		// reconciliation use this stable file ID.
		clip.SetDriveFileID(child.ID)
		clip.SetMetadataString("mime_type", child.MimeType)
		if child.MimeType != folderMimeType {
			clip.SetContentHash(remoteFileFingerprint(child))
			if existing, getErr := repo.GetClip(ctx, clip.ID); getErr == nil && existing != nil {
				if clip.ContentHash() == "" && existing.ContentHash() != "" {
					clip.SetContentHash(existing.ContentHash())
				}
				if existing.Duration > 0 {
					clip.Duration = existing.Duration
				}
				if extradata := existing.GetMetadataString("video_extradata_sha256"); extradata != "" {
					clip.SetMetadataString("video_extradata_sha256", extradata)
				} else if extradata := existing.GetMetadataString("extradata_sha256"); extradata != "" {
					clip.SetMetadataString("extradata_sha256", extradata)
				}
			}
			needsDuration := isTemporalMediaType(childMediaType) && clip.Duration <= 0
			needsExtradata := isVideoMediaType(childMediaType) && clip.GetMetadataString("video_extradata_sha256") == ""
			if clip.ContentHash() == "" || needsDuration || needsExtradata {
				inspector, ok := s.reader.(ContentInspector)
				if !ok {
					s.log.Warn("new Drive asset needs content inspection but the source reader cannot inspect it", zap.String("id", child.ID))
					failed++
					continue
				}
				hash, duration, extradataSHA256, inspectErr := inspector.InspectContent(ctx, child.ID, childName)
				if inspectErr != nil {
					s.log.Warn("failed to inspect newly discovered Drive file", zap.String("id", child.ID), zap.Error(inspectErr))
					failed++
					continue
				}
				if clip.ContentHash() == "" {
					clip.SetContentHash(hash)
				}
				if duration > 0 {
					clip.Duration = duration
				}
				if strings.TrimSpace(extradataSHA256) != "" {
					clip.SetMetadataString("video_extradata_sha256", strings.TrimSpace(extradataSHA256))
				}
			}
		}

		if err := s.upsertPreservingExisting(ctx, repo, indexer, clip); err != nil {
			s.log.Warn("failed to upsert clip", zap.String("id", child.ID), zap.Error(err))
			failed++
			continue
		}

		// Save to common AssetTree
		if s.assetTree != nil {
			node := s.assetTree.NormalizeDriveNode(
				child.ID, childName, child.MimeType, link, link, folderID, rootID, folderPath, target.Source, child.ID,
			)
			if err := s.assetTree.UpsertNode(ctx, node); err != nil {
				s.log.Warn("failed to save node to asset tree", zap.Error(err), zap.String("id", child.ID))
			}
		}

		synced++

		if child.MimeType == folderMimeType {
			subRequested, subSynced, subFailed, err := s.syncFolderRecursive(ctx, repo, indexer, child.ID, rootID, childPath, target, seenFolderIDs)
			requested += subRequested
			synced += subSynced
			failed += subFailed
			if err != nil {
				s.log.Warn("recursive sync folder failed",
					zap.String("folder_id", child.ID),
					zap.String("path", childPath),
					zap.Error(err),
				)
			}
		}
	}

	return requested, synced, failed, nil
}

// remoteFileFingerprint reports the content-hash fingerprint for a remote
// Drive file BEFORE it is downloaded. A Drive-only asset has no materialized
// bytes, so there is no content SHA-256 to compute. Per the mediaregistry
// hash contract (mediaregistry.ContentSHA256Unknown), content identity MUST
// NOT be fabricated from the Drive file ID, URL, name, mime type or MD5
// checksum — those are source metadata, never byte identity.
//
// The legacy file_hash column therefore stays empty (its "unknown" state)
// until the bytes are materialized and hashed; the canonical content_sha256
// producer records mediaregistry.ContentSHA256Unknown for the same
// "bytes not known" state. The Drive MD5 (when present) remains a legacy
// change-detection signal only — never identity, never dedup.
func remoteFileFingerprint(file RemoteFile) string {
	return ""
}

// listChildren lists the direct children of a Drive folder. Kept in this file
// so the recursive walker can swap it in tests without touching higher-level
// sync orchestration.
func (s *Service) listChildren(ctx context.Context, folderID string) ([]RemoteFile, error) {
	return s.reader.ListFiles(ctx, folderID)
}
