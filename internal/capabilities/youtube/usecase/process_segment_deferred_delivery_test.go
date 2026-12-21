package usecase

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/localized"
	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	youtubeports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/ports"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// deferredWriterRecorder captures the WHOLE super-tx command, not just the
// clip: the deferred delivery intent travels as a field of that command, so a
// recorder that only keeps cmd.Clip cannot see whether the obligation was
// committed with the row.
type deferredWriterRecorder struct {
	cmd   localized.CommitLocalizedClipCommand
	calls int
}

func (w *deferredWriterRecorder) CommitClipAndIndexEvent(_ context.Context, _ string, _ youtubetypes.ClipAsset, _ youtubeports.IndexEventPayload) error {
	return nil
}

func (w *deferredWriterRecorder) CommitClipTextAndIndexEvent(_ context.Context, cmd localized.CommitLocalizedClipCommand) error {
	w.cmd = cmd
	w.calls++
	return nil
}

var _ localized.LocalizedClipWriter = (*deferredWriterRecorder)(nil)

// writeClipFixture writes the bytes a segment would have cut and returns the
// path plus its size.
func writeClipFixture(t *testing.T, filename string, body []byte) (string, int64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), filename)
	require.NoError(t, os.WriteFile(path, body, 0o644))
	return path, int64(len(body))
}

// TestDeferredDriveDelivery_SkipsUploadAndCommitsIntent pins the point of the
// mode: with deferred delivery on, the segment performs NO Drive call, the
// result carries no Drive identity yet, delivery_status says pending, and the
// commit command carries the serialized intent in the same super-tx.
func TestDeferredDriveDelivery_SkipsUploadAndCommitsIntent(t *testing.T) {
	body := []byte("clip-bytes-deferred")
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", body)

	rec := &recordingDriveFolderMgr{}
	writer := &deferredWriterRecorder{}
	core, media, metadata, observability := validProcessSegmentDeps()
	media.DriveFolderMgr = rec
	media.DeferDriveDelivery = true
	metadata.LocalizedWriter = writer
	uc := NewProcessYouTubeSegmentFromSubBundles(core, media, metadata, observability)

	cmd := youtubetypes.ProcessSegmentCommand{
		VideoID:       "abc123",
		DriveFolderID: "child-folder-id",
		Segment:       youtubetypes.Segment{Name: "clip 01", Start: "0", End: "30"},
	}
	out := youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{
			Filename:  "yt_abc123_0_30_v1.mp4",
			SizeBytes: size,
		},
	}

	_, err := uc.step6to9_SubtitlesDriveWriter(
		context.Background(), cmd, &out, "yt_abc123_0_30_v1", 0, 30,
		clipPath, "hash-deferred", "v1",
	)
	require.NoError(t, err)

	require.False(t, rec.called, "deferred mode must not touch Drive on the job path")
	require.Empty(t, out.Item.DriveFileID)
	require.Empty(t, out.Item.DriveLink)
	require.Equal(t, youtubetypes.DeliveryStatusPending, out.Item.DeliveryStatus)

	require.Equal(t, 1, writer.calls)
	require.NotEmpty(t, writer.cmd.DriveDeliveryJSON, "the intent must be committed with the clip")
	require.Empty(t, writer.cmd.Clip.Drive.FileID, "the row is committed without a Drive identity")

	var intent youtubetypes.ClipDriveDeliveryRequest
	require.NoError(t, json.Unmarshal([]byte(writer.cmd.DriveDeliveryJSON), &intent))
	require.Equal(t, youtubetypes.ClipDriveDeliverySchemaV1, intent.SchemaVersion)
	require.Equal(t, "yt_abc123_0_30_v1", intent.ClipID)
	require.Equal(t, clipPath, intent.Source.LocalPath)
	require.Equal(t, "child-folder-id", intent.FolderID)
	require.Equal(t, size, intent.Bytes.SizeBytes)
	require.Equal(t, "hash-deferred", intent.Bytes.SHA256)
	require.Nil(t, intent.Subtitle, "no transcript bundle means no sidecar obligation")
}

// TestDeferredDriveDelivery_IntentCarriesTranscriptSidecar pins that the .txt
// sidecar the synchronous Step 8 uploaded is not dropped by the deferred path:
// it becomes part of the same intent, with its own subtitle folder.
func TestDeferredDriveDelivery_IntentCarriesTranscriptSidecar(t *testing.T) {
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", []byte("clip-bytes"))
	txtPath := sidecarPath(clipPath)
	require.NoError(t, os.WriteFile(txtPath, []byte("hello transcript"), 0o644))

	uc := newTestProcessSegmentUseCase(zap.NewNop(), stubVideoPipeline{})
	uc.media.DriveFolderMgr = &recordingDriveFolderMgr{}
	uc.media.DeferDriveDelivery = true

	cmd := youtubetypes.ProcessSegmentCommand{
		VideoID:          "abc123",
		DriveFolderID:    "child-folder-id",
		SubtitleFolderID: "subtitle-folder-id",
		Segment:          youtubetypes.Segment{Name: "clip 01", Start: "0", End: "30"},
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{Filename: "yt_abc123_0_30_v1.mp4", SizeBytes: size},
	}
	bundle := &detail.ResolvedTextBundle{LanguageCode: "en", PlainText: "hello transcript"}

	payload, err := uc.buildClipDriveDeliveryIntent(context.Background(), cmd, out, bundle, txtPath, clipPath, "hash-deferred", "yt_abc123_0_30_v1")
	require.NoError(t, err)

	var intent youtubetypes.ClipDriveDeliveryRequest
	require.NoError(t, json.Unmarshal([]byte(payload), &intent))
	require.NotNil(t, intent.Subtitle)
	require.Equal(t, txtPath, intent.Subtitle.LocalPath)
	require.Equal(t, "yt_abc123_0_30_v1.txt", intent.Subtitle.Filename)
	require.Equal(t, "subtitle-folder-id", intent.Subtitle.FolderID)
}

