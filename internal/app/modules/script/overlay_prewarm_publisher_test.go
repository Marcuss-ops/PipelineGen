package script

import (
	"context"
	"errors"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

type overlayPrewarmTestPublisher struct {
	called bool
	err    error
}

func (p *overlayPrewarmTestPublisher) PublishOverlay(context.Context, scriptgen.OverlayPublicationSpec, *scriptgen.RenderArtifact) error {
	p.called = true
	return p.err
}

func TestPrewarmOverlayPublisherForwardsAfterSuccessfulPublication(t *testing.T) {
	next := &overlayPrewarmTestPublisher{}
	var gotRunID, gotSHA string
	publisher := NewPrewarmOverlayPublisher(next, func(_ context.Context, runID string, artifact scriptgen.RenderArtifact) {
		gotRunID, gotSHA = runID, artifact.SHA256
	})
	artifact := &scriptgen.RenderArtifact{SHA256: "abc123", SizeBytes: 10, URL: "https://example.test/overlay.mp4"}
	if err := publisher.PublishOverlay(context.Background(), scriptgen.OverlayPublicationSpec{JobID: "job-1"}, artifact); err != nil {
		t.Fatalf("PublishOverlay: %v", err)
	}
	if !next.called || gotRunID != "job-1" || gotSHA != "abc123" {
		t.Fatalf("prewarm forward = called=%t run=%q sha=%q", next.called, gotRunID, gotSHA)
	}
}

func TestPrewarmOverlayPublisherDoesNotForwardAFailedPublication(t *testing.T) {
	next := &overlayPrewarmTestPublisher{err: errors.New("drive down")}
	warmed := false
	publisher := NewPrewarmOverlayPublisher(next, func(context.Context, string, scriptgen.RenderArtifact) {
		warmed = true
	})
	err := publisher.PublishOverlay(context.Background(), scriptgen.OverlayPublicationSpec{JobID: "job-2"}, &scriptgen.RenderArtifact{SHA256: "abc", SizeBytes: 1, URL: "https://example.test/a.mp4"})
	if err == nil {
		t.Fatal("publication error was swallowed")
	}
	if warmed {
		t.Fatal("prewarm forward ran after a failed publication")
	}
}
