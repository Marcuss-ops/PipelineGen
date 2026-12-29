package vidrush

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestBindSemanticPersonImagesReconcilesExactPeopleFromCatalog(t *testing.T) {
	repo := newIntegrationEntityImageCatalog()
	seedVerifiedPortraitCatalog(t, repo, "Maria De Filippi", 2)
	seedVerifiedPortraitCatalog(t, repo, "Maurizio Costanzo", 2)
	seedVerifiedPortraitCatalog(t, repo, "Fascino PGT", 2)
	result := &contract.GenerateResult{
		SourceLanguage: "it",
		Scenes: []contract.Scene{
			{ID: "scene-maria", Text: map[contract.Language]string{"it": "Maria De Filippi nasce a Milano."}},
			{ID: "scene-costanzo", Text: map[contract.Language]string{"it": "Maurizio Costanzo le propone una collaborazione."}},
			{ID: "scene-fascino", Text: map[contract.Language]string{"it": "Fascino PGT, la società legata ai programmi."}},
		},
		SemanticProductionPlan: &contract.SemanticProductionPlan{
			Identity: []generationcontract.SemanticPlannedIdentity{
				{ID: "person-maria", Surface: "Maria De Filippi", Kind: "PERSON", Media: true},
				{ID: "person-costanzo", Surface: "Maurizio Costanzo", Kind: "PERSON", Media: true},
				{ID: "person-fascino", Surface: "Fascino PGT", Kind: "PERSON", Media: true},
			},
			Units: []generationcontract.SemanticProductionUnit{
				{Recipe: "entity_card", SceneID: "scene-maria", SceneIDs: []string{"scene-maria"}, EntityIDs: []string{"person-maria"}},
				{Recipe: "entity_card", SceneID: "scene-costanzo", SceneIDs: []string{"scene-costanzo"}, EntityIDs: []string{"person-costanzo"}},
				{Recipe: "entity_card", SceneID: "scene-fascino", SceneIDs: []string{"scene-fascino"}, EntityIDs: []string{"person-fascino"}},
			},
		},
	}
	processor := NewVidRushMaterializationProcessorWithCatalog(nil, nil, nil, repo)
	bound, err := processor.BindSemanticPersonImages(context.Background(), result)
	if err != nil {
		t.Fatalf("BindSemanticPersonImages: %v", err)
	}
	if bound != 2 {
		t.Fatalf("bindings = %d, want Maria and Costanzo only", bound)
	}
	for i := 0; i < 2; i++ {
		if len(result.Scenes[i].Annotations.PrimaryEntities) != 1 || result.Scenes[i].Annotations.PrimaryEntities[0].Image == nil || result.Scenes[i].Annotations.PrimaryEntities[0].Image.SHA256 == "" {
			t.Fatalf("scene %q did not receive a verified catalog portrait: %+v", result.Scenes[i].ID, result.Scenes[i].Annotations)
		}
	}
	if annotations := result.Scenes[2].Annotations; annotations != nil && len(annotations.PrimaryEntities) != 0 {
		t.Fatalf("organization was promoted to a person: %+v", annotations.PrimaryEntities)
	}
}

func semanticPlanSpec(binding *scriptpkg.EntityImageBinding) scriptpkg.SpecSceneOutput {
	return scriptpkg.SpecSceneOutput{Version: 1, Scenes: []scriptpkg.SpecScene{{
		ID: "scene-garlasco", SegmentID: "scene-garlasco", Index: 0,
		Text: "Alberto Garlasco parlò del caso.",
		Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			ID: "entity-garlasco", Text: "Alberto Garlasco", CanonicalName: "Alberto Garlasco", Type: "PERSON", Image: binding,
		}}},
	}}}
}

