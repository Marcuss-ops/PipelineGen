package scriptgeneration

import (
	"strings"
	"testing"

	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func semanticBindingResult(binding *scriptpkg.EntityImageBinding) *GenerateResult {
	return &GenerateResult{
		Scenes: []Scene{{
			ID: "scene-1",
			Annotations: &scriptpkg.SceneAnnotations{Language: "it", PrimaryEntities: []scriptpkg.AnnotatedEntity{{
				Text: "Alberto Garlasco", CanonicalName: "Alberto Garlasco", Type: "PERSON", Image: binding,
			}}},
		}},
		SemanticProductionPlan: &SemanticProductionPlan{
			Identity: []generationcontract.SemanticPlannedIdentity{{ID: "person:alberto-garlasco", Surface: "Alberto Garlasco", Kind: "person", Media: true}},
			Units: []generationcontract.SemanticProductionUnit{{
				CandidateID: "vc_0001", SceneID: "scene-1", EntityIDs: []string{"person:alberto-garlasco"},
				SearchStatus: ProductionSearchSatisfied, Status: ProductionUnitPlanned,
				ResolvedImage: &generationcontract.SemanticResolvedImage{
					AssetID: "asset-1", URL: "https://upload.wikimedia.org/garlasco.jpg",
					SHA256: strings.Repeat("a", 64), MediaType: "image/jpeg", Provider: "wikimedia_commons",
				},
			}},
		},
	}
}

func TestApplySemanticResolvedImagesBindsVerifiedHit(t *testing.T) {
	result := semanticBindingResult(nil)
	if applied := ApplySemanticResolvedImages(result); applied != 1 {
		t.Fatalf("applied = %d, want 1", applied)
	}
	binding := result.Scenes[0].Annotations.PrimaryEntities[0].Image
	if binding == nil || binding.Status != "bound" {
		t.Fatalf("binding = %+v, want a bound image", binding)
	}
	if binding.SHA256 != strings.Repeat("a", 64) || binding.PreviewURL != "https://upload.wikimedia.org/garlasco.jpg" {
		t.Fatalf("binding identity = %+v, want the verified hash and fetchable URL", binding)
	}
	if binding.Source != "wikimedia_commons" || binding.MediaType != "image/jpeg" {
		t.Fatalf("binding provenance = %+v", binding)
	}
}

func TestApplySemanticResolvedImagesRequiresSatisfiedSearch(t *testing.T) {
	result := semanticBindingResult(nil)
	result.SemanticProductionPlan.Units[0].SearchStatus = ProductionSearchFailed
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, a hit from a non-satisfied unit must not bind", applied)
	}
}

func TestApplySemanticResolvedImagesRequiresContentAddress(t *testing.T) {
	result := semanticBindingResult(nil)
	result.SemanticProductionPlan.Units[0].ResolvedImage.SHA256 = ""
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, a URL-only hit must not become a rendered card", applied)
	}
	if result.Scenes[0].Annotations.PrimaryEntities[0].Image != nil {
		t.Fatal("URL-only hit was promoted to an entity image")
	}
	if len(result.SemanticBindingIssues) != 1 || result.SemanticBindingIssues[0].Reason != "UNBOUND_REQUIRES_ACQUISITION" {
		t.Fatalf("binding issues = %+v, want UNBOUND_REQUIRES_ACQUISITION", result.SemanticBindingIssues)
	}
}

func TestApplySemanticResolvedImagesPreservesVerifiedBinding(t *testing.T) {
	existing := &scriptpkg.EntityImageBinding{
		Status: "bound", AssetID: "media-asset", SHA256: strings.Repeat("b", 64),
		PreviewURL: "https://cdn.invalid/media.jpg",
	}
	result := semanticBindingResult(existing)
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, want 0 when the media stage already bound the entity", applied)
	}
	if got := result.Scenes[0].Annotations.PrimaryEntities[0].Image; got != existing {
		t.Fatalf("binding replaced by the plan fallback: %+v", got)
	}
}

