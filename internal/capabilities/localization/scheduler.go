package localization

import "context"

type RenderFunc func(ctx context.Context, plan LocalizedClipPlan) (LocalizedClipArtifact, error)

type TaskResult struct {
	Priority int
	Artifact LocalizedClipArtifact
	Err      error
}
