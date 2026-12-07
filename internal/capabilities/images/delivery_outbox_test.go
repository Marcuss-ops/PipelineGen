package images

import (
	"context"
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"go.uber.org/zap"
)

type recordingImageDeliveryRepo struct {
	updates []imageDeliveryUpdate
	err     error
}

type imageDeliveryUpdate struct {
	assetID, fileID, driveLink, downloadLink, status string
}

func (r *recordingImageDeliveryRepo) UpdateDriveDelivery(_ context.Context, assetID, fileID, driveLink, downloadLink, status string) error {
	r.updates = append(r.updates, imageDeliveryUpdate{assetID, fileID, driveLink, downloadLink, status})
	return r.err
}

type imageDeliveryPublisher struct {
	result      *delivery.PublishResult
	err         error
	calls       int
	lastRequest delivery.PublishRequest
}

func (p *imageDeliveryPublisher) Publish(_ context.Context, req delivery.PublishRequest) (*delivery.PublishResult, error) {
	p.calls++
	p.lastRequest = req
	return p.result, p.err
}

func (p *imageDeliveryPublisher) ResolveFolder(context.Context, delivery.PublishRequest) (string, error) {
	return "", nil
}

func TestImageDriveDeliveryHandler_SuccessPersistsProjection(t *testing.T) {
	repo := &recordingImageDeliveryRepo{}
	publisher := &imageDeliveryPublisher{result: &delivery.PublishResult{
		FileID:       "drive-123",
		WebViewLink:  "https://drive.google.com/file/d/drive-123/view",
		DownloadLink: "https://drive.google.com/uc?id=drive-123",
	}}
	handler, err := NewImageDriveDeliveryHandler(repo, publisher, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	err = handler.HandlePayload(context.Background(), `{
		"asset_id":"asset-123","content_hash":"hash-123","local_path":"/tmp/image.jpg",
		"filename":"image.jpg","destination_folder_id":"images-root","source_version":1
	}`)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if publisher.calls != 1 {
		t.Fatalf("publisher calls = %d, want 1", publisher.calls)
	}
	if len(repo.updates) != 1 {
		t.Fatalf("projection updates = %d, want 1", len(repo.updates))
	}
	got := repo.updates[0]
	if got.assetID != "asset-123" || got.fileID != "drive-123" || got.driveLink == "" || got.downloadLink == "" || got.status != "ready" {
		t.Fatalf("projection = %#v, want successful Drive identity and ready status", got)
	}
}

func TestImageDriveDeliveryHandler_PublishFailureIsRetryableAndRecordsFailure(t *testing.T) {
	repo := &recordingImageDeliveryRepo{}
	publisher := &imageDeliveryPublisher{err: errors.New("Drive unavailable")}
	handler, err := NewImageDriveDeliveryHandler(repo, publisher, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	err = handler.HandlePayload(context.Background(), `{
		"asset_id":"asset-123","content_hash":"hash-123","local_path":"/tmp/image.jpg",
		"filename":"image.jpg","destination_folder_id":"images-root","source_version":1
	}`)
	if err == nil {
		t.Fatal("publish failure must be returned so the outbox retries")
	}
	if len(repo.updates) != 1 {
		t.Fatalf("failure projections = %d, want 1", len(repo.updates))
	}
	got := repo.updates[0]
	if got.fileID != "" || got.driveLink != "" || got.downloadLink != "" || got.status != "delivery_failed: Drive unavailable" {
		t.Fatalf("failure projection = %#v, want explicit retryable failure without Drive identity", got)
	}
}

func TestImageDriveDeliveryHandler_AllowsRegistryResolvedDestination(t *testing.T) {
	repo := &recordingImageDeliveryRepo{}
	publisher := &imageDeliveryPublisher{result: &delivery.PublishResult{FileID: "drive-123"}}
	handler, err := NewImageDriveDeliveryHandler(repo, publisher, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	err = handler.HandlePayload(context.Background(), `{
		"asset_id":"asset-123","content_hash":"hash-123","local_path":"/tmp/image.jpg"
	}`)
	if err != nil {
		t.Fatalf("registry-resolved destination should be accepted: %v", err)
	}
	if publisher.calls != 1 || len(repo.updates) != 1 {
		t.Fatalf("expected one post-commit publish and projection: publisher=%d updates=%d", publisher.calls, len(repo.updates))
	}
}

// TestImageDriveDeliveryHandler_ArchivesIntoTheLibrarySubpath pins the child
// path of the entity-image archive: the asynchronous worker must create
// <images root>/<canonical entity slug>, the same layout the synchronous
// publisher produced, or the library fragments into one folder per upload.
func TestImageDriveDeliveryHandler_ArchivesIntoTheLibrarySubpath(t *testing.T) {
	repo := &recordingImageDeliveryRepo{}
	publisher := &imageDeliveryPublisher{result: &delivery.PublishResult{FileID: "drive-456"}}
	handler, err := NewImageDriveDeliveryHandler(repo, publisher, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}

	err = handler.HandlePayload(context.Background(), `{
		"asset_id":"asset-456","content_hash":"hash-456","local_path":"/data/cas/aa/bb/hash-456",
		"filename":"michael-jordan.jpg","destination_folder_id":"images-root",
		"destination_subpath":["michael-jordan"],"subject":"Michael Jordan","source_version":1
	}`)
	if err != nil {
		t.Fatalf("HandlePayload: %v", err)
	}
	if got := publisher.lastRequest.DestinationSubpath; len(got) != 1 || got[0] != "michael-jordan" {
		t.Fatalf("destination subpath = %#v, want [michael-jordan]", got)
	}
	if publisher.lastRequest.DestinationFolderID != "images-root" {
		t.Fatalf("destination folder = %q, want images-root", publisher.lastRequest.DestinationFolderID)
	}
	if publisher.lastRequest.Destination != delivery.DestinationImage {
		t.Fatalf("destination = %q, want the image destination", publisher.lastRequest.Destination)
	}
}

// TestImageDriveArchiveEventKeyIsStableAcrossRetries pins the outbox
// idempotency contract the archive relies on: a retried or restarted producer
// computes the same key for the same bytes, so ON CONFLICT suppresses the
// duplicate instead of uploading the file twice.
func TestImageDriveArchiveEventKeyIsStableAcrossRetries(t *testing.T) {
	hash := "2c5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526"
	want := "image-drive-archive:" + hash + ":michael-jordan"
	if got := ImageDriveArchiveEventKey(hash, []string{"michael-jordan"}); got != want {
		t.Fatalf("event key = %q, want %q", got, want)
	}
	if got := ImageDriveArchiveEventKey("sha256:"+hash, []string{"michael-jordan"}); got != want {
		t.Fatalf("prefixed hash must resolve to the same key, got %q", got)
	}
}
