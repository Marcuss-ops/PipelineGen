package renderinggen

import (
	"testing"

	renderqueue "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	queueclient "github.com/Marcuss-ops/RenderingGen/queue/client"
)

// mustScriptArtifact fails the test when a structural sidecar cannot be
// projected. Test fixtures always marshal, so an error here is a regression,
// never a tolerated absence.
func mustScriptArtifact(t *testing.T, in *queueclient.Artifact) *renderqueue.RenderArtifact {
	t.Helper()
	out, err := toScriptArtifact(in)
	if err != nil {
		t.Fatalf("toScriptArtifact: %v", err)
	}
	return out
}

func mustScriptJob(t *testing.T, job queueclient.Job) renderqueue.RenderQueueJob {
	t.Helper()
	out, err := toScriptJob(job)
	if err != nil {
		t.Fatalf("toScriptJob: %v", err)
	}
	return out
}
