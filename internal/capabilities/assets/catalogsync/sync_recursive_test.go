package catalogsync

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

type catalogSyncReaderFake struct {
	children []RemoteFile
}

func (f catalogSyncReaderFake) GetFileMeta(_ context.Context, id string) (*RemoteFileMeta, error) {
	return &RemoteFileMeta{ID: id, Name: "root", MimeType: folderMimeType}, nil
}

func (f catalogSyncReaderFake) ListFiles(context.Context, string) ([]RemoteFile, error) {
	return f.children, nil
}

func (catalogSyncReaderFake) InspectContent(context.Context, string, string) (string, time.Duration, string, error) {
	return strings.Repeat("a", 64), 42 * time.Second, "canonical-avcc", nil
}

type catalogSyncRepoFake struct{}

func (catalogSyncRepoFake) GetClip(context.Context, string) (*asset.Asset, error) { return nil, nil }
func (catalogSyncRepoFake) ListFolders(context.Context, string) ([]*detail.ClipFolder, error) {
	return nil, nil
}
func (catalogSyncRepoFake) DeleteFolder(context.Context, string) error { return nil }

type catalogSyncIndexerFake struct{}

func (catalogSyncIndexerFake) GetIndexState(context.Context, string) (asset.IndexState, error) {
	return asset.IndexState("PENDING"), nil
}

type catalogSyncDispatcherFake struct{ saved *asset.Asset }

func (f *catalogSyncDispatcherFake) EnqueueAndIndex(_ context.Context, clip *asset.Asset, _ string) error {
	f.saved = clip
	return nil
}

func TestSyncFolderIDInspectsVideoDurationAndExtradata(t *testing.T) {
	dispatcher := &catalogSyncDispatcherFake{}
	service, err := NewService(Deps{
		Reader:     catalogSyncReaderFake{children: []RemoteFile{{ID: "drive-video", Name: "clip.mp4", MimeType: "video/mp4"}}},
		Dispatcher: dispatcher,
		Log:        zap.NewNop(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.SyncFolderID(context.Background(), "root-folder", "youtube", "clips", "video", catalogSyncRepoFake{}, catalogSyncIndexerFake{})
	if err != nil {
		t.Fatal(err)
	}
	if dispatcher.saved == nil {
		t.Fatal("video asset was not persisted")
	}
	if dispatcher.saved.Duration != 42*time.Second {
		t.Fatalf("video duration = %s, want 42s", dispatcher.saved.Duration)
	}
	if got := dispatcher.saved.GetMetadataString("video_extradata_sha256"); got != "canonical-avcc" {
		t.Fatalf("video extradata = %q, want canonical-avcc", got)
	}
}

func TestIsTemporalMediaType(t *testing.T) {
	for _, mediaType := range []string{"audio", "video", "clip", "stock"} {
		if !isTemporalMediaType(mediaType) {
			t.Errorf("%q should be temporal", mediaType)
		}
	}
	if isTemporalMediaType("image") || isTemporalMediaType("folder") {
		t.Fatal("image and folder must not be treated as temporal media")
	}
}

// TestRemoteFileFingerprint_NeverFabricatesContentHash locks the mediaregistry
// hash contract at the Drive-only discovery seam: a remote Drive file has no
// materialized bytes, so the content fingerprint must be the "unknown" state
// (empty) and MUST NEVER be derived from the Drive file ID, name, mime type,
// size or MD5 checksum. Source metadata is never byte identity.
func TestRemoteFileFingerprint_NeverFabricatesContentHash(t *testing.T) {
	file := RemoteFile{
		ID:          "1AbCdEfGhIjKlMnOpQrStUvWxYz0123456789",
		Name:        "interview.mp4",
		MimeType:    "video/mp4",
		Size:        123456789,
		MD5Checksum: "d41d8cd98f00b204e9800998ecf8427e",
	}

	got := remoteFileFingerprint(file)
	if got != "" {
		t.Fatalf("remoteFileFingerprint = %q, want empty (unknown) — must not fabricate a content hash", got)
	}

	// The previous implementation emitted drive-md5: / drive-meta-sha256:
	// prefixes built from the Drive ID/metadata. Assert none of those inputs
	// leak into the fingerprint.
	for _, forbidden := range []string{file.ID, file.Name, file.MD5Checksum, "drive-md5:", "drive-meta-sha256:"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("remoteFileFingerprint %q must not contain %q (fabricated from source metadata)", got, forbidden)
		}
	}
}

// TestRemoteFileFingerprint_UnknownWhenNoMD5 covers the MD5-absent branch:
// even without a Drive checksum the fingerprint stays unknown rather than
// falling back to a metadata-derived digest.
func TestRemoteFileFingerprint_UnknownWhenNoMD5(t *testing.T) {
	file := RemoteFile{
		ID:       "folder-file-42",
		Name:     "clip.mp4",
		MimeType: "video/mp4",
		Size:     42,
	}
	if got := remoteFileFingerprint(file); got != "" {
		t.Fatalf("remoteFileFingerprint without MD5 = %q, want empty (unknown)", got)
	}
}
