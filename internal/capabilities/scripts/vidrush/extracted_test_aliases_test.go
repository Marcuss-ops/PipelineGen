package vidrush

import (
	"context"
	"net/http"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/entityimages"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/vidrush/fanout"
)

// Test-only access to the unexported helpers that moved to the leaf
// subpackages (test files do not count toward the production LOC budget).
func normalizeVidRushImagePolicy(policy VidRushImagePolicy) VidRushImagePolicy {
	return entityimages.NormalizeVidRushImagePolicy(policy)
}

func newVidRushImageRequest(ctx context.Context, rawURL, sourcePageURL string) (*http.Request, error) {
	return entityimages.NewVidRushImageRequest(ctx, rawURL, sourcePageURL)
}

const vidRushImageUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

func isCASContentAddressPath(path string) bool { return entityimages.IsCASContentAddressPath(path) }

func clampMaterializationWorkers(requested int) int {
	return fanout.ClampMaterializationWorkers(requested)
}
