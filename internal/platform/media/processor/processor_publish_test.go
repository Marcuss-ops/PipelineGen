package processor

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/delivery"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"go.uber.org/zap"
)

type capturePublishDestination struct {
	request delivery.PublishRequest
	calls   int
}

func (p *capturePublishDestination) Publish(_ context.Context, req delivery.PublishRequest) (*delivery.PublishResult, error) {
	p.request = req
	p.calls++
	return &delivery.PublishResult{FileID: "drive-file-new", WebViewLink: "https://drive.google.com/file/d/drive-file-new/view", DownloadLink: "https://drive.google.com/uc?id=drive-file-new", Destination: req.Destination}, nil
}

func (p *capturePublishDestination) ResolveFolder(context.Context, delivery.PublishRequest) (string, error) {
	return "folder", nil
}

func TestPublishProcessedAssetUsesDestinationWithoutLegacyFolderID(t *testing.T) {
	publisher := &capturePublishDestination{}
	processor := &Processor{publisher: publisher, log: zap.NewNop()}
	input := &detail.ProcessInput{
		ID: "youtube-clip", Name: "clip", Destination: string(delivery.DestinationYouTubeClip),
		Group: "channel", Subject: "video", Filename: "clip.mp4",
	}
	result := &detail.ProcessResult{Filename: "clip.mp4"}
	processor.publishProcessedAsset(context.Background(), input, result, "/tmp/clip.mp4")
	if publisher.calls != 1 {
		t.Fatalf("Publisher.Publish called %d times, want 1 for an explicit destination", publisher.calls)
	}
	if publisher.request.Destination != delivery.DestinationYouTubeClip {
		t.Fatalf("destination = %q, want %q", publisher.request.Destination, delivery.DestinationYouTubeClip)
	}
	if result.DriveFileID != "drive-file-new" {
		t.Fatalf("published Drive file id = %q", result.DriveFileID)
	}
}