// TestProjectEntityImageBindingsKeepsPlanBindingWithoutSegment pins the
// consumption contract of the semantic production plan: when the media stage
// produced no segment at all, the verified plan hit must survive. Resetting it
// to not_found is what made a resolved, content-addressed search invisible to
// the overlay.
func TestProjectEntityImageBindingsKeepsPlanBindingWithoutSegment(t *testing.T) {
	planBinding := &scriptpkg.EntityImageBinding{
		Status: "bound", AssetID: "asset-garlasco", SHA256: strings.Repeat("a", 64),
		PreviewURL: "https://upload.wikimedia.org/garlasco.jpg", Source: "wikimedia_commons",
	}
	out := projectEntityImageBindings(semanticPlanSpec(planBinding), nil, entityImagePolicyForTest())
	got := out.Scenes[0].Annotations.PrimaryEntities[0].Image
	if got == nil || got.Status != "bound" || got.AssetID != "asset-garlasco" || got.SHA256 != planBinding.SHA256 ||
		got.PreviewURL != planBinding.PreviewURL || got.Source != "wikimedia_commons" {
		t.Fatalf("binding = %+v, want the verified plan binding preserved", got)
	}
}

// TestProjectEntityImageBindingsKeepsPlanBindingWhenSegmentHasNoCandidate
// covers the more common shape: the segment exists but its fan-out found no
// usable portrait. Coverage stays with the planner instead of regressing to
// not_found.
func TestProjectEntityImageBindingsKeepsPlanBindingWhenSegmentHasNoCandidate(t *testing.T) {
	planBinding := &scriptpkg.EntityImageBinding{
		Status: "bound", AssetID: "asset-garlasco", SHA256: strings.Repeat("a", 64),
		PreviewURL: "https://upload.wikimedia.org/garlasco.jpg", Source: "wikimedia_commons",
	}
	segments := []scriptpkg.VidRushSegmentResult{{
		SegmentID: "scene-garlasco", SceneID: "scene-garlasco",
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
			readyEntityImageCandidate("asset-other", "Chiara Poggi", "Chiara Poggi"),
		}},
	}}
	out := projectEntityImageBindings(semanticPlanSpec(planBinding), segments, entityImagePolicyForTest())
	got := out.Scenes[0].Annotations.PrimaryEntities[0].Image
	if got == nil || got.Status != "bound" || got.AssetID != "asset-garlasco" || got.SHA256 != planBinding.SHA256 {
		t.Fatalf("binding = %+v, want the verified plan binding preserved over a wrong-identity candidate", got)
	}
}

// TestProjectEntityImageBindingsKeepsUnusedSemanticPlanVariant pins the
// precedence for a unique, verified catalog assignment: it stays attached to
// its occurrence even when media fan-out also returns a candidate.
func TestProjectEntityImageBindingsKeepsUnusedSemanticPlanVariant(t *testing.T) {
	planBinding := &scriptpkg.EntityImageBinding{
		Status: "bound", AssetID: "asset-plan", SHA256: strings.Repeat("a", 64),
		PreviewURL: "https://upload.wikimedia.org/plan.jpg",
	}
	segments := []scriptpkg.VidRushSegmentResult{{
		SegmentID: "scene-garlasco", SceneID: "scene-garlasco",
		Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
			readyEntityImageCandidate("asset-media", "Alberto Garlasco", "Alberto Garlasco"),
		}},
	}}
	out := projectEntityImageBindings(semanticPlanSpec(planBinding), segments, entityImagePolicyForTest())
	got := out.Scenes[0].Annotations.PrimaryEntities[0].Image
	if got == nil || got.Status != "bound" || got.AssetID != "asset-plan" || got.SHA256 != planBinding.SHA256 {
		t.Fatalf("binding = %+v, want the unused verified plan variant preserved", got)
	}
}

