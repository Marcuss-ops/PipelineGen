package assets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/catalogsync"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaexec"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	assets "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/assets/channels"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outbox"
)

// catalogSyncSourceReader adapts the Drive module's reader to the
// narrow application-owned SourceReader contract.
type catalogSyncDriveReader interface {
	GetFileMeta(ctx context.Context, fileID string) (*drive.FileMeta, error)
	ListFiles(ctx context.Context, parentID string) ([]drive.DriveFileInfo, error)
}

type catalogSyncSourceReader struct {
	reader catalogSyncDriveReader
	probe  interface {
		Probe(context.Context, string) (*mediaexec.MediaInfo, error)
	}
}

// NewCatalogSyncSourceReader narrows a Drive reader to catalog-sync's read
// contract so the subsystem composition code never needs the root package's
// private adapter type.
func NewCatalogSyncSourceReader(reader interface {
	GetFileMeta(context.Context, string) (*drive.FileMeta, error)
	ListFiles(context.Context, string) ([]drive.DriveFileInfo, error)
}, probers ...interface {
	Probe(context.Context, string) (*mediaexec.MediaInfo, error)
}) catalogsync.SourceReader {
	if reader == nil {
		return nil
	}
	var probe interface {
		Probe(context.Context, string) (*mediaexec.MediaInfo, error)
	}
	if len(probers) > 0 {
		probe = probers[0]
	}
	return catalogSyncSourceReader{reader: reader, probe: probe}
}

func (a catalogSyncSourceReader) GetFileMeta(ctx context.Context, fileID string) (*catalogsync.RemoteFileMeta, error) {
	meta, err := a.reader.GetFileMeta(ctx, fileID)
	if err != nil || meta == nil {
		return nil, err
	}
	return &catalogsync.RemoteFileMeta{
		ID:          meta.ID,
		Name:        meta.Name,
		MimeType:    meta.MimeType,
		WebViewLink: meta.WebViewLink,
	}, nil
}

func (a catalogSyncSourceReader) ListFiles(ctx context.Context, parentID string) ([]catalogsync.RemoteFile, error) {
	files, err := a.reader.ListFiles(ctx, parentID)
	if err != nil {
		return nil, err
	}
	result := make([]catalogsync.RemoteFile, 0, len(files))
	for _, file := range files {
		result = append(result, catalogsync.RemoteFile{
			ID:             file.ID,
			Name:           file.Name,
			MimeType:       file.MimeType,
			Size:           file.Size,
			MD5Checksum:    file.MD5Checksum,
			WebViewLink:    file.WebViewLink,
			WebContentLink: file.WebContentLink,
			Parents:        file.Parents,
		})
	}
	return result, nil
}

func (a catalogSyncSourceReader) InspectContent(ctx context.Context, fileID, filename string) (string, time.Duration, string, error) {
	reader, ok := a.reader.(interface {
		DownloadFile(context.Context, string) (io.ReadCloser, string, error)
	})
	if !ok {
		return "", 0, "", fmt.Errorf("drive reader does not support content downloads")
	}
	if a.probe == nil {
		return "", 0, "", fmt.Errorf("media prober is not configured")
	}
	body, _, err := reader.DownloadFile(ctx, fileID)
	if err != nil {
		return "", 0, "", fmt.Errorf("download Drive file %s for content inspection: %w", fileID, err)
	}
	defer func() { _ = body.Close() }()
	ext := filepath.Ext(filename)
	if ext == "" {
		ext = ".bin"
	}
	temp, err := os.CreateTemp("", "catalogsync-*"+ext)
	if err != nil {
		return "", 0, "", fmt.Errorf("create temporary file to inspect Drive file %s: %w", fileID, err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	contentSHA256, err := digest.SHA256Reader(io.TeeReader(body, temp))
	if err != nil {
		_ = temp.Close()
		return "", 0, "", fmt.Errorf("read Drive file %s for content inspection: %w", fileID, err)
	}
	if err := temp.Close(); err != nil {
		return "", 0, "", fmt.Errorf("close temporary file for Drive file %s: %w", fileID, err)
	}
	info, err := a.probe.Probe(ctx, temp.Name())
	if err != nil {
		return "", 0, "", fmt.Errorf("probe Drive file %s: %w", fileID, err)
	}
	if info == nil || info.Duration <= 0 {
		return "", 0, "", fmt.Errorf("probe Drive file %s returned no duration", fileID)
	}
	return contentSHA256, info.Duration, info.VideoExtradataSHA256, nil
}

var (
	_ catalogsync.SourceReader     = catalogSyncSourceReader{}
	_ catalogsync.ContentInspector = catalogSyncSourceReader{}
	_ catalogSyncDriveReader       = (*drive.Uploader)(nil)
)

// The concrete SQLite repository implements the catalog storage ports that are
// still operational (folder reconciliation + the GetClip existence check).
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-21, sub-wave B): the
// catalogsync.AssetIndexer pin is REMOVED together with
// *assets.ClipsRepository.GetIndexState. An index state is a media fact, so it
// no longer has an operational-mirror implementation; the deployment without a
// media plane gets noMediaPlaneIndexState instead.
var (
	_ catalogsync.CatalogRepository    = (*assets.ClipsRepository)(nil)
	_ catalogsync.ProjectionDispatcher = (*outbox.Dispatcher)(nil)
)

// errNoMediaPlaneIndexState is returned by noMediaPlaneIndexState: the
// deployment has no media plane, so no component can know an asset's index
// state.
var errNoMediaPlaneIndexState = errors.New("catalogsync index state: the media plane is not deployed (media_postgresql disabled) and the operational SQLite mirror holds no committed media rows — enable the media PostgreSQL SSOT to read index state")

// noMediaPlaneIndexState is the fail-closed catalogsync.AssetIndexer for a
// deployment that has no media plane at all (media_postgresql disabled).
//
// MEDIA LEGACY READ-PLANE DEMOLITION (2026-09-21, sub-wave B): this slot used to
// be answered by *assets.ClipsRepository.GetIndexState, i.e. by reading
// media_assets.index_state off the operational SQLite mirror. The media plane's
// only engine decision point (mediasub.RequireMediaPostgres) documents that
// there is NO SQLite/pgvector fallback and that the operational mirror holds no
// committed media rows, so that read could only ever report the migration
// DEFAULT sentinel for a row PostgreSQL owns: an answer it cannot know, from a
// plane that is not deployed. The mirror read is deleted and this adapter
// answers the same slot explicitly.
//
// The slot cannot simply be nil: catalogsync.NewService rejects a target whose
// Indexer is nil (fail-closed boot validation), so an explicit adapter is the
// honest shape — not a mirror read, and not a fabricated availability.
type noMediaPlaneIndexState struct{}

var _ catalogsync.AssetIndexer = noMediaPlaneIndexState{}

// GetIndexState reports that the index state is unknown because no media plane
// is deployed. asset.StateDiscovered is the canonical "not proven indexed"
// value the port contract requires (an index-state read is diagnostic and must
// never suppress a new index intent); the error is the authoritative answer for
// any caller that branches on it.
func (noMediaPlaneIndexState) GetIndexState(context.Context, string) (asset.IndexState, error) {
	return asset.StateDiscovered, errNoMediaPlaneIndexState
}
