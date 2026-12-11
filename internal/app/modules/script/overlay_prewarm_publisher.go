package script

// overlay_prewarm_publisher.go streams certified overlay renders into the
// run's cache-only prewarm batch as they are published. It decorates the
// canonical publisher and never changes its contract: a prewarm failure is not
// a publication failure, and the bytes are only offered after the publisher
// has made them durable.

import (
	"context"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

// PrewarmOverlayArtifactFunc forwards one artifact to the run prewarmer. The
// adapter implementation is non-blocking: it only enqueues into the batcher.
type PrewarmOverlayArtifactFunc func(context.Context, string, scriptgen.RenderArtifact)

// PrewarmOverlayPublisher decorates the canonical overlay publisher. The
// wrapped publisher stays authoritative for Drive/ObjectStore durability.
type PrewarmOverlayPublisher struct {
	next scriptgen.OverlayArtifactPublisher
	warm PrewarmOverlayArtifactFunc
}

// NewPrewarmOverlayPublisher wraps next. A nil next is returned unchanged so a
// deployment without a publisher keeps its previous behaviour.
func NewPrewarmOverlayPublisher(next scriptgen.OverlayArtifactPublisher, warm PrewarmOverlayArtifactFunc) scriptgen.OverlayArtifactPublisher {
	if next == nil || warm == nil {
		return next
	}
	return &PrewarmOverlayPublisher{next: next, warm: warm}
}

func (p *PrewarmOverlayPublisher) PublishOverlay(ctx context.Context, spec scriptgen.OverlayPublicationSpec, artifact *scriptgen.RenderArtifact) error {
	if err := p.next.PublishOverlay(ctx, spec, artifact); err != nil {
		return err
	}
	if artifact == nil || strings.TrimSpace(artifact.SHA256) == "" || strings.TrimSpace(artifact.URL) == "" || artifact.SizeBytes <= 0 {
		return nil
	}
	runID := strings.TrimSpace(spec.JobID)
	if runID == "" {
		runID = strings.TrimSpace(spec.ResultJobID)
	}
	p.warm(ctx, runID, *artifact)
	return nil
}
