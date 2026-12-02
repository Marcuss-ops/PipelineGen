package scriptgeneration

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestNeedsSemanticEmbeddingsOnlyForClusteringConsumers(t *testing.T) {
	disabled := map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryBullets: scriptpkg.ToggleDisabled,
		scriptpkg.OverlayCategoryCharts:  scriptpkg.ToggleDisabled,
		scriptpkg.OverlayCategoryRecaps:  scriptpkg.ToggleDisabled,
		scriptpkg.OverlayCategoryQuotes:  scriptpkg.ToggleDisabled,
	}
	cases := []struct {
		name string
		req  contract.GenerateRequest
		want bool
	}{
		{
			name: "all clustering consumers disabled",
			req:  contract.GenerateRequest{OverlayCategories: disabled, DisableEditorialOverlays: true},
			want: false,
		},
		{
			name: "bullets explicitly enabled",
			req: contract.GenerateRequest{OverlayCategories: map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
				scriptpkg.OverlayCategoryBullets: scriptpkg.ToggleEnabled,
				scriptpkg.OverlayCategoryCharts:  scriptpkg.ToggleDisabled,
				scriptpkg.OverlayCategoryRecaps:  scriptpkg.ToggleDisabled,
				scriptpkg.OverlayCategoryQuotes:  scriptpkg.ToggleDisabled,
			}},
			want: true,
		},
		{
			name: "unset categories preserve the semantic default",
			req:  contract.GenerateRequest{},
			want: true,
		},
		{
			name: "chapter overlay needs segmentation",
			req: contract.GenerateRequest{
				OverlayCategories: disabled,
				ChapterOverlay:    &scriptpkg.ChapterOverlaySpec{},
			},
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsSemanticEmbeddings(tc.req); got != tc.want {
				t.Fatalf("needsSemanticEmbeddings() = %v, want %v", got, tc.want)
			}
		})
	}
}