func TestApplySemanticResolvedImagesSkipsMultiIdentityComposition(t *testing.T) {
	result := semanticBindingResult(nil)
	result.SemanticProductionPlan.Units[0].EntityIDs = []string{"person:alberto-garlasco", "person:chiara-poggi"}
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, a one-query multi-identity composition cannot assert an identity match", applied)
	}
}

func TestApplySemanticResolvedImagesSkipsUnknownSceneOrIdentity(t *testing.T) {
	result := semanticBindingResult(nil)
	result.SemanticProductionPlan.Units[0].SceneID = "scene-missing"
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, want 0 for an unknown scene", applied)
	}
	result = semanticBindingResult(nil)
	result.SemanticProductionPlan.Identity = nil
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, want 0 when the plan cannot name the identity surface", applied)
	}
}

func TestApplySemanticResolvedImagesMatchesAnnotatedTextAlias(t *testing.T) {
	result := semanticBindingResult(nil)
	entity := &result.Scenes[0].Annotations.PrimaryEntities[0]
	entity.CanonicalName = ""
	entity.Text = "  alberto   garlasco "
	if applied := ApplySemanticResolvedImages(result); applied != 1 {
		t.Fatalf("applied = %d, want 1 for a normalized surface match", applied)
	}
}

func TestApplySemanticResolvedImagesRestoresMissingPersonFromExactSpecialName(t *testing.T) {
	result := semanticBindingResult(nil)
	result.EntityImageDecisionOwner = EntityImageDecisionMediaPipeline
	result.Scenes[0].Annotations.PrimaryEntities = nil
	result.Scenes[0].Annotations.SpecialNames = []scriptpkg.AnnotationSpan{{
		Text: "Alberto Garlasco", StartRune: 7, EndRune: 23, Kind: "SPECIAL_NAME",
	}}

	if applied := ApplySemanticResolvedImages(result); applied != 1 {
		t.Fatalf("applied = %d, want the verified identity plan to restore the missing typed entity", applied)
	}
	if got := result.Scenes[0].Annotations.PrimaryEntities; len(got) != 1 {
		t.Fatalf("primary entities = %+v, want one restored person", got)
	} else if got[0].CanonicalName != "Alberto Garlasco" || got[0].Image == nil || got[0].Image.SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("restored entity = %+v, want the exact person and verified image binding", got[0])
	}
}

func TestApplySemanticResolvedImagesDoesNotPromoteUnmatchedOrAmbiguousNames(t *testing.T) {
	result := semanticBindingResult(nil)
	result.EntityImageDecisionOwner = EntityImageDecisionMediaPipeline
	result.Scenes[0].Annotations.PrimaryEntities = nil
	result.Scenes[0].Annotations.SpecialNames = []scriptpkg.AnnotationSpan{{
		Text: "Amici", StartRune: 7, EndRune: 12, Kind: "SPECIAL_NAME",
	}}
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, a show title must not receive a person image", applied)
	}
	if len(result.Scenes[0].Annotations.PrimaryEntities) != 0 {
		t.Fatalf("unexpected promoted entities: %+v", result.Scenes[0].Annotations.PrimaryEntities)
	}
	result = semanticBindingResult(nil)
	result.EntityImageDecisionOwner = EntityImageDecisionMediaPipeline
	result.Scenes[0].Annotations.PrimaryEntities = nil
	result.Scenes[0].Annotations.SpecialNames = []scriptpkg.AnnotationSpan{{
		Text: "Alberto Garlasco", StartRune: 7, EndRune: 23, Kind: "SPECIAL_NAME",
	}}
	result.SemanticProductionPlan.Units[0].EntityIDs = []string{"person:a", "person:b"}
	if applied := ApplySemanticResolvedImages(result); applied != 0 {
		t.Fatalf("applied = %d, multi-identity units cannot prove which person the image depicts", applied)
	}
}