// TestDeferredDriveDelivery_RefusesChangedClipBytes pins the fail-closed byte
// guard: the intent declares the size the row carries, so a clip that changed
// between the Step 5 stat and the commit can never be archived under that
// identity.
func TestDeferredDriveDelivery_RefusesChangedClipBytes(t *testing.T) {
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", []byte("clip-bytes"))

	uc := newTestProcessSegmentUseCase(zap.NewNop(), stubVideoPipeline{})
	uc.media.DriveFolderMgr = &recordingDriveFolderMgr{}
	uc.media.DeferDriveDelivery = true

	cmd := youtubetypes.ProcessSegmentCommand{VideoID: "abc123", DriveFolderID: "child-folder-id"}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{Filename: "yt_abc123_0_30_v1.mp4", SizeBytes: size + 1},
	}

	_, err := uc.buildClipDriveDeliveryIntent(context.Background(), cmd, out, nil, sidecarPath(clipPath), clipPath, "hash", "yt_abc123_0_30_v1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "clip size changed")
}

// TestDeferredDriveDelivery_NoDestinationCommitsNothing pins that a segment
// with no resolved Drive folder keeps the historical behaviour: no upload, no
// delivery obligation, and the clip commits with no Drive identity.
func TestDeferredDriveDelivery_NoDestinationCommitsNothing(t *testing.T) {
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", []byte("clip-bytes"))

	uc := newTestProcessSegmentUseCase(zap.NewNop(), stubVideoPipeline{})
	uc.media.DriveFolderMgr = &recordingDriveFolderMgr{}
	uc.media.DeferDriveDelivery = true

	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{Filename: "yt_abc123_0_30_v1.mp4", SizeBytes: size},
	}
	payload, err := uc.buildClipDriveDeliveryIntent(
		context.Background(), youtubetypes.ProcessSegmentCommand{VideoID: "abc123"}, out, nil, sidecarPath(clipPath), clipPath, "hash", "yt_abc123_0_30_v1")
	require.NoError(t, err)
	require.Empty(t, payload)
}

// previousIdentityCache exposes only the identity read a replace needs. It
// deliberately returns a cache-complete item: step2 must STILL re-cut, so
// this value is used solely to pin the old Drive object for in-place overwrite.
type previousIdentityCache struct {
	driveFileID string
	calls       int
}

func (c *previousIdentityCache) GetExisting(_ context.Context, _ string) (*youtubetypes.ExtractItem, bool, error) {
	c.calls++
	return &youtubetypes.ExtractItem{DriveFileID: c.driveFileID}, true, nil
}

func TestDeferredDriveDelivery_ReplaceIntentCarriesPreviousDriveIdentity(t *testing.T) {
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", []byte("replaced-bytes"))
	uc := newTestProcessSegmentUseCase(zap.NewNop(), stubVideoPipeline{})
	uc.media.DriveFolderMgr = &recordingDriveFolderMgr{}
	uc.media.DeferDriveDelivery = true
	cache := &previousIdentityCache{driveFileID: "drive-old-123"}
	uc.core.Cache = cache

	cmd := youtubetypes.ProcessSegmentCommand{
		VideoID:       "abc123",
		DriveFolderID: "child-folder-id",
		Segment:       youtubetypes.Segment{Name: "clip 01", Start: "0", End: "30"},
		Strategy:      youtubetypes.StrategyReplace,
	}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{Filename: "yt_abc123_0_30_v1.mp4", SizeBytes: size},
	}
	payload, err := uc.buildClipDriveDeliveryIntent(
		context.Background(), cmd, out, nil, sidecarPath(clipPath), clipPath, "new-hash", "yt_abc123_0_30_v1")
	require.NoError(t, err)
	require.Equal(t, 1, cache.calls, "replace performs an identity read, not a cache reuse")

	var intent youtubetypes.ClipDriveDeliveryRequest
	require.NoError(t, json.Unmarshal([]byte(payload), &intent))
	require.Equal(t, "drive-old-123", intent.PreviousDriveFileID)
	require.Empty(t, out.Item.DriveFileID, "the identity read must not short-circuit the re-cut")
}

func TestDeferredDriveDelivery_NonReplaceIntentHasNoPreviousDriveIdentity(t *testing.T) {
	clipPath, size := writeClipFixture(t, "yt_abc123_0_30_v1.mp4", []byte("first-bytes"))
	uc := newTestProcessSegmentUseCase(zap.NewNop(), stubVideoPipeline{})
	uc.media.DriveFolderMgr = &recordingDriveFolderMgr{}
	uc.media.DeferDriveDelivery = true
	cache := &previousIdentityCache{driveFileID: "drive-old-123"}
	uc.core.Cache = cache

	cmd := youtubetypes.ProcessSegmentCommand{VideoID: "abc123", DriveFolderID: "child-folder-id"}
	out := &youtubetypes.ProcessSegmentResult{
		Item: youtubetypes.ExtractItem{Filename: "yt_abc123_0_30_v1.mp4", SizeBytes: size},
	}
	payload, err := uc.buildClipDriveDeliveryIntent(
		context.Background(), cmd, out, nil, sidecarPath(clipPath), clipPath, "hash", "yt_abc123_0_30_v1")
	require.NoError(t, err)
	require.Zero(t, cache.calls, "non-replace must keep step2's cache bypass invariant")
	var intent youtubetypes.ClipDriveDeliveryRequest
	require.NoError(t, json.Unmarshal([]byte(payload), &intent))
	require.Empty(t, intent.PreviousDriveFileID)
}
