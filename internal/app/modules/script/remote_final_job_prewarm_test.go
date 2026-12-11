package script

import (
	"context"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestBuildFinalJobPrewarmItemsIgnoresNothingWhenNoSourcesExist(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	items := adapter.buildFinalJobPrewarmItems(context.Background(), scriptgen.GenerateRequest{FinalJob: true})
	if len(items) != 0 {
		t.Fatalf("prewarm items = %+v, want none", items)
	}
}

func TestPrewarmOverlayArtifactRequiresWorkerPin(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_WORKER_ID", "")
	adapter := &RemoteFinalJobAdapter{}
	// No client is configured; the gate must return before touching the
	// network. The test proves there is no panic and no batcher creation.
	adapter.PrewarmOverlayArtifact(context.Background(), "run-1", scriptgen.RenderArtifact{
		SHA256:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SizeBytes: 10, URL: "https://example.test/overlay.mp4",
	})
	if adapter.prewarmRuns != nil {
		t.Fatal("prewarm batcher was created without a client")
	}
}