// TestProjectEntityImageBindingsPreservesRotatedSemanticCatalogVariants makes
// the per-scene contract explicit: the semantic catalog pass can rotate a
// verified portrait per occurrence, while each media segment still carries
// the same top-ranked provider candidate. Projection must retain all unique
// catalog assignments instead of flattening them back to one photo.
func TestProjectEntityImageBindingsPreservesRotatedSemanticCatalogVariants(t *testing.T) {
	const person = "Maria De Filippi"
	var spec scriptpkg.SpecSceneOutput
	var segments []scriptpkg.VidRushSegmentResult
	for i := 0; i < 4; i++ {
		sceneID := fmt.Sprintf("scene-maria-%d", i+1)
		sha := strings.Repeat(string(rune('a'+i)), 64)
		binding := &scriptpkg.EntityImageBinding{Status: "bound", AssetID: fmt.Sprintf("catalog-%d", i+1), SHA256: sha}
		spec.Scenes = append(spec.Scenes, scriptpkg.SpecScene{
			ID: sceneID, SegmentID: sceneID, Index: i,
			Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
				Text: person, CanonicalName: person, Type: "PERSON", Image: binding,
			}}},
		})
		segments = append(segments, scriptpkg.VidRushSegmentResult{
			SegmentID: sceneID, SceneID: sceneID,
			Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{
				readyEntityImageCandidate("provider-top-ranked", person, person),
			}},
		})
	}

	out := projectEntityImageBindingsForRun(spec, segments, entityImagePolicyForTest(), "maria-rotation")
	seen := make(map[string]struct{}, len(out.Scenes))
	for _, scene := range out.Scenes {
		got := scene.Annotations.PrimaryEntities[0].Image
		if got == nil || got.Status != "bound" || !strings.HasPrefix(got.AssetID, "catalog-") {
			t.Fatalf("scene %q binding = %+v, want its semantic catalog assignment", scene.ID, got)
		}
		if _, duplicate := seen[got.SHA256]; duplicate {
			t.Fatalf("scene %q reused catalog digest %s", scene.ID, got.SHA256)
		}
		seen[got.SHA256] = struct{}{}
	}
}

// TestProjectEntityImageBindingsDoesNotPreserveUnhashedBinding guards the
// admission rule: a URL-only or unresolved binding cannot become a card asset,
// so the media stage still reports not_found.
func TestProjectEntityImageBindingsDoesNotPreserveUnhashedBinding(t *testing.T) {
	unhashed := &scriptpkg.EntityImageBinding{Status: "bound", PreviewURL: "https://upload.wikimedia.org/x.jpg"}
	out := projectEntityImageBindings(semanticPlanSpec(unhashed), nil, entityImagePolicyForTest())
	if got := out.Scenes[0].Annotations.PrimaryEntities[0].Image; got == nil || got.Status != "not_found" {
		t.Fatalf("binding = %+v, want not_found for an unhashed binding", got)
	}
}

// TestProjectEntityImageBindingsPerSceneReusesOnePortrait pins the Kaufmann
// failure mode: scope=per_scene must not require a distinct photograph of the
// same person in every scene. One verified portrait is reused across
// occurrences; the budget counts unique images, not scene count.
func TestProjectEntityImageBindingsPerSceneReusesOnePortrait(t *testing.T) {
	spec := scriptpkg.SpecSceneOutput{Version: 1, Scenes: []scriptpkg.SpecScene{
		{ID: "scene-1", SegmentID: "scene-1", Index: 0, Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			CanonicalName: "Anastasia Trofimova", Text: "Anastasia Trofimova", Type: "PERSON",
		}}}},
		{ID: "scene-2", SegmentID: "scene-2", Index: 1, Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			CanonicalName: "Anastasia Trofimova", Text: "Anastasia Trofimova", Type: "PERSON",
		}}}},
	}}
	portrait := readyEntityImageCandidate("portrait-anastasia", "Anastasia Trofimova", "Anastasia Trofimova")
	segments := []scriptpkg.VidRushSegmentResult{
		{SegmentID: "scene-1", SceneID: "scene-1", Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{portrait}}},
		{SegmentID: "scene-2", SceneID: "scene-2", Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{portrait}}},
	}
	policy := entityImagePolicyForTest()
	policy.Scope = "per_scene"
	out := projectEntityImageBindings(spec, segments, policy)
	for i, scene := range out.Scenes {
		got := scene.Annotations.PrimaryEntities[0].Image
		if got == nil || got.Status != "resolved" || got.AssetID != "portrait-anastasia" {
			t.Fatalf("scene %d binding = %+v, want the single verified portrait reused", i, got)
		}
	}
}
