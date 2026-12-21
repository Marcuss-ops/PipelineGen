package clipswiring

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/delivery"
	pgmedia "github.com/Marcuss-ops/PipelineGen/internal/platform/postgres/media"
)

// youtubeClipDeliveryFixture writes the video + transcript sidecar a deferred
// intent points at and returns the serialized payload with the real sizes.
func youtubeClipDeliveryFixture(t *testing.T) (youtubetypes.ClipDriveDeliveryRequest, string) {
	t.Helper()
	dir := t.TempDir()
	videoPath := filepath.Join(dir, "yt_x_0_30_v1.mp4")
	video := []byte("video-bytes")
	require.NoError(t, os.WriteFile(videoPath, video, 0o644))
	sidecarPath := filepath.Join(dir, "yt_x_0_30_v1.txt")
	require.NoError(t, os.WriteFile(sidecarPath, []byte("transcript"), 0o644))

	req := youtubetypes.ClipDriveDeliveryRequest{
		SchemaVersion: youtubetypes.ClipDriveDeliverySchemaV1,
		ClipID:        "yt_x_0_30_v1",
		Bytes: youtubetypes.ClipDriveDeliveryBytes{
			SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			SizeBytes: int64(len(video)),
		},
		Source:   youtubetypes.ClipDriveDeliverySource{LocalPath: videoPath},
		Filename: "yt_x_0_30_v1.mp4",
		FolderID: "folder-video",
		Group:    "Celebrity Interviews",
		Subject:  "x",
		Subtitle: &youtubetypes.ClipDriveDeliverySidecar{
			LocalPath: sidecarPath,
			Filename:  "yt_x_0_30_v1.txt",
			FolderID:  "folder-subs",
			Group:     "youtube_subtitles",
			Subject:   "x",
		},
	}
	payload, err := json.Marshal(req)
	require.NoError(t, err)
	return req, string(payload)
}

func newDeferredClipHandler(t *testing.T) (pgmedia.OutboxHandler, *outboxTestPublisher, *outboxTestMutator) {
	t.Helper()
	pub := &outboxTestPublisher{}
	mut := &outboxTestMutator{}
	h, err := NewYouTubeClipDriveDeliveryHandler(pub, mut, zap.NewNop())
	require.NoError(t, err)
	return h, pub, mut
}

func deferredClaim(payload string) *pgmedia.OutboxClaim {
	return &pgmedia.OutboxClaim{Event: pgmedia.OutboxEvent{
		EventType:   pgmedia.EventClipDriveDeliveryRequested,
		AggregateID: "yt_x_0_30_v1",
		EventKey:    "youtube-drive:yt_x_0_30_v1:abc:v1",
		PayloadJSON: payload,
	}}
}

// TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar pins the whole deferred
// contract: the video and its transcript sidecar are published to their own
// folders with the SAME ConflictSkip policy the synchronous Step 8 used, the
// canonical Drive location is reconciled on the clip row, and the delivery
// status is flipped to completed.
func TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar(t *testing.T) {
	req, payload := youtubeClipDeliveryFixture(t)
	h, pub, mut := newDeferredClipHandler(t)

	require.NoError(t, h.Handle(context.Background(), deferredClaim(payload)))

	reqs := pub.all()
	require.Len(t, reqs, 2, "video + transcript sidecar are delivered by the same event")
	// The handler uploads the independent video and transcript artifacts
	// concurrently; assert their destinations by identity rather than relying
	// on goroutine scheduling to preserve a slice order.
	byFolder := make(map[string]delivery.PublishRequest, len(reqs))
	for _, published := range reqs {
		byFolder[published.DestinationFolderID] = published
	}
	videoRequest, ok := byFolder[req.FolderID]
	require.True(t, ok, "video must be published to its configured folder")
	require.Equal(t, req.Filename, videoRequest.Filename)
	require.Equal(t, req.Bytes.SHA256, videoRequest.ContentHash)
	require.Equal(t, req.Bytes.SizeBytes, videoRequest.SizeBytes)
	require.Equal(t, delivery.ConflictSkip, videoRequest.ConflictPolicy)
	subtitleRequest, ok := byFolder[req.Subtitle.FolderID]
	require.True(t, ok, "transcript sidecar must be published to its configured folder")
	require.Equal(t, req.Subtitle.Filename, subtitleRequest.Filename)

	require.Len(t, mut.reconciled, 1)
	require.Equal(t, req.ClipID, mut.reconciled[0].AssetID)
	require.Equal(t, "file-"+req.Filename, mut.reconciled[0].DriveFileID)
	require.Equal(t, req.Bytes.SHA256, mut.reconciled[0].ContentSHA256)
	require.Equal(t, req.Bytes.SizeBytes, mut.reconciled[0].FileSizeBytes)

	require.Len(t, mut.patches, 1)
	require.NotNil(t, mut.patches[0].MetadataPatchJSON)
	require.Contains(t, *mut.patches[0].MetadataPatchJSON, `"delivery_status":"completed"`)
	require.Contains(t, *mut.patches[0].MetadataPatchJSON, `"drive_file_id":"file-yt_x_0_30_v1.mp4"`)
}

