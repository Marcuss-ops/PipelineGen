package vidrush

import (
	"fmt"
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestEntityImageCatalogPoolTargetRespectsMaxPerEntity(t *testing.T) {
	cases := []struct {
		limit, maxPerEntity, want int
	}{
		{limit: 10, maxPerEntity: 5, want: 5},
		{limit: 10, maxPerEntity: 0, want: 4},
		{limit: 5, maxPerEntity: 5, want: 5},
		{limit: 3, maxPerEntity: 5, want: 3},
		{limit: 1, maxPerEntity: 5, want: 1},
	}
	for _, tc := range cases {
		if got := entityImageCatalogPoolTarget(tc.limit, tc.maxPerEntity); got != tc.want {
			t.Fatalf("entityImageCatalogPoolTarget(%d, %d) = %d, want %d", tc.limit, tc.maxPerEntity, got, tc.want)
		}
	}
}

func TestProjectEntityImageBindingsUsesRunScopedPoolAcrossThirteenScenes(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Version: 1}
	segments := make([]scriptpkg.VidRushSegmentResult, 0, 13)
	for i := 0; i < 13; i++ {
		sceneID := fmt.Sprintf("scene-%02d", i+1)
		spec.Scenes = append(spec.Scenes, scriptpkg.SpecScene{
			ID: sceneID, SegmentID: sceneID, Index: i,
			Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
				Text: "Belén Rodríguez", CanonicalName: "Belén Rodríguez", Type: "PERSON",
				CanonicalEntityID: "person:belen-rodriguez",
			}}},
		})
		segment := scriptpkg.VidRushSegmentResult{SegmentID: sceneID, SceneID: sceneID, Position: i}
		if i == 0 {
			for variant := 0; variant < 5; variant++ {
				segment.Assets.Candidates = append(segment.Assets.Candidates,
					readyEntityImageCandidate(fmt.Sprintf("belen-%d", variant), "Belén Rodríguez", "Belén Rodríguez"))
			}
		}
		segments = append(segments, segment)
	}
	policy := mediadomain.EntityImagePolicy{
		Enabled: true, EntityTypes: []string{"PERSON"}, MaxPerEntity: 5,
		Scope: "per_scene", MaxImageOverlays: 20,
	}
	got := projectEntityImageBindings(spec, segments, policy)
	if len(got.Scenes) != 13 {
		t.Fatalf("scenes = %d, want 13", len(got.Scenes))
	}
	assets := make(map[string]struct{})
	resolved := 0
	for i := range got.Scenes {
		image := got.Scenes[i].Annotations.PrimaryEntities[0].Image
		if image != nil && image.Status == "resolved" {
			resolved++
			if image.AssetID != "" {
				assets[image.AssetID] = struct{}{}
			}
		}
	}
	if resolved != 13 {
		t.Fatalf("resolved scenes = %d, want 13", resolved)
	}
	if len(assets) != 5 {
		t.Fatalf("distinct assets = %d, want the five verified variants", len(assets))
	}
}
