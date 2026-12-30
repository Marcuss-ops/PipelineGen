package vidrush

import (
	"fmt"
	"strings"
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

func TestFindEntityImageCandidateExcludesDuplicateContentHashes(t *testing.T) {
	first := readyEntityImageCandidate("catalog-row-a", "Belén Rodríguez", "Belén Rodríguez")
	duplicate := readyEntityImageCandidate("catalog-row-b", "Belén Rodríguez", "Belén Rodríguez")
	second := readyEntityImageCandidate("catalog-row-c", "Belén Rodríguez", "Belén Rodríguez")
	first.ContentSHA256 = strings.Repeat("a", 64)
	duplicate.ContentSHA256 = strings.Repeat("a", 64)
	second.ContentSHA256 = strings.Repeat("b", 64)
	entity := scriptpkg.AnnotatedEntity{CanonicalName: "Belén Rodríguez", Type: "PERSON"}
	segment := scriptpkg.VidRushSegmentResult{}
	segment.Assets.Candidates = []scriptpkg.SegmentAssetCandidate{first, duplicate, second}
	selected, ok := findEntityImageCandidateFrom(entity, segment, "scene-a", nil)
	if !ok {
		t.Fatal("first candidate selection failed")
	}
	used := map[string]struct{}{entityImageDiversityKey(selected): {}}
	alternate, ok := findEntityImageCandidateFrom(entity, segment, "scene-b", used)
	if !ok {
		t.Fatal("no distinct-content candidate selected")
	}
	if entityImageDiversityKey(selected) == entityImageDiversityKey(alternate) {
		t.Fatalf("candidate IDs hid a duplicate content hash: %q then %q", selected.ContentSHA256, alternate.ContentSHA256)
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

func TestProjectEntityImageBindingsKeepsDistinctSemanticCatalogVariants(t *testing.T) {
	const entityID = "person:maria-de-filippi"
	spec := scriptpkg.SpecSceneOutput{Version: 1}
	segments := make([]scriptpkg.VidRushSegmentResult, 3)
	for i := 0; i < 3; i++ {
		sceneID := fmt.Sprintf("scene-%02d", i+1)
		sha := fmt.Sprintf("%064x", i+10)
		spec.Scenes = append(spec.Scenes, scriptpkg.SpecScene{
			ID: sceneID, SegmentID: sceneID, Index: i,
			Text: "Maria De Filippi conduce il programma.",
			Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
				Text: "Maria De Filippi", CanonicalName: "Maria De Filippi", Type: "PERSON",
				CanonicalEntityID: entityID,
				Image:             &scriptpkg.EntityImageBinding{Status: "bound", AssetID: fmt.Sprintf("catalog-%d", i), SHA256: sha, Source: "wikimedia_commons"},
			}}},
		})
		segments[i] = scriptpkg.VidRushSegmentResult{SegmentID: sceneID, SceneID: sceneID, Position: i}
	}
	// The media fan-out exposes only the top catalog row. Semantic binding has
	// already selected three verified, distinct catalog variants for the scenes.
	segments[0].Assets.Candidates = []scriptpkg.SegmentAssetCandidate{
		readyEntityImageCandidate("catalog-0", "Maria De Filippi", "Maria De Filippi"),
	}
	segments[0].Assets.Candidates[0].ContentSHA256 = spec.Scenes[0].Annotations.PrimaryEntities[0].Image.SHA256

	policy := mediadomain.EntityImagePolicy{Enabled: true, EntityTypes: []string{"PERSON"}, MaxPerEntity: 3, Scope: "per_scene", MaxImageOverlays: 20}
	got := projectEntityImageBindingsForRun(spec, segments, policy, "maria-run")
	seen := make(map[string]struct{})
	for _, scene := range got.Scenes {
		image := scene.Annotations.PrimaryEntities[0].Image
		if image == nil || image.Status == "not_found" || image.SHA256 == "" {
			t.Fatalf("scene %s lost its verified catalog image: %+v", scene.ID, image)
		}
		seen[image.SHA256] = struct{}{}
	}
	if len(seen) != 3 {
		t.Fatalf("distinct catalog images = %d, want 3; bindings=%+v", len(seen), got.Scenes)
	}
}