// TestYouTubeClipDriveDelivery_FailsClosedOnChangedBytes pins the guard that
// makes the committed hash meaningful: a clip whose size no longer matches the
// intent is NEVER published under that identity.
func TestYouTubeClipDriveDelivery_FailsClosedOnChangedBytes(t *testing.T) {
	req, payload := youtubeClipDeliveryFixture(t)
	// Rewrite the video so its size differs from the committed size.
	require.NoError(t, os.WriteFile(req.Source.LocalPath, []byte("video-bytes-plus-extra"), 0o644))

	h, pub, mut := newDeferredClipHandler(t)
	err := h.Handle(context.Background(), deferredClaim(payload))
	require.Error(t, err)
	require.Contains(t, err.Error(), "clip size on disk")
	require.Empty(t, pub.all(), "nothing may be published when the bytes changed")
	require.Empty(t, mut.reconciled)
}

func TestYouTubeClipDriveDelivery_FailsClosedOnMissingBytes(t *testing.T) {
	req, payload := youtubeClipDeliveryFixture(t)
	require.NoError(t, os.Remove(req.Source.LocalPath))

	h, pub, _ := newDeferredClipHandler(t)
	err := h.Handle(context.Background(), deferredClaim(payload))
	require.Error(t, err)
	require.Empty(t, pub.all())
}

// flakyYouTubePublisher simulates Drive accepting/rejecting an upload while
// the outbox event itself remains retryable. The first call fails; subsequent
// calls succeed, as they would after the remote service recovers.
type flakyYouTubePublisher struct {
	calls atomic.Int32
}

func (p *flakyYouTubePublisher) Publish(_ context.Context, req delivery.PublishRequest) (*delivery.PublishResult, error) {
	if p.calls.Add(1) == 1 {
		return nil, errors.New("simulated Drive 503")
	}
	return &delivery.PublishResult{
		FileID:       "file-" + req.Filename,
		WebViewLink:  "https://drive.google.com/file/d/file-" + req.Filename + "/view",
		DownloadLink: "https://drive.google.com/uc?id=file-" + req.Filename,
	}, nil
}

func (p *flakyYouTubePublisher) ResolveFolder(_ context.Context, req delivery.PublishRequest) (string, error) {
	return req.DestinationFolderID, nil
}

// A delivery retry replays the durable intent after a transient upload error.
// The first attempt must not reconcile or mark completion; a later successful
// attempt completes the same event without re-running clip extraction.
func TestYouTubeClipDriveDelivery_RetryAfterTransientUploadFailure(t *testing.T) {
	_, payload := youtubeClipDeliveryFixture(t)
	pub := &flakyYouTubePublisher{}
	mut := &outboxTestMutator{}
	h, err := NewYouTubeClipDriveDeliveryHandler(pub, mut, zap.NewNop())
	require.NoError(t, err)
	claim := deferredClaim(payload)

	require.Error(t, h.Handle(context.Background(), claim), "transient Drive failure must leave the event retryable")
	require.Empty(t, mut.reconciled, "do not publish an incomplete delivery as ready")
	require.Empty(t, mut.patches, "do not mark delivery completed on failure")

	require.NoError(t, h.Handle(context.Background(), claim), "the same durable intent must succeed on retry")
	require.EqualValues(t, 4, pub.calls.Load(), "both idempotent objects are replayed after one upload failed")
	require.Len(t, mut.reconciled, 1)
	require.Len(t, mut.patches, 1)
	require.Contains(t, *mut.patches[0].MetadataPatchJSON, `"delivery_status":"completed"`)
}

