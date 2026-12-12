package vidrush

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestRunScopedEntityImagesIncludesConcreteProviderNames(t *testing.T) {
	got := runScopedEntityImageCandidates([]scriptpkg.VidRushSegmentResult{{
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
			{AssetID: "ddg-1", Provider: "duckduckgo"},
			{AssetID: "wiki-1", Provider: "wikimedia_commons"},
			{AssetID: "other-1", Provider: "youtube"},
		}},
	}})
	if len(got) != 2 {
		t.Fatalf("run-scoped entity pool contains %d candidates, want 2: %+v", len(got), got)
	}
}