// TestYouTubeClipDriveDelivery_RejectsIncompletePayload pins the fail-closed
// payload validation: an intent without a folder (or schema) can never upload
// into a guessed destination.
func TestYouTubeClipDriveDelivery_RejectsIncompletePayload(t *testing.T) {
	_, payload := youtubeClipDeliveryFixture(t)
	var req youtubetypes.ClipDriveDeliveryRequest
	require.NoError(t, json.Unmarshal([]byte(payload), &req))

	cases := map[string]func(*youtubetypes.ClipDriveDeliveryRequest){
		"missing folder": func(r *youtubetypes.ClipDriveDeliveryRequest) { r.FolderID = "" },
		"missing hash":   func(r *youtubetypes.ClipDriveDeliveryRequest) { r.Bytes.SHA256 = "" },
		"missing size":   func(r *youtubetypes.ClipDriveDeliveryRequest) { r.Bytes.SizeBytes = 0 },
		"missing path":   func(r *youtubetypes.ClipDriveDeliveryRequest) { r.Source.LocalPath = "" },
		"bad schema":     func(r *youtubetypes.ClipDriveDeliveryRequest) { r.SchemaVersion = "v2" },
		"broken sidecar": func(r *youtubetypes.ClipDriveDeliveryRequest) { r.Subtitle.FolderID = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			broken := req
			if req.Subtitle != nil {
				sidecar := *req.Subtitle
				broken.Subtitle = &sidecar
			}
			mutate(&broken)
			raw, err := json.Marshal(broken)
			require.NoError(t, err)

			h, pub, _ := newDeferredClipHandler(t)
			err = h.Handle(context.Background(), deferredClaim(string(raw)))
			require.Error(t, err)
			require.True(t, strings.Contains(err.Error(), "drive delivery"), "got %v", err)
			require.Empty(t, pub.all())
		})
	}
}

// TestYouTubeClipDriveDelivery_ReplaceOverwritesPreviousDriveFile pins RJ-02:
// a replace re-cut carries the pre-replace Drive identity, and the publisher
// overwrites THAT object in place instead of minting a second file under the
// new topic slug. Later replaces keep the same identity via the clipID
// idempotency key stamped at upload time.
func TestYouTubeClipDriveDelivery_ReplaceOverwritesPreviousDriveFile(t *testing.T) {
	req, _ := youtubeClipDeliveryFixture(t)
	req.PreviousDriveFileID = "drive-file-before-replace"
	payload, err := json.Marshal(req)
	require.NoError(t, err)

	h, pub, _ := newDeferredClipHandler(t)
	require.NoError(t, h.Handle(context.Background(), deferredClaim(string(payload))))

	reqs := pub.all()
	require.Len(t, reqs, 2)
	byFolder := make(map[string]delivery.PublishRequest, len(reqs))
	for _, published := range reqs {
		byFolder[published.DestinationFolderID] = published
	}
	video := byFolder[req.FolderID]
	require.Equal(t, "drive-file-before-replace", video.TargetFileID)
	require.Equal(t, delivery.ConflictOverwrite, video.ConflictPolicy)
	require.Equal(t, req.ClipID, video.IdempotencyKey)

	sidecar := byFolder[req.Subtitle.FolderID]
	require.Empty(t, sidecar.TargetFileID, "sidecar identity is independent of the video object")
	require.Equal(t, delivery.ConflictSkip, sidecar.ConflictPolicy)
}
